package server

import (
	"crypto/rand"
	"encoding/json"
	"fmt"

	"docket/internal/board"
	"docket/internal/errout"
	"docket/internal/log"
	"docket/internal/log/projection"
	"docket/internal/work"
)

// replayLog sets the board to what the log and the state files hold, and says on
// stderr which state file had to be built again. On a file that starts with
// log.started it also sets startSeq and gives the last line a LineID new to this
// start.
func (s *server) replayLog() error {
	kept, rebuilt, err := projection.Start(s.log, s.stateFiles, board.New)
	if err != nil {
		return err
	}
	for _, why := range rebuilt {
		errout.Printf(s.stderr, "docket built its state files again from the log: %s\n", why)
	}
	s.board = kept
	first, ok := s.log.First()
	if !ok {
		return nil
	}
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
