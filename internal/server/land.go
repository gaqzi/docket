package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"

	"docket/internal/board"
)

// The texts a land that rex fails is answered with.
const (
	tabGoneText    = "Docket cannot find this session's tab."
	cannotTypeText = "Docket could not type into this session's tab."
)

// landMessage is what docket types into the tab of a landing session, whose
// hand-off goes in the handovers folder of logDir.
func landMessage(logDir, session string) string {
	handOff := filepath.Join(logDir, "handovers", session+".md")
	return "land the plane. When the landing is finished, write your hand-off to " + handOff +
		" with the Write tool: what the next session should do, or the single line NOTHING TO HAND OVER when nothing is left; make its last line exactly: END OF HANDOVER"
}

// postLand types "land the plane" into the tab of the session. A refusal and a
// rex failure are answered 409.
func (s *server) postLand(w http.ResponseWriter, r *http.Request) {
	if !isJSON(r) {
		writeError(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return
	}
	ctx, cancel := s.rex.startContext(r.Context(), "a land")
	defer cancel()
	session := r.PathValue("session")
	window, release, err := s.beginLand(session)
	if err != nil {
		s.writeLandFailure(w, err)
		return
	}
	typed, err := s.land(ctx, session, window)
	// A session docket typed into stays marked, so that one whose land.typed
	// could not be written is not typed into again.
	if !typed {
		release()
	}
	if err != nil {
		s.writeLandFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{})
}

func (s *server) writeLandFailure(w http.ResponseWriter, err error) {
	var public *publicError
	if errors.As(err, &public) {
		fmt.Fprintf(s.stderr, "%s: %v\n", public.text, public.cause)
		writeError(w, http.StatusConflict, public.text)
		return
	}
	s.writeFailure(w, err)
}

// beginLand returns the window of the session and marks its land as running,
// until the returned func is called. It fails as board.State.LandWindow does.
// It takes mu, as the returned func does.
func (s *server) beginLand(session string) (window string, release func(), err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	window, err = s.board.LandWindow(session, s.landings[session])
	if err != nil {
		return "", nil, err
	}
	s.landings[session] = true
	return window, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.landings, session)
	}, nil
}

// land types the land message into the window, logging the request before and
// the outcome after. typed says that the message was submitted, which it can be
// even when land fails.
func (s *server) land(ctx context.Context, session, window string) (typed bool, err error) {
	block, err := s.rex.focusedBlock(ctx, window)
	if err != nil {
		return false, &publicError{text: tabGoneText, cause: err}
	}
	if err := s.recordLandRequest(session); err != nil {
		return false, err
	}
	if err := s.rex.typeLine(ctx, block, landMessage(s.logDir, session)); err != nil {
		if logErr := s.recordLand(session, board.ActionLandFailed); logErr != nil {
			err = fmt.Errorf("%w; and cannot log %s of session %s: %v", err, board.ActionLandFailed, session, logErr)
		}
		return false, &publicError{text: cannotTypeText, cause: err}
	}
	return true, s.recordLand(session, board.ActionLandTyped)
}

// recordLandRequest records that the session asks to land, unless
// board.State.LandWindow now refuses it: a card can be posted while rex looks
// for the tab. It takes mu, so that none is posted between check and line.
func (s *server) recordLandRequest(session string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	// This land's own mark is not another land under way.
	if _, err := s.board.LandWindow(session, false); err != nil {
		return err
	}
	_, err := s.record(session, board.ActionLandRequested, struct{}{})
	return err
}

// recordLand records a land line of the session. It takes mu.
func (s *server) recordLand(session, action string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.record(session, action, struct{}{})
	return err
}
