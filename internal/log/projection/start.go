package projection

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"docket/internal/log"
)

// Source is what a start asks of the log; *log.Log is one.
type Source interface {
	First() (log.Line, bool)
	Lines() []log.Line
	Named() (apply, repeats []log.Row)
	// Before returns the closed file that the line with the seq follows, nil for none.
	Before(seq int) (*log.Log, error)
}

// fileReader gives the text of each state file, by its name, and of those kept
// from the start of each log file, by the seq of its first line, as a Folder does.
type fileReader interface {
	Read() (map[string][]byte, error)
	ReadStart(seq int) (map[string][]byte, error)
	Starts() ([]int, error)
}

// starting is a start on the log. stateFiles is nil for a log kept in one file, and
// fresh makes a T that knows nothing.
type starting[T Kept[T]] struct {
	log        Source
	stateFiles fileReader
	fresh      func() T
}

// Start returns what the state files and the log hold: the files as they are and
// the lines after them, or, when one of the files cannot be used, what Rebuild
// returns. files is nil for a log kept in one file, and fresh makes a T that
// knows nothing. rebuilt says why files were built again, for the caller to tell.
// It fails for a log with no line beside state files.
func Start[T Kept[T]](from Source, files fileReader, fresh func() T) (kept T, rebuilt []string, err error) {
	s := starting[T]{log: from, stateFiles: files, fresh: fresh}
	first, ok := from.First()
	if !ok {
		return fresh(), nil, s.checkNoState()
	}
	return s.replay(first)
}

// Rebuild returns what the log alone gives, as Start does when a state file cannot
// be used. The log holds a line; files and fresh are as for Start.
func Rebuild[T Kept[T]](from Source, files fileReader, fresh func() T) (T, error) {
	return starting[T]{log: from, stateFiles: files, fresh: fresh}.rebuild()
}

// replay returns the state that the state files and the log file, whose first line
// is first, give: the files as they are and the lines after them, or, when one of the
// files cannot be used, what rebuild returns.
func (s starting[T]) replay(first log.Line) (state T, rebuilt []string, err error) {
	var none T
	if s.stateFiles == nil {
		state, err = s.rebuild()
		return state, nil, err
	}
	texts, err := s.stateFiles.Read()
	if err != nil {
		return none, nil, err
	}
	if first.Action == log.ActionOpened {
		if err := s.markLostAdded(texts, first.Seq); err != nil {
			return none, nil, err
		}
	}
	lines := s.log.Lines()
	state, usable, damaged, err := s.load(texts, first.Seq, lines[len(lines)-1].Seq)
	if err != nil {
		return none, nil, fmt.Errorf("cannot read the state files: %w", err)
	}
	if usable && first.Action == log.ActionOpened {
		return state, nil, applyFile(state, s.log)
	}
	if state, err = s.rebuild(); err != nil {
		return none, nil, err
	}
	switch {
	case len(texts) == 0:
		damaged = []string{"there were none"}
	// The first log file has no copy that could tell whether a file was lost:
	// it was if the log has lines for it.
	case first.Action != log.ActionOpened:
		for _, name := range state.Set().added() {
			if texts[name] == nil && hasTakenLine(state, name) {
				damaged = append(damaged, name+".json is missing or empty")
			}
		}
	}
	return state, damaged, nil
}

// load returns a T that holds the texts, which is to be thrown away unless usable.
// What is taken for that, and when it fails, is told at Set.Load.
func (s starting[T]) load(texts map[string][]byte, from, last int) (state T, usable bool, damaged []string, err error) {
	state = s.fresh()
	usable, damaged, err = state.Set().Load(texts, from, last)
	return state, usable, damaged, err
}

// hasTakenLine reports whether a line has changed what the named state file of
// state holds.
func hasTakenLine[T Kept[T]](state T, name string) bool {
	return slices.ContainsFunc(state.Set().Files(), func(f File) bool { return f.Name == name && f.Seq > 0 })
}

// markLostAdded makes the file of each Added projection that texts lack an empty
// one, which is then built again as any other damaged file. It leaves one out when
// the copy from the start of the log file at seq lacks it too and is otherwise
// whole, as a docket from before that file leaves it. texts of no file at all
// are left as they are. It fails when the copy cannot be read.
func (s starting[T]) markLostAdded(texts map[string][]byte, seq int) error {
	if len(texts) == 0 {
		return nil
	}
	for _, name := range s.fresh().Set().added() {
		if _, found := texts[name]; found {
			continue
		}
		start, err := s.stateFiles.ReadStart(seq)
		if err != nil {
			return err
		}
		if _, held := start[name]; !held {
			_, whole, _, err := s.load(start, 0, seq-1)
			if err != nil {
				return fmt.Errorf("cannot read the copy of the state files from line %d: %w", seq, err)
			}
			if whole {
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
func (s starting[T]) rebuild() (T, error) {
	var none T
	var newer []*log.Log
	state, first, err := s.startOf(s.log)
	why := err
	for err != nil {
		if notWhole := (*notWholeError)(nil); !errors.As(err, &notWhole) {
			return none, err
		}
		before, beforeErr := s.log.Before(first)
		if beforeErr != nil {
			return none, errors.Join(why, beforeErr)
		}
		if before == nil {
			return none, fmt.Errorf("cannot build the state files again, as no log file kept leads up to line %d: %w", first, why)
		}
		newer = append(newer, before)
		state, first, err = s.startOf(before)
	}
	for _, file := range slices.Backward(newer) {
		if err := applyFile(state, file); err != nil {
			return none, fmt.Errorf("in the closed file %s: %w", file.Name(), err)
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
func (s starting[T]) startOf(file logLines) (T, int, error) {
	var none T
	first := file.Lines()[0]
	if first.Action != log.ActionOpened {
		return s.fresh(), first.Seq, nil
	}
	if s.stateFiles == nil {
		return none, first.Seq, errors.New("cannot read log line 1: it goes on from state files, and docket was given none")
	}
	texts, err := s.stateFiles.ReadStart(first.Seq)
	if err != nil {
		return none, first.Seq, err
	}
	state, usable, damaged, err := s.load(texts, 0, first.Seq-1)
	if err != nil {
		return none, first.Seq, fmt.Errorf("cannot read the copy of the state files from line %d: %w", first.Seq, err)
	}
	if !usable {
		return none, first.Seq, &notWholeError{first.Seq, damaged}
	}
	return state, first.Seq, nil
}

// applyFile applies the file to the state: the rows its first line names, then those
// of repeats, then its lines. It fails naming the line's place in the file, or a named
// row's file and seq.
func applyFile[T Kept[T]](state T, file logLines) error {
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
func (s starting[T]) checkNoState() error {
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
