package board

import (
	"strings"

	"docket/internal/log"
	"docket/internal/logline"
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
	return Closing{Session: id, Window: window, Seq: s.landingOf(id).Land.Typed}, true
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
	landing := s.landingOf(id)
	// The owner may close a replaced session's tab; docket does not on its own.
	if !landing.Land.landed() {
		return "", false
	}
	held, said := s.Session.States[id]
	if !said || !docketsOwn(id, held.State.LastPrompt) {
		return "", false
	}
	left := s.Session.Find(id).Removed > 0 || landing.Land.CloseFailed || landing.Land.Written || landing.Land.Left || s.Session.OffSinceLand(id) || s.ClaimedMessageSinceLand(id) ||
		s.Session.EndedSince(id, landing.Land.Typed) || landing.LastStopped > landing.Land.Typed || landing.FirstAsk != ""
	return window, !left
}

// planWritten takes a session.state line, for a message the owner wrote since
// the land.
func (ls *landings) planWritten(l log.Line) (func(), error) {
	var d logline.SessionStateLine
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	if ls.landingOf(l.Session).Land.Typed == 0 || d.SamePrompt || d.LastPrompt == "" || docketsOwn(l.Session, d.LastPrompt) {
		return nil, nil
	}
	return func() { ls.kept(l.Session).Land.Written = true }, nil
}

// docketsOwn reports whether the message is one docket typed into the session:
// the land message or the request for the hand-off, in this wording or an older
// one. Each is known by its opening words and the end of the hand-off's path.
func docketsOwn(session, message string) bool {
	opens := strings.HasPrefix(message, "land the plane.") || strings.HasPrefix(message, "Write your hand-off to ")
	return opens && strings.Contains(message, "/handovers/"+session+".md")
}
