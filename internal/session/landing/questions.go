package landing

import (
	"time"

	"docket/internal/log"
	"docket/internal/logline"
)

// InProgress is a land docket typed and still has something to do about.
type InProgress struct {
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
	// Opening is the tab label rex was to be asked to open the successor's tab
	// under, "" before that.
	Opening string
	// Next is the tab label of the successor's tab, "" before it is opened.
	Next string
	// Closed says that the session's tab is closed.
	Closed bool
	// Left says that docket left the session's tab to the owner.
	Left bool
}

// askAgainAfter is how long after a land docket asks for a missing hand-off.
const askAgainAfter = 10 * time.Minute

// ReminderDue reports whether the landing is at now to be asked for its missing
// hand-off: it has not been asked, and askAgainAfter has passed since its land
// was typed.
func (l InProgress) ReminderDue(now time.Time) bool {
	return !l.Asked && !now.Before(l.TypedAt.Add(askAgainAfter))
}

// ClaimedMessageSinceLand reports whether the session, if the board holds it,
// has picked up a message since it last asked to land, also one picked up while
// the land was typed.
func (ls *Landings) ClaimedMessageSinceLand(id string) bool {
	sess := ls.sessions.Find(id)
	return sess != nil && sess.MessageClaimed > ls.landingOf(id).Land.Requested
}

// MayLand returns the tab docket opened for the session, to type "land
// the plane" into; underWay says that a land of the session is running. It
// returns a Conflict Refusal, the first that applies, for a session docket did
// not start or that has ended since it last reported in, one already landing or
// under way, one with cards neither sent nor withdrawn, and one with a branch
// that waits to land.
func (ls *Landings) MayLand(id string, underWay bool) (string, error) {
	sess := ls.sessions.Find(id)
	// The tab of one that has ended may run another session by now.
	if !ls.sessions.Started(id) || ls.sessions.EndedSince(id, sess.Linked) {
		return "", refuseNotStarted()
	}
	if underWay || ls.landingOf(id).Land.Typed > 0 {
		return "", log.Refuse(log.Conflict, "Already landing.")
	}
	if names := ls.outstandingNames(id); names != "" {
		return "", log.Refuse(log.Conflict, "Not landing: threads %s are still outstanding on the docket.", names)
	}
	if waits := ls.notLanded(id); waits != "" {
		return "", log.Refuse(log.Conflict, "%s", waits)
	}
	return ls.sessions.Tabs[sess.TabLabel].Started.Tab, nil
}

// MayClose returns the tab docket opened for the session, to close it. It
// returns a Conflict Refusal, the first that applies, for a session docket did
// not open, one whose tab is already closed, one that has neither landed with
// nothing to hand over nor been replaced, and one with cards neither sent nor
// withdrawn.
func (ls *Landings) MayClose(id string) (string, error) {
	sess, land := ls.sessions.Find(id), ls.landingOf(id).Land
	switch {
	case sess == nil || sess.TabLabel == "":
		return "", log.Refuse(log.Conflict, "%s was not opened by docket", id)
	case land.Closed:
		return "", log.Refuse(log.Conflict, "%s is already closed", id)
	case !land.succeeded():
		return "", log.Refuse(log.Conflict, "%s has not landed", id)
	}
	if names := ls.outstandingNames(id); names != "" {
		return "", log.Refuse(log.Conflict, "%s has outstanding threads: %s", id, names)
	}
	return ls.sessions.Tabs[sess.TabLabel].Started.Tab, nil
}

// Open returns, in board order, each land docket typed and still has
// something to do about.
func (ls *Landings) Open() []InProgress {
	var open []InProgress
	for _, sess := range ls.sessions.Board {
		d := ls.landingOf(sess.ID).Land
		if !d.inProgress() {
			continue
		}
		open = append(open, InProgress{Session: sess.ID, Seq: d.Typed, TypedAt: d.TypedAt, Started: ls.sessions.Tabs[sess.TabLabel].Started,
			Asked: d.Asked, Pasted: d.Pasted, HandOff: d.HandOff, Opening: d.Opening, Next: d.Next, Closed: d.Closed, Left: d.Left})
	}
	return open
}
