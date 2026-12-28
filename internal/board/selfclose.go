package board

import (
	"docket/internal/logline"
	"docket/internal/session/landing"
)

// Closing is a tab docket is to close on its own: the session, its window and
// the seq of its land.typed line, which tells one land from another.
type Closing struct {
	Session, Window string
	Seq             int
}

// DueClosings returns, in board order, each tab docket is now to close.
func (s *State) DueClosings() []Closing {
	var closings []Closing
	for _, sess := range s.Session.Board {
		if closing, due := s.DueClosing(sess.ID); due {
			closings = append(closings, closing)
		}
	}
	return closings
}

// DueClosing returns the closing of the session's tab, and whether it is due
// now: still to be made, with the session idle, since it said so docket not
// turned off in it and no answer or message picked up, and none waiting for it.
func (s *State) DueClosing(id string) (Closing, bool) {
	window, pending := s.pendingClose(id)
	if !pending {
		return Closing{}, false
	}
	held := s.Session.States[id]
	if _, waits := s.Prompts.NextBatch(id); waits || held.Off || held.Claimed || held.State.Status != logline.StatusIdle {
		return Closing{}, false
	}
	return Closing{Session: id, Window: window, Seq: s.Landing.Of(id).Land.Typed}, true
}

// pendingClose returns the window of the session's tab, and whether docket is
// still to close it on its own, now or once the session is done. It is not for
// a replaced session, for a tab that is left to the owner, as is that of a
// session that picked up a message since it asked to land, nor while the
// session's state names no last message, as docket cannot then tell whether the
// owner wrote to it.
func (s *State) pendingClose(id string) (window string, pending bool) {
	window, err := s.CloseWindow(id)
	if err != nil {
		return "", false
	}
	kept := s.Landing.Of(id)
	// The owner may close a replaced session's tab; docket does not on its own.
	if !kept.Land.Landed() {
		return "", false
	}
	held, said := s.Session.States[id]
	if !said || !landing.DocketsOwn(id, held.State.LastPrompt) {
		return "", false
	}
	left := s.Session.Find(id).Removed > 0 || kept.Land.CloseFailed || kept.Land.Written || kept.Land.Left || s.Session.OffSinceLand(id) || s.ClaimedMessageSinceLand(id) ||
		s.Session.EndedSince(id, kept.Land.Typed) || kept.LastStopped > kept.Land.Typed || kept.FirstAsk != ""
	return window, !left
}
