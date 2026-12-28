// Package board is all that docket knows from its log, built by applying the
// lines in order, with each thing that has its own package held in a field. It
// does no I/O.
package board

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
	"docket/internal/richtext"
	"docket/internal/session"
	"docket/internal/session/landing"
	"docket/internal/thread"
	"docket/internal/work"
)

// SessionView is one session's cards. FirstPrompt is empty unless docket
// started the session; Landing says docket has typed "land the plane" into it,
// and LandNote, when not empty, says in its place how the land has gone.
// Closable says that the session has landed with nothing to hand over or been
// replaced, its tab is still open and each of its cards is sent or withdrawn.
// Ended says that the session has ended or docket has closed its tab, and it has
// posted no ask since. ReplacedBy, empty unless a successor replaced the
// session, is the session that last reported in from the successor's tab, else
// that tab's token. A replaced session is not
// marked Ended and, once it has ended, shows neither Landing nor LandNote; any
// other ended session shows no Landing, and no LandNote of having landed or of
// waiting for its hand-off. IdleSince is 0 unless the session is flagged: it
// last said it is idle, docket has not been turned off in it since, each of its
// cards is sent or withdrawn, it is not replaced, and it shows neither Landing
// nor a LandNote of having landed or of waiting for its hand-off. It is then the
// time, in unix ms, of the state that began the current run of idle states.
// Messages are those not claimed, oldest first. A session the board does not
// hold has only its id, its name, the project it posted, its Messages and,
// while flagged, IdleSince, with Ended if it has ever ended or been closed.
type SessionView struct {
	Session string `json:"session"`
	// Name is empty for a session never named.
	Name    string        `json:"name,omitempty"`
	Project string        `json:"project"`
	Cards   []thread.Card `json:"cards"`
	// Waiting is nil unless the session is waiting.
	Waiting   *session.Waiting `json:"waiting,omitempty"`
	IdleSince int64            `json:"idleSince,omitempty"`
	// LastPrompt and LastMessageDoc are the owner's last message and the
	// session's last response, set only with IdleSince.
	LastPrompt     string           `json:"lastPrompt,omitempty"`
	LastMessageDoc []richtext.Block `json:"lastMessageDoc,omitempty"`
	FirstPrompt    string           `json:"firstPrompt,omitempty"`
	// ScheduledFor is the bead the scheduler opened the session's tab for.
	ScheduledFor string            `json:"scheduledFor,omitempty"`
	Landing      bool              `json:"landing,omitempty"`
	LandNote     string            `json:"landNote,omitempty"`
	Closable     bool              `json:"closable,omitempty"`
	Ended        bool              `json:"ended,omitempty"`
	ReplacedBy   string            `json:"replacedBy,omitempty"`
	Messages     []session.Message `json:"messages,omitempty"`
	// Removed says that the owner removed the session; it then carries no cards
	// and nothing else but its id, name and project.
	Removed bool `json:"removed,omitempty"`
}

// View is the board, whole or a selection of its cards; Seq is the last log
// seq applied.
type View struct {
	Seq      int           `json:"seq"`
	Sessions []SessionView `json:"sessions"`
}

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

// Shown returns the board as the page first loads it: every session not removed,
// each with its cards that are neither sent nor withdrawn, then, in the order of
// their first state line, each session the board does not hold that is flagged
// as idle or has a message not claimed. Its Cards and Sessions are never nil.
func (s *State) Shown() View {
	v := View{Seq: s.Seq(), Sessions: []SessionView{}}
	for _, sess := range s.Session.Board {
		if sess.Removed > 0 {
			continue
		}
		v.Sessions = append(v.Sessions, s.withMarks(sess, s.view(sess, s.Thread.Open(sess.ID))))
	}
	v.Sessions = append(v.Sessions, s.statedViews(s.shownStated)...)
	return v
}

// ChangedSince returns the cards changed by a line after seq, or quoting a card
// so changed, whatever their status, under their sessions; a session with none
// is left out unless its state changed, it was linked, or what is shown of its
// land, its end or its replacement changed after seq, a message of it was added,
// claimed or dropped after it, or a scheduler.started line after it named it.
// A removed session is listed, marked Removed and with no cards, only when it
// was removed after seq. A session the board does not hold is also listed, after
// the others: flagged as idle when its state changed after seq, without
// IdleSince when its flag went after seq, and with what messages it has when
// one was added, claimed or dropped after seq. Its Cards and Sessions are never
// nil.
func (s *State) ChangedSince(seq int) View {
	v := View{Seq: s.Seq(), Sessions: []SessionView{}}
	for _, sess := range s.Session.Board {
		if sess.Removed > 0 {
			if sess.Removed > seq {
				v.Sessions = append(v.Sessions, SessionView{Session: sess.ID, Name: s.Session.Name(sess.ID), Project: sess.Project, Cards: []thread.Card{}, Removed: true})
			}
			continue
		}
		if sv := s.view(sess, s.Thread.ChangedSince(sess.ID, seq)); len(sv.Cards) > 0 || s.Session.StateChangedAfter(sess.ID, seq) || s.Session.NameChangedAfter(sess.ID, seq) || s.Prompts.MessagesChangedAfter(sess.ID, seq) || sess.Changed > seq || s.Landing.ChangedAfter(sess.ID, seq) || s.Scheduler.MarkedAfter(sess.ID, seq) {
			v.Sessions = append(v.Sessions, s.withMarks(sess, sv))
		}
	}
	v.Sessions = append(v.Sessions, s.statedViews(func(st *session.StatedSession) (SessionView, bool) { return s.changedStated(st, seq) })...)
	return v
}

// withMarks is the view of the session with what the state adds to it.
func (s *State) withMarks(sess *session.Session, sv SessionView) SessionView {
	sv.Waiting = s.Session.Waiting(sess.ID)
	sv.ReplacedBy = s.Session.ReplacedBy(sess)
	sv.IdleSince = s.Session.IdleSince(sess, s.Thread.HasOutstanding, s.Landing.HidesIdle)
	sv.ScheduledFor = s.Scheduler.ScheduledFor(sess.Tab)
	return s.withAbout(sv)
}

// withAbout is the view with the session's name, its messages not claimed and,
// while it is flagged as idle, the last message and the last prompt of its
// state.
func (s *State) withAbout(sv SessionView) SessionView {
	sv.Name = s.Session.Name(sv.Session)
	sv.Messages = s.Prompts.Messages(sv.Session)
	if sv.IdleSince == 0 {
		return sv
	}
	held := s.Session.States[sv.Session]
	sv.LastPrompt = held.State.LastPrompt
	if held.State.LastMessage != "" {
		sv.LastMessageDoc = s.Session.RenderedMessage(sv.Session)
	}
	return sv
}

// Removable reports whether a session.removed line of the session has something
// to remove: the board holds the session, the state it last said it is in, or a
// message not claimed.
func (s *State) Removable(id string) bool {
	return s.Session.Removable(id, s.Prompts.HasMessage(id))
}

// view is the session with the cards.
func (s *State) view(sess *session.Session, cards []thread.Card) SessionView {
	isLanding, note, closable := s.Landing.Shown(sess)
	sv := SessionView{Session: sess.ID, Project: sess.Project, Cards: cards, FirstPrompt: sess.FirstPrompt,
		Landing: isLanding, LandNote: note,
		Closable: closable,
		Ended:    sess.Ended && sess.ReplacedTab == ""}
	return sv
}

// Remember keeps the line for its change id only, so that Marked finds it, and
// changes nothing else. It refuses, with a *log.RefusalError, a line it cannot
// read the change id of or that has none.
func (s *State) Remember(l log.Line) error {
	return s.Change.Remember(l)
}
