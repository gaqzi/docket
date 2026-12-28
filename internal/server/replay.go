package server

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"docket/internal/board"
	"docket/internal/errout"
	"docket/internal/log"
	"docket/internal/log/projection"
	"docket/internal/work"
)

// replayLog builds the state, and says on stderr which state file it had to build
// again. On a file that starts with log.started it also sets startSeq and gives the
// last line a LineID new to this start.
func (s *server) replayLog() error {
	first, ok := s.log.First()
	if !ok {
		return s.checkNoState()
	}
	replayed, err := s.replay(first)
	if err != nil {
		return err
	}
	s.board = replayed
	switch first.Action {
	case log.ActionStarted:
		s.startSeq = uint64(s.board.Seq())
		s.board.SetLastLineID(randomLineID())
	case log.ActionOpened:
		s.startSeq = uint64(first.Seq)
	}
	s.logged = statusesOf(s.board)
	for unit := range s.logged {
		has, unreadable := work.HasRecord(unit[0], unit[1])
		s.reportUnreadable(unreadable)
		if has {
			s.trusted[unit[0]] = true
		}
	}
	return nil
}

// replay returns the state that the state files and the log file, whose first line
// is first, give: the files as they are and the lines after them, or, when one of the
// files cannot be used, what rebuild returns.
func (s *server) replay(first log.Line) (*board.State, error) {
	if s.stateFiles == nil {
		return s.rebuild()
	}
	texts, err := s.stateFiles.Read()
	if err != nil {
		return nil, err
	}
	if first.Action == log.ActionOpened {
		if err := s.markLostAddedFiles(texts, first.Seq); err != nil {
			return nil, err
		}
	}
	lines := s.log.Lines()
	state, damaged, err := board.Load(texts, first.Seq, lines[len(lines)-1].Seq)
	if err != nil {
		return nil, fmt.Errorf("cannot read the state files: %w", err)
	}
	if state != nil && first.Action == log.ActionOpened {
		return state, applyFile(state, s.log)
	}
	if state, err = s.rebuild(); err != nil {
		return nil, err
	}
	switch {
	case len(texts) == 0:
		damaged = []string{"there were none"}
	// The first log file has no copy that could tell whether a file was lost:
	// it was if the log has lines for it.
	case first.Action != log.ActionOpened:
		for _, name := range board.AddedFiles {
			if texts[name] == nil && hasTakenLine(state, name) {
				damaged = append(damaged, name+".json is missing or empty")
			}
		}
	}
	for _, why := range damaged {
		errout.Printf(s.stderr, "docket built its state files again from the log: %s\n", why)
	}
	return state, nil
}

// hasTakenLine reports whether a line has changed what the named state file of
// state holds.
func hasTakenLine(state *board.State, name string) bool {
	return slices.ContainsFunc(state.StateFiles(), func(f projection.File) bool { return f.Name == name && f.Seq > 0 })
}

// markLostAddedFiles makes each of board.AddedFiles that texts lack an empty
// one, which is then built again as any other damaged file. It leaves one out when
// the copy from the start of the log file at seq lacks it too and is otherwise
// whole, as a docket from before that file leaves it. texts of no file at all
// are left as they are. It fails when the copy cannot be read.
func (s *server) markLostAddedFiles(texts map[string][]byte, seq int) error {
	if len(texts) == 0 {
		return nil
	}
	for _, name := range board.AddedFiles {
		if _, found := texts[name]; found {
			continue
		}
		start, err := s.stateFiles.ReadStart(seq)
		if err != nil {
			return err
		}
		if _, held := start[name]; !held {
			whole, _, err := board.Load(start, 0, seq-1)
			if err != nil {
				return fmt.Errorf("cannot read the copy of the state files from line %d: %w", seq, err)
			}
			if whole != nil {
				continue
			}
		}
		texts[name] = nil
	}
	return nil
}

// rebuild returns the state that the log alone gives: it goes back to the newest log
// file that goes on from nothing, or whose copy of the state files from its start is
// whole, and applies every line from there. It fails when no log file kept is one.
func (s *server) rebuild() (*board.State, error) {
	var newer []*log.Log
	state, first, err := s.startOf(s.log)
	why := err
	for state == nil {
		if notWhole := (*notWholeError)(nil); !errors.As(err, &notWhole) {
			return nil, err
		}
		before, beforeErr := s.log.Before(first)
		if beforeErr != nil {
			return nil, errors.Join(why, beforeErr)
		}
		if before == nil {
			return nil, fmt.Errorf("cannot build the state files again, as no log file kept leads up to line %d: %w", first, why)
		}
		newer = append(newer, before)
		state, first, err = s.startOf(before)
	}
	for _, file := range slices.Backward(newer) {
		if err := applyFile(state, file); err != nil {
			return nil, fmt.Errorf("in the closed file %s: %w", file.Name(), err)
		}
	}
	return state, applyFile(state, s.log)
}

// notWholeError is the failure of a log file whose copy of the state files is not
// whole.
type notWholeError struct {
	seq     int
	damaged []string
}

func (e *notWholeError) Error() string {
	return fmt.Sprintf("in the copy from the start of the log file at line %d, %s", e.seq, strings.Join(e.damaged, ", "))
}

// logLines is a log file to be replayed.
type logLines interface {
	Lines() []log.Line
	Named() (apply, repeats []log.Row)
}

// startOf returns the state the lines of the file are to be applied to, and the seq
// of its first line. It fails with a notWholeError when that is not known.
func (s *server) startOf(file logLines) (*board.State, int, error) {
	first := file.Lines()[0]
	if first.Action != log.ActionOpened {
		return board.New(), first.Seq, nil
	}
	if s.stateFiles == nil {
		return nil, first.Seq, errors.New("cannot read log line 1: it goes on from state files, and docket was given none")
	}
	texts, err := s.stateFiles.ReadStart(first.Seq)
	if err != nil {
		return nil, first.Seq, err
	}
	state, damaged, err := board.Load(texts, 0, first.Seq-1)
	if err != nil {
		return nil, first.Seq, fmt.Errorf("cannot read the copy of the state files from line %d: %w", first.Seq, err)
	}
	if state == nil {
		return nil, first.Seq, &notWholeError{first.Seq, damaged}
	}
	return state, first.Seq, nil
}

// applyFile applies the file to the state: the rows its first line names, then those
// of repeats, then its lines. It fails naming the line's place in the file, or a named
// row's file and seq.
func applyFile(state *board.State, file logLines) error {
	apply, repeats := file.Named()
	for _, row := range apply {
		if err := state.Apply(row.Line); err != nil {
			return fmt.Errorf("cannot apply seq %d of %s: %w", row.Seq, row.File, err)
		}
	}
	for _, row := range repeats {
		if err := state.Remember(row.Line); err != nil {
			return fmt.Errorf("cannot remember seq %d of %s: %w", row.Seq, row.File, err)
		}
	}
	for i, line := range file.Lines() {
		if err := state.Apply(line); err != nil {
			return fmt.Errorf("cannot read log line %d: %w", i+1, err)
		}
	}
	return nil
}

// checkNoState fails for an empty log beside state files, which tell that it once
// held lines.
func (s *server) checkNoState() error {
	if s.stateFiles == nil {
		return nil
	}
	texts, err := s.stateFiles.Read()
	if err != nil {
		return err
	}
	starts, err := s.stateFiles.Starts()
	if err != nil {
		return err
	}
	if len(texts)+len(starts) > 0 {
		return errors.New("the log is empty, but there are state files beside it: put the log back, or move the state files away to start afresh")
	}
	return nil
}

// statusesOf returns the last standing logged for each unit.
func statusesOf(state *board.State) map[[2]string]work.Standing {
	logged := map[[2]string]work.Standing{}
	for _, data := range state.Statuses() {
		var st work.Standing
		// A status whose fields are not text is no standing: its unit is logged anew.
		if json.Unmarshal(data, &st) == nil {
			logged[[2]string{st.Project, st.Unit}] = st
		}
	}
	return logged
}

// randomLineID returns 8 random hex digits, in the form of a board.State
// LineID.
func randomLineID() string {
	var id [4]byte
	_, _ = rand.Read(id[:]) // never fails since Go 1.24
	return fmt.Sprintf("%x", id)
}
