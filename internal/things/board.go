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
	"docket/internal/notification"
	"docket/internal/report"
	"docket/internal/session"
	"docket/internal/session/landing"
	"docket/internal/thread"
	"docket/internal/work"
)

// State is the board built from log lines, or from the state files and the lines
// they do not cover. It is not safe for concurrent use.
type State struct {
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
	// Work is what docket last wrote down of each unit of work.
	Work *work.Units
	// Notification is whom docket may tell, and the key that signs what they get.
	Notification *notification.Devices
	// Scheduler is the runs of the beads docket starts by itself.
	Scheduler *scheduler.Runs

	// told tells each line to the projections that asked for it; see subscribe.
	told *projection.Set
}

// New returns an empty state.
func New() *State {
	s := &State{marks: newMarks(), Change: change.New(), Report: report.New(), Feed: feed.New(), Work: work.NewUnits(), Notification: notification.New()}
	s.Session = session.New(func() []string { return s.Landing.Tabs() }, thread.Names)
	s.Thread = thread.New(s.Session.Knows)
	s.Prompts = session.NewPrompts(thread.TextOf)
	s.Scheduler = scheduler.New(s.Session.LinkedFrom, s.idleWithNothingDue)
	s.Landing = landing.New(s.Session, s.Thread.OutstandingNames, s.Thread.HasOutstanding, func(id string) bool {
		_, waits := s.Prompts.NextBatch(id)
		return waits
	})
	s.told = projection.New(s.checkAndFillIn, s.subscribe()...)
	return s
}

// idleWithNothingDue returns since when the session has been flagged as idle
// with nothing on its way to it, zero when it is not.
func (s *State) idleWithNothingDue(id string) time.Time {
	_, waits := s.Prompts.NextBatch(id)
	return s.Session.IdleWithNothingDue(id, waits, s.Thread.HasOutstanding, s.Landing.HidesIdle)
}

// Marked returns the line logged for the change id, its data cut down to what
// the reply takes, and whether one was: in this log file or the one before it,
// or, for a report, while it is not reviewed.
func (s *State) Marked(id string) (log.Line, bool) {
	if l, ok := s.Change.First(id); ok {
		return l, true
	}
	return s.Report.FiledWith(id)
}

// Seq returns the seq of the last line applied, 0 before any.
func (s *State) Seq() int {
	return s.told.Seq()
}

// noLineID is the LineID where the state has applied no line.
const noLineID = "00000000"

// LineID returns 8 hex digits identifying the line applied at seq, the same
// after a replay of the same log unless SetLastLineID replaced it, or
// "00000000" when none was. It tells a seq of this log from the same seq of
// another.
func (s *State) LineID(seq int) string {
	if id, ok := s.lineIDs[seq]; ok {
		return id
	}
	return noLineID
}

// SetLastLineID replaces the LineID of the last line applied with id, 8 hex
// digits, so that what was tagged with the former no longer matches.
func (s *State) SetLastLineID(id string) {
	s.lineIDs[s.Seq()] = id
}

// lineID derives a line's LineID from the time it was written.
func lineID(l log.Line) string {
	sum := sha256.Sum256([]byte(l.At.UTC().Format(time.RFC3339Nano)))
	return fmt.Sprintf("%x", sum[:4])
}

// Removable reports whether a session.removed line of the session has something
// to remove: the board holds the session, the state it last said it is in, or a
// message not claimed.
func (s *State) Removable(id string) bool {
	return s.Session.Removable(id, s.Prompts.HasMessage(id))
}

// Remember keeps the line for its change id only, so that Marked finds it, and
// changes nothing else. It refuses, with a *log.RefusalError, a line it cannot
// read the change id of or that has none.
func (s *State) Remember(l log.Line) error {
	return s.Change.Remember(l)
}
