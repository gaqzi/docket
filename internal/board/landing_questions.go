package board

import (
	"time"

	"docket/internal/log"
	"docket/internal/logline"
	"docket/internal/session/landing"
)

// Landing is a land docket typed and still has something to do about.
type Landing struct {
	Session string
	// Seq is that of the land.typed line, which tells one land from another.
	Seq     int
	TypedAt time.Time
	// Started is the start of the session's tab.
	Started logline.Started
	// Asked says that the request for the hand-off was typed or has failed.
	Asked bool
	// Pasted is the block the request for the hand-off was pasted into with its
	// Enter held back, "" when none was logged.
	Pasted string
	// HandOff is "" until the hand-off is complete.
	HandOff string
	// Opening is the token rex was to be asked to open the successor's tab
	// under, "" before that.
	Opening string
	// Next is the token of the successor's tab, "" before it is opened.
	Next string
	// Closed says that the session's tab is closed.
	Closed bool
	// Left says that docket left the session's tab to the owner.
	Left bool
}

// ClaimedMessageSinceLand reports whether the session, if the board holds it,
// has picked up a message since it last asked to land, also one picked up while
// the land was typed.
func (s *State) ClaimedMessageSinceLand(id string) bool {
	sess := s.Session.Find(id)
	return sess != nil && sess.MessageClaimed > s.Landing.Of(id).Land.Requested
}

// LandWindow returns the window docket opened for the session, to type "land
// the plane" into; underWay says that a land of the session is running. It
// returns a Conflict Refusal, the first that applies, for a session docket did
// not start or that has ended since it last reported in, one already landing or
// under way, and one with cards neither sent nor withdrawn.
func (s *State) LandWindow(id string, underWay bool) (string, error) {
	sess := s.Session.Find(id)
	// The tab of one that has ended may run another session by now.
	if !s.Session.Started(id) || s.Session.EndedSince(id, sess.Linked) {
		return "", landing.RefuseNotStarted()
	}
	if underWay || s.Landing.Of(id).Land.Typed > 0 {
		return "", log.Refuse(log.Conflict, "Already landing.")
	}
	if names := s.Thread.OutstandingNames(id); names != "" {
		return "", log.Refuse(log.Conflict, "Not landing: threads %s are still outstanding on the docket.", names)
	}
	return s.Session.Tabs[sess.Tab].Started.Window, nil
}

// CloseWindow returns the window docket opened for the session, to close it. It
// returns a Conflict Refusal, the first that applies, for a session docket did
// not open, one whose tab is already closed, one that has neither landed with
// nothing to hand over nor been replaced, and one with cards neither sent nor
// withdrawn.
func (s *State) CloseWindow(id string) (string, error) {
	sess, land := s.Session.Find(id), s.Landing.Of(id).Land
	switch {
	case sess == nil || sess.Tab == "":
		return "", log.Refuse(log.Conflict, "%s was not opened by docket", id)
	case land.Closed:
		return "", log.Refuse(log.Conflict, "%s is already closed", id)
	case !land.Succeeded():
		return "", log.Refuse(log.Conflict, "%s has not landed", id)
	}
	if names := s.Thread.OutstandingNames(id); names != "" {
		return "", log.Refuse(log.Conflict, "%s has outstanding threads: %s", id, names)
	}
	return s.Session.Tabs[sess.Tab].Started.Window, nil
}

// Landings returns, in board order, each land docket typed and still has
// something to do about.
func (s *State) Landings() []Landing {
	var landings []Landing
	for _, sess := range s.Session.Board {
		d := s.Landing.Of(sess.ID).Land
		if !d.InProgress() {
			continue
		}
		landings = append(landings, Landing{Session: sess.ID, Seq: d.Typed, TypedAt: d.TypedAt, Started: s.Session.Tabs[sess.Tab].Started,
			Asked: d.Asked, Pasted: d.Pasted, HandOff: d.HandOff, Opening: d.Opening, Next: d.Next, Closed: d.Closed, Left: d.Left})
	}
	return landings
}
