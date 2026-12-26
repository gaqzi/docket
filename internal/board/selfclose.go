package board

import "strings"

// ActionCloseFailed is docket having failed to close, on its own, the tab of a
// landed session. It does not try again.
const ActionCloseFailed = "session.close-failed"

// CloseFailed is the data of a session.close-failed line.
type CloseFailed struct {
	Error string `json:"error"`
}

// ActionCloseLeft is docket having left the tab of a session, landed or being
// restarted, to the owner, as it is split, holding more than one block, or, at
// a restart, as the session picked up a message since it asked to land. Its data
// is {}.
const ActionCloseLeft = "session.close-left"

// Closing is a tab docket is to close on its own: the session, its window and
// the seq of its land.typed line, which tells one land from another.
type Closing struct {
	Session, Window string
	Seq             int
}

// DueClosings returns, in board order, each tab docket is now to close.
func (s *State) DueClosings() []Closing {
	var closings []Closing
	for _, sess := range s.Board {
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
	held := s.States[id]
	if _, waits := s.NextBatch(id); waits || held.Off || held.Claimed || held.State.Status != statusIdle {
		return Closing{}, false
	}
	return Closing{Session: id, Window: window, Seq: s.session(id).Land.Typed}, true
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
	sess := s.session(id)
	// The owner may close a replaced session's tab; docket does not on its own.
	if !sess.Land.landed() {
		return "", false
	}
	held, said := s.States[id]
	if !said || !docketsOwn(id, held.State.LastPrompt) {
		return "", false
	}
	left := sess.Removed > 0 || sess.Land.CloseFailed || sess.Land.Written || sess.Land.Left || s.OffSinceLand(id) || sess.claimedMessageSinceLand() ||
		s.EndedSince(id, sess.Land.Typed) || sess.LastStopped > sess.Land.Typed || s.NewAsk(id) != ""
	return window, !left
}

// noteWritten marks the session's land when the state line brings a message the
// owner wrote since it.
func (s *sessions) noteWritten(id string, line SessionStateLine) {
	sess := s.session(id)
	if sess == nil || sess.Land.Typed == 0 || line.SamePrompt || line.LastPrompt == "" {
		return
	}
	if !docketsOwn(id, line.LastPrompt) {
		sess.Land.Written = true
	}
}

// docketsOwn reports whether the message is one docket typed into the session:
// the land message or the request for the hand-off, in this wording or an older
// one. Each is known by its opening words and the end of the hand-off's path.
func docketsOwn(session, message string) bool {
	opens := strings.HasPrefix(message, "land the plane.") || strings.HasPrefix(message, "Write your hand-off to ")
	return opens && strings.Contains(message, "/handovers/"+session+".md")
}
