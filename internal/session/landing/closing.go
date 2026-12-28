package landing

import (
	"docket/internal/logline"
)

// Closing is a tab docket is to close on its own: the session, its window and
// the seq of its land.typed line, which tells one land from another.
type Closing struct {
	Session, Window string
	Seq             int
}

// DueToClose returns, in board order, each tab docket is now to close.
func (ls *Landings) DueToClose() []Closing {
	var closings []Closing
	for _, sess := range ls.sessions.Board {
		if closing, due := ls.Due(sess.ID); due {
			closings = append(closings, closing)
		}
	}
	return closings
}

// Due returns the closing of the session's tab, and whether it is due
// now: still to be made, with the session idle, since it said so docket not
// turned off in it and no answer or message picked up, and none waiting for it.
func (ls *Landings) Due(id string) (Closing, bool) {
	window, pending := ls.pendingClose(id)
	if !pending {
		return Closing{}, false
	}
	held := ls.sessions.States[id]
	if ls.promptWaits(id) || held.Off || held.Claimed || held.State.Status != logline.StatusIdle {
		return Closing{}, false
	}
	return Closing{Session: id, Window: window, Seq: ls.landingOf(id).Land.Typed}, true
}

// pendingClose returns the window of the session's tab, and whether docket is
// still to close it on its own, now or once the session is done. It is not for
// a replaced session, for a tab that is left to the owner, as is that of a
// session that picked up a message since it asked to land, nor while the
// session's state names no last message, as docket cannot then tell whether the
// owner wrote to it.
func (ls *Landings) pendingClose(id string) (window string, pending bool) {
	window, err := ls.MayClose(id)
	if err != nil {
		return "", false
	}
	kept := ls.landingOf(id)
	// The owner may close a replaced session's tab; docket does not on its own.
	if !kept.Land.landed() {
		return "", false
	}
	held, said := ls.sessions.States[id]
	if !said || !docketsOwn(id, held.State.LastPrompt) {
		return "", false
	}
	left := ls.sessions.Find(id).Removed > 0 || kept.Land.CloseFailed || kept.Land.Written || kept.Land.Left || ls.sessions.OffSinceLand(id) || ls.ClaimedMessageSinceLand(id) ||
		ls.sessions.EndedSince(id, kept.Land.Typed) || kept.LastStopped > kept.Land.Typed || kept.FirstAsk != ""
	return window, !left
}
