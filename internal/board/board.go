// Package board is all that docket knows from its log, built by applying the
// lines in order, with each thing that has its own package held in a field. It
// does no I/O.
package board

import (
	"crypto/sha256"
	"fmt"
	"time"

	"docket/internal/change"
	"docket/internal/feed"
	"docket/internal/log"
	"docket/internal/log/projection"
	"docket/internal/logline"
	"docket/internal/notification"
	"docket/internal/report"
	"docket/internal/richtext"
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
	Waiting   *Waiting `json:"waiting,omitempty"`
	IdleSince int64    `json:"idleSince,omitempty"`
	// LastPrompt and LastMessageDoc are the owner's last message and the
	// session's last response, set only with IdleSince.
	LastPrompt     string           `json:"lastPrompt,omitempty"`
	LastMessageDoc []richtext.Block `json:"lastMessageDoc,omitempty"`
	FirstPrompt    string           `json:"firstPrompt,omitempty"`
	// ScheduledFor is the bead the scheduler opened the session's tab for.
	ScheduledFor string    `json:"scheduledFor,omitempty"`
	Landing      bool      `json:"landing,omitempty"`
	LandNote     string    `json:"landNote,omitempty"`
	Closable     bool      `json:"closable,omitempty"`
	Ended        bool      `json:"ended,omitempty"`
	ReplacedBy   string    `json:"replacedBy,omitempty"`
	Messages     []Message `json:"messages,omitempty"`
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

// Batch is a sent set of answers or a message waiting to be claimed, with the
// prompt text. Kind is "message" for a message and "" for answers.
type Batch struct {
	ID   string
	Text string
	Kind string
}

// session is what docket keeps of a session on the board, but for its landing and
// its threads. A field kept over a restart also goes into sessions_file.go.
type session struct {
	ID      string
	Project string
	// Asked says that it has posted an ask, and Open holds the id of each thread
	// of it neither sent nor withdrawn. Neither is written: a load takes both from
	// the threads the file holds.
	Asked bool
	Open  map[string]bool
	// Tab is the token of the tab docket started the session in, Linked the
	// seq of the line that linked them; zero values for any other session.
	Tab         string
	FirstPrompt string
	Linked      int
	// Ended says that the session has ended or its tab is closed, until it posts
	// an ask. ReplacedTab is the token of the successor's tab, "" for a session
	// not replaced.
	Ended       bool
	ReplacedTab string
	// Changed is the seq of the last line that changed what the board shows of
	// the session besides its cards, its state and its landing.
	Changed int
	// Removed is the seq of the line that removed the session, 0 when it is on
	// the board.
	Removed int
	// MessageClaimed is the seq of the last line by which the session picked up
	// a message, 0 when it never has.
	MessageClaimed int
}

// sessions is what docket keeps of each session. A field kept over a restart also
// goes into sessions_file.go.
type sessions struct {
	Board []*session
	// States is what each session last said it is doing, whether or not it has
	// asked anything.
	States map[string]*heldState
	Names  map[string]sessionName
	// Stated holds each session that has said what it is doing, in the order of
	// its first state line.
	Stated []*statedSession
	// Off holds each session docket was turned off in that has not asked to land
	// since.
	Off map[string]bool
	// EndedAt holds the seq of each session's last session.ended line, also for a
	// session not on the board.
	EndedAt map[string]int
	// Tabs holds each tab docket opened, by token.
	Tabs map[string]tab
	// Folders are the project folders docket knows.
	Folders []string
	// LeftRemoved holds each session that left while it was removed, until its
	// next ask.
	LeftRemoved map[string]bool
	// landingTabs returns the tabs the landings name. Only a plan asks it.
	landingTabs func() []string
}

// tab is a tab docket opened.
type tab struct {
	Started logline.Started
	// Unused says that no session on the board had used it when the log file
	// started.
	Unused bool
}

// State is the board built from log lines, or from the state files and the lines
// they do not cover. It is not safe for concurrent use.
type State struct {
	projections
	marks

	// Thread is what sessions ask you, and what you answer.
	Thread *thread.Threads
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

	// told tells each line to the projections that asked for it; see subscribe.
	told *projection.Set
	// messageDocs holds the last message of each session a view has shown,
	// rendered.
	messageDocs map[string]messageDoc
}

// New returns an empty state.
func New() *State {
	s := &State{projections: newProjections(), marks: newMarks(), messageDocs: map[string]messageDoc{}, Change: change.New(), Report: report.New(), Feed: feed.New(), Work: work.NewUnits(), Notification: notification.New()}
	// All that a session and its landing may ask each other in a plan.
	s.landings.onBoard, s.landings.started = s.sessions.onBoard, s.sessions.started
	s.landingTabs = s.tabs
	s.Thread = thread.New(s.sessions.onBoard)
	s.told = projection.New(s.checkAndFillIn, s.subscribe()...)
	return s
}

// NextBatchID returns the id the next batch gets.
func (s *State) NextBatchID() string {
	return fmt.Sprintf("b%d", s.answers.Last+1)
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

// Knows reports whether the board holds the session: it has posted an ask or
// was linked to a tab docket started.
func (s *State) Knows(id string) bool {
	return s.session(id) != nil
}

// Project returns the project directory of the session, and whether the board
// holds the session.
func (s *State) Project(id string) (string, bool) {
	sess := s.session(id)
	if sess == nil {
		return "", false
	}
	return sess.Project, true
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
	for _, sess := range s.Board {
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
	for _, sess := range s.Board {
		if sess.Removed > 0 {
			if sess.Removed > seq {
				v.Sessions = append(v.Sessions, SessionView{Session: sess.ID, Name: s.Name(sess.ID), Project: sess.Project, Cards: []thread.Card{}, Removed: true})
			}
			continue
		}
		if sv := s.view(sess, s.Thread.ChangedSince(sess.ID, seq)); len(sv.Cards) > 0 || s.stateChangedAfter(sess.ID, seq) || s.nameChangedAfter(sess.ID, seq) || s.answers.messagesChangedAfter(sess.ID, seq) || max(sess.Changed, s.landingOf(sess.ID).Changed) > seq || s.runMarks[sess.ID] > seq {
			v.Sessions = append(v.Sessions, s.withMarks(sess, sv))
		}
	}
	v.Sessions = append(v.Sessions, s.statedViews(func(st *statedSession) (SessionView, bool) { return s.changedStated(st, seq) })...)
	return v
}

// withMarks is the view of the session with what the state adds to it.
func (s *State) withMarks(sess *session, sv SessionView) SessionView {
	sv.Waiting = s.waiting(sess.ID)
	sv.ReplacedBy = s.replacedBy(sess)
	sv.IdleSince = s.idleSince(sess, sv)
	sv.ScheduledFor = s.scheduler.scheduledFor(sess.Tab)
	return s.withAbout(sv)
}

// Projects returns the project folders docket knows, each once: those of each
// session it ever had on the board, and those of a log.started or a
// project.known line.
func (s *State) Projects() []string { return append([]string{}, s.Folders...) }

// view is the session with the cards.
func (s *State) view(sess *session, cards []thread.Card) SessionView {
	land := s.landingOf(sess.ID).Land
	sv := SessionView{Session: sess.ID, Project: sess.Project, Cards: cards, FirstPrompt: sess.FirstPrompt,
		Landing: land.inProgress() && land.Note == "", LandNote: land.Note,
		Closable: land.succeeded() && !land.Closed && !s.Thread.HasOutstanding(sess.ID),
		Ended:    sess.Ended && sess.ReplacedTab == ""}
	// An end takes the place of "landing", "landed" and the wait for the
	// hand-off, not of a failure; a replacement takes the place of every note.
	if sess.Ended {
		sv.Landing = false
		if sess.ReplacedTab != "" || land.landed() || land.Note == waitingNote {
			sv.LandNote = ""
		}
	}
	return sv
}

// NextBatch returns the session's oldest unclaimed batch, of answers or a
// message, also for a session the board does not hold.
func (s *State) NextBatch(id string) (Batch, bool) {
	for _, b := range s.answers.Waiting {
		if b.Session == id {
			return Batch{ID: b.ID, Text: b.Text, Kind: b.Kind}, true
		}
	}
	return Batch{}, false
}

// Remember keeps the line for its change id only, so that Marked finds it, and
// changes nothing else. It refuses, with a *log.RefusalError, a line it cannot
// read the change id of or that has none.
func (s *State) Remember(l log.Line) error {
	return s.Change.Remember(l)
}
