// Package things is every thing docket keeps, put together: who is told of a
// line, in which order, and the page's parts joined. Each thing is held in a
// field and is asked itself; what one must know of another is handed to it here.
// sessions.json, which three things share, is joined and dealt here.
//
// A rule about a thing is not of it, nor is any I/O.
package things

import (
	"crypto/sha256"
	"fmt"
	"time"

	"docket/internal/backlog/scheduler"
	"docket/internal/change"
	"docket/internal/feed"
	"docket/internal/log"
	"docket/internal/log/projection"
	"docket/internal/merge"
	"docket/internal/notification"
	"docket/internal/report"
	"docket/internal/session"
	"docket/internal/session/landing"
	"docket/internal/thread"
	"docket/internal/trend"
	"docket/internal/work"
)

// Things is every thing docket keeps, built from log lines, or from the state
// files and the lines they do not cover. It is not safe for concurrent use.
type Things struct {
	marks

	// Session is each session from its start until nothing of it is left, but
	// for its landing.
	Session *session.Sessions
	// Landing is how each session finishes.
	Landing *landing.Landings
	// Thread is what sessions ask you, and what you answer.
	Thread *thread.Threads
	// Prompts are the prompts no session has picked up.
	Prompts *session.Prompts
	// Change is which changes have been taken already.
	Change *change.Seen
	// Report is what you file about docket itself.
	Report *report.Reports
	// Feed is what you are told that needs no answer.
	Feed *feed.Feed
	// Trend is what docket keeps of how the work goes over time.
	Trend *trend.Trends
	// Merge is the branches handed to docket to land on main.
	Merge *merge.Queue
	// Work is what docket last wrote down of each unit of work.
	Work *work.Units
	// Notification is whom docket may tell, and the key that signs what they get.
	Notification *notification.Devices
	// Scheduler is the runs of the beads docket starts by itself.
	Scheduler *scheduler.Runs

	// told tells each line to the projections that asked for it; see subscribe.
	told *projection.Set
}

// New returns Things that have applied no line.
func New() *Things {
	t := &Things{marks: newMarks(), Change: change.New(), Report: report.New(), Feed: feed.New(), Trend: trend.New(), Merge: merge.New(), Work: work.NewUnits(), Notification: notification.New()}
	t.Session = session.New(func() []string { return t.Landing.TabLabels() }, thread.RemoveCovers)
	t.Thread = thread.New(t.Session.Knows)
	t.Prompts = session.NewPrompts(thread.TextOf)
	t.Scheduler = scheduler.New(t.Session.LinkedFrom, t.idleWithNothingDue)
	t.Landing = landing.New(t.Session, t.Thread.OutstandingNames, t.Thread.HasOutstanding, t.Merge.NotLanded, func(id string) bool {
		_, waits := t.Prompts.Next(id)
		return waits
	})
	t.told = projection.New(t.checkAndFillIn, t.subscribe()...)
	return t
}

// idleWithNothingDue returns since when the session has been flagged as idle
// with nothing on its way to it, zero when it is not.
func (t *Things) idleWithNothingDue(id string) time.Time {
	_, waits := t.Prompts.Next(id)
	return t.Session.IdleWithNothingDue(id, waits, t.Thread.HasOutstanding, t.hidesIdle)
}

// Marked returns the line logged for the change id, its data cut down to what
// the reply takes, and whether one was: in this log file or the one before it,
// or, for a report, while it is not reviewed.
func (t *Things) Marked(id string) (log.Line, bool) {
	if l, ok := t.Change.First(id); ok {
		return l, true
	}
	return t.Report.FiledWith(id)
}

// Seq returns the seq of the last line applied, 0 before any.
func (t *Things) Seq() int {
	return t.told.Seq()
}

// noLineID is the LineID where the Things have applied no line.
const noLineID = "00000000"

// LineID returns 8 hex digits identifying the line applied at seq, the same
// after a replay of the same log unless SetLastLineID replaced it, or
// "00000000" when none was. It tells a seq of this log from the same seq of
// another.
func (t *Things) LineID(seq int) string {
	if id, ok := t.lineIDs[seq]; ok {
		return id
	}
	return noLineID
}

// SetLastLineID replaces the LineID of the last line applied with id, 8 hex
// digits, so that what was tagged with the former no longer matches.
func (t *Things) SetLastLineID(id string) {
	t.lineIDs[t.Seq()] = id
}

// lineID derives a line's LineID from the time it was written.
func lineID(l log.Line) string {
	sum := sha256.Sum256([]byte(l.At.UTC().Format(time.RFC3339Nano)))
	return fmt.Sprintf("%x", sum[:4])
}

// Removable reports whether a session.removed line of the session has something
// to remove: the board holds the session, the state it last said it is in, or a
// message not claimed.
func (t *Things) Removable(id string) bool {
	return t.Session.Removable(id, t.Prompts.HasMessage(id))
}

// Remember keeps the line for its change id only, so that Marked finds it, and
// changes nothing else. It refuses, with a *log.RefusalError, a line it cannot
// read the change id of or that has none.
func (t *Things) Remember(l log.Line) error {
	return t.Change.Remember(l)
}

// hidesIdle reports whether docket is to hide that the session is idle: its
// landing does, or a branch of it waits to land. The page, the nudge and the
// flag of a run ask it, so that they agree.
func (t *Things) hidesIdle(id string, ended bool) bool {
	return t.Landing.HidesIdle(id, ended) || t.Merge.NotLanded(id) != ""
}
