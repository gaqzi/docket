package server

import (
	"crypto/rand"
	"encoding/json"
	"fmt"

	"docket/internal/board"
	"docket/internal/log"
	"docket/internal/work"
)

// replayLog builds the state from the log: the named rows to apply, then those
// of repeats, then the file's lines. It fails naming the line's place in the
// file, or a named row's file and seq. On a file that starts with log.started it
// also sets startSeq and gives the last line a LineID new to this start.
func (s *server) replayLog() error {
	apply, repeats := s.log.Named()
	for _, row := range apply {
		if err := s.replay(row.Line); err != nil {
			return fmt.Errorf("cannot apply seq %d of %s: %w", row.Seq, row.File, err)
		}
	}
	for _, row := range repeats {
		if err := s.board.Remember(row.Line); err != nil {
			return fmt.Errorf("cannot remember seq %d of %s: %w", row.Seq, row.File, err)
		}
	}
	lines := s.log.Lines()
	for i, line := range lines {
		if err := s.replay(line); err != nil {
			return fmt.Errorf("cannot read log line %d: %w", i+1, err)
		}
	}
	if len(lines) > 0 && lines[0].Action == log.ActionStarted {
		s.startSeq = uint64(s.board.Seq())
		s.board.SetLastLineID(randomLineID())
	}
	return nil
}

// randomLineID returns 8 random hex digits, in the form of a board.State
// LineID.
func randomLineID() string {
	var id [4]byte
	_, _ = rand.Read(id[:]) // never fails since Go 1.24
	return fmt.Sprintf("%x", id)
}

// replay applies the line to the board and keeps what a status line says docket
// last logged.
func (s *server) replay(line log.Line) error {
	if err := s.board.Apply(line); err != nil {
		return err
	}
	if line.Action != board.ActionStatus {
		return nil
	}
	var st work.Standing
	if err := json.Unmarshal(line.Data, &st); err != nil {
		return err
	}
	s.logged[[2]string{st.Project, st.Unit}] = st
	if work.HasRecord(st.Project, st.Unit) {
		s.trusted[st.Project] = true
	}
	return nil
}
