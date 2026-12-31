// Package landing is how a session finishes, from "I want to land" until its
// tab is closed or another session has taken over: the stages, when "land the
// plane" may be typed, which sessions are landing now, what holds back a nudge,
// asking again for the hand-off, when a landing is called off, when its tab may
// be closed, the texts docket types and starts the next session with, and the
// steps of a land, of the wait for its hand-off, of the closes docket makes and
// of the restart in their order, with Rex, the hand-off's file, what opens a tab
// and the locks of a start and a close handed in. Running Rex, to type into the
// tab and to close it, is not of it.
package landing

import (
	"cmp"
	"time"

	"docket/internal/log"
	"docket/internal/log/projection"
	"docket/internal/logline"
	"docket/internal/session"
)

// The notes of a land that had nothing to hand over and of one docket has asked
// for its hand-off.
const (
	landedNote  = "landed"
	waitingNote = "waiting for hand-off"
)

// Landings are how each session lands. They change by a line alone, told to their
// Projection, and are not safe for concurrent use.
type Landings struct {
	// bySession holds the landing of each session on the board that has had a line
	// change it.
	bySession map[string]*Kept
	// sessions is what docket knows of each session. A plan and a question ask
	// it, never a change.
	sessions *session.Sessions
	// outstandingNames names the threads of a session neither sent nor withdrawn,
	// for a refusal, "" for none, and hasOutstanding reports whether it has one.
	outstandingNames func(session string) string
	hasOutstanding   func(session string) bool
	// notLanded says that branches of a session wait to land, for a refusal, ""
	// when none does.
	notLanded func(session string) string
	// promptWaits reports whether an answer or a message waits for the session.
	promptWaits func(session string) bool
}

// New returns Landings with none, of the sessions. outstandingNames names the
// threads of a session neither sent nor withdrawn, "" for none, hasOutstanding
// reports whether it has one, notLanded says that branches of it wait, "" when
// none does, and promptWaits whether an answer or a message waits for it. Only
// the questions ask the four, never a plan or a change.
func New(sessions *session.Sessions, outstandingNames func(session string) string,
	hasOutstanding func(session string) bool, notLanded func(session string) string, promptWaits func(session string) bool,
) *Landings {
	return &Landings{bySession: map[string]*Kept{}, sessions: sessions,
		outstandingNames: outstandingNames, hasOutstanding: hasOutstanding, notLanded: notLanded, promptWaits: promptWaits}
}

// Projection returns what the Landings take of the log, their part of the state
// file in.
func (ls *Landings) Projection(in *projection.File) projection.Projection {
	return projection.Projection{In: in, Takes: map[string]projection.Plan{
		logline.ActionPosted: ls.planPosted, logline.ActionSessionState: ls.planWritten,
		logline.ActionStarted: ls.planStarted, logline.ActionClosed: ls.planClosed, logline.ActionEnded: ls.planEnded,
		logline.ActionRemoved: ls.planRemoved, logline.ActionSessionLeft: ls.planLeft,
		logline.ActionLandRequested: ls.planLand, logline.ActionLandTyped: ls.planLand, logline.ActionLandFailed: ls.planLand, logline.ActionLandCalledOff: ls.planLand,
		logline.ActionHandOffComplete: ls.planLand, logline.ActionHandOffPasted: ls.planLand, logline.ActionHandOffAskedAgain: ls.planLand, logline.ActionHandOffAskFailed: ls.planLand,
		logline.ActionRestartOpening: ls.planLand, logline.ActionRestartFailed: ls.planLand, logline.ActionReplaced: ls.planLand, logline.ActionCloseFailed: ls.planLand, logline.ActionCloseLeft: ls.planLand,
		logline.ActionMergeRequested: ls.planHandedIn,
	}}
}

// Part returns what the Landings hold of their state file: the landing of each
// session.
func (ls *Landings) Part() map[string]*Kept { return ls.bySession }

// SetPart takes what was read of the state file for the Landings.
func (ls *Landings) SetPart(bySession map[string]*Kept) { ls.bySession = bySession }

// Kept is what docket keeps of how a session lands. The zero value is that of
// a session with nothing kept. A field kept over a restart also goes into
// sessions_file.go in things.
type Kept struct {
	// Land is how far its last land has come.
	Land Progress
	// FirstAsk is the first card posted since the session last asked to land, or
	// ever when it has not, "" for none.
	FirstAsk string
	// FirstBranch is the first branch handed in since the session last asked to
	// land, or ever when it has not, "" for none.
	FirstBranch string
	// LastStopped is the seq of the last line that stopped its landing: a remove,
	// or an end with no finished hand-off.
	LastStopped int
	// Changed is the seq of the last line that changed what the board shows of the
	// landing.
	Changed int
}

// landingOf returns the landing of the session, the zero value for one with
// nothing kept.
func (ls *Landings) landingOf(id string) Kept {
	if kept := ls.bySession[id]; kept != nil {
		return *kept
	}
	return Kept{}
}

// kept returns what is kept of the session's landing, to change it. The session
// is on the board, or put there by the same line.
func (ls *Landings) kept(id string) *Kept {
	kept := ls.bySession[id]
	if kept == nil {
		kept = &Kept{}
		ls.bySession[id] = kept
	}
	return kept
}

// TabLabels returns the tab labels each landing names of its successor's tab,
// opened or to be opened, "" for one that names none.
func (ls *Landings) TabLabels() []string {
	var tabLabels []string
	for _, l := range ls.bySession {
		tabLabels = append(tabLabels, l.Land.Opening, l.Land.Next)
	}
	return tabLabels
}

// Progress is how far the last land of a session has come.
type Progress struct {
	// requested and typed are the seqs of the land.requested and land.typed
	// lines; typed is 0 unless the session is landing or has landed.
	Requested, Typed int
	TypedAt          time.Time
	// note is what the board shows in place of "landing".
	Note    string
	Asked   bool
	Pasted  string
	HandOff string
	Opening string
	Next    string
	Closed  bool
	// over says that docket has nothing more to do, and failed that this is
	// because the restart failed.
	Over, Failed bool
	// CloseFailed says that docket failed to close the tab of the landed session,
	// Written that a state it said since the land holds a message the owner
	// wrote, and Left that docket left the tab of a landed session, or of one it
	// restarted, to the owner, as session.close-left says.
	CloseFailed, Written, Left bool
}

// label sets the note the board shows of the land, as of the line at seq.
func (l *Kept) label(seq int, note string) {
	l.Changed, l.Land.Note = seq, note
}

// stop ends a land still in progress, as of the line at seq, after which the
// board shows note of it. A land not yet logged as typed never starts.
func (l *Kept) stop(seq int, note string) {
	if l.Land.inProgress() {
		l.Land.Typed = 0
		l.label(seq, note)
	}
	l.LastStopped = seq
}

// end takes the end of the session, as of the line at seq: it stops a land not yet
// logged as typed and a landing with no finished hand-off.
func (l *Kept) end(seq int) {
	if l.Land.Typed > 0 && (l.Land.HandOff != "" || l.Land.Over) {
		return
	}
	note := l.Land.Note
	if note == waitingNote {
		note = ""
	}
	l.stop(seq, note)
}

// goesOn reports whether docket is still landing or restarting the session.
// running says that it is running a land of it now.
func (l Kept) goesOn(running bool) bool {
	// Now goes on marking a land that is over.
	if running && (!l.Land.Over || l.Land.Requested > l.Land.Typed) {
		return true
	}
	return l.Land.inProgress()
}

// restartFailed reports whether docket could not start the session's successor.
func (l Kept) restartFailed() bool { return l.Land.Failed }

// closeFailed reports whether docket failed to close the session's tab, and it is
// not closed since.
func (l Kept) closeFailed() bool { return l.Land.CloseFailed && !l.Land.Closed }

// inProgress reports whether docket has typed the land and still has something to
// do about it.
func (l Progress) inProgress() bool {
	return l.Typed > 0 && !l.Over
}

// succeeded reports whether the land is over and has not failed: it landed with
// nothing to hand over, or the session was replaced.
func (l Progress) succeeded() bool {
	return l.Over && !l.Failed
}

// landed reports whether the land is over with nothing to hand over. A failed
// restart has not landed, with a hand-off or without one.
func (l Progress) landed() bool {
	return l.succeeded() && l.HandOff == ""
}

// shown is what the board shows of the land: whether the session is landing, and
// the note it shows in place of that. An end takes the place of "landing",
// "landed" and the wait for the hand-off, not of a failure; a replacement takes
// the place of every note.
func (l Progress) shown(ended, replaced bool) (landing bool, note string) {
	if !ended {
		return l.inProgress() && l.Note == "", l.Note
	}
	if replaced || l.landed() || l.Note == waitingNote {
		return false, ""
	}
	return false, l.Note
}

// Shown returns what the board shows of the landing of the session: whether it
// is landing, the note it shows in place of that, and whether its tab can be
// closed, as it has landed with nothing to hand over or been replaced, is still
// open and each of its threads is sent or withdrawn.
func (ls *Landings) Shown(sess *session.Session) (landing bool, note string, closable bool) {
	land := ls.landingOf(sess.ID).Land
	landing, note = land.shown(sess.Ended, sess.ReplacedTabLabel != "")
	return landing, note, land.succeeded() && !land.Closed && !ls.hasOutstanding(sess.ID)
}

// ChangedAfter reports whether a line after seq changed what the board shows of
// the landing of the session.
func (ls *Landings) ChangedAfter(id string, seq int) bool { return ls.landingOf(id).Changed > seq }

// Keeps reports whether the landing of the session keeps it on the board: while
// docket is landing or restarting it, its restart failed and the owner has not
// removed it, which removed says, or docket is still to close its tab. running
// says that docket is running a land of it now.
func (ls *Landings) Keeps(id string, running, removed bool) bool {
	land := ls.landingOf(id)
	if land.goesOn(running) {
		return true
	}
	if _, pending := ls.pendingClose(id); pending {
		return true
	}
	return land.restartFailed() && !removed
}

// HidesIdle reports whether the landing of a session not replaced hides that it
// is idle, given whether it has ended: while the board shows it as landing,
// landed or waiting for its hand-off, and while docket failed to close its tab
// and that is open.
func (ls *Landings) HidesIdle(id string, ended bool) bool {
	kept := ls.landingOf(id)
	landing, note := kept.Land.shown(ended, false)
	return landing || note == landedNote || note == waitingNote || kept.closeFailed()
}

// RestartPending reports whether a restart has logged tabLabel for its
// successor's tab, has not logged that tab, and has neither failed nor been
// called off. It is never true for "".
func (ls *Landings) RestartPending(tabLabel string) bool {
	if tabLabel == "" {
		return false
	}
	for _, l := range ls.bySession {
		if l.Land.Opening == tabLabel && l.Land.Next == "" && l.Land.inProgress() {
			return true
		}
	}
	return false
}

// NewAsk returns the first card the session posted since it asked to land, or
// "", also for a session not on the board.
func (ls *Landings) NewAsk(id string) string { return ls.landingOf(id).FirstAsk }

// NewBranch returns the first branch the session handed in since it asked to
// land, or "", also for a session docket did not start.
func (ls *Landings) NewBranch(id string) string { return ls.landingOf(id).FirstBranch }

// LandStoppedSince reports whether a line after seq stopped the landing of the
// session: a remove, whether or not that took it off the board, or an end with
// no finished hand-off.
func (ls *Landings) LandStoppedSince(id string, seq int) bool {
	return ls.landingOf(id).LastStopped > seq
}

// Unfinished reports whether the session is landing and has no finished
// hand-off, so that an end of it stops the landing.
func (ls *Landings) Unfinished(id string) bool {
	land := ls.landingOf(id).Land
	return land.inProgress() && land.HandOff == ""
}

// planPosted takes an asks.posted line, which puts its session on the board.
func (ls *Landings) planPosted(l log.Line) (func(), error) {
	d, err := logline.ReadPosted(l)
	if err != nil {
		return nil, err
	}
	return func() {
		if kept := ls.kept(l.Session); kept.FirstAsk == "" {
			kept.FirstAsk = d.Asks[0].ID
		}
	}, nil
}

// planHandedIn takes a merge.requested line of a session docket started.
func (ls *Landings) planHandedIn(l log.Line) (func(), error) {
	var d logline.MergeRequested
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	if !ls.sessions.Started(l.Session) {
		return nil, nil
	}
	return func() {
		if kept := ls.kept(l.Session); kept.FirstBranch == "" {
			kept.FirstBranch = d.Branch
		}
	}, nil
}

// planLand takes a line of a land or of what follows it.
func (ls *Landings) planLand(l log.Line) (func(), error) {
	if !ls.sessions.Started(l.Session) {
		return nil, refuseNotStarted()
	}
	switch l.Action {
	case logline.ActionLandRequested:
		return func() {
			kept := ls.kept(l.Session)
			kept.Land.Requested, kept.FirstAsk, kept.FirstBranch = l.Seq, "", ""
		}, nil
	case logline.ActionLandTyped:
		return func() {
			kept := ls.kept(l.Session)
			// A stop since the request came while the land was still being typed.
			if kept.LastStopped > kept.Land.Requested {
				return
			}
			kept.Land = Progress{Requested: kept.Land.Requested, Typed: l.Seq, TypedAt: l.At}
			kept.Changed = l.Seq
		}, nil
	case logline.ActionLandFailed:
		return func() {}, nil
	}
	if err := ls.checkTyped(l.Session); err != nil {
		return nil, err
	}
	return planAfterLand(l, ls.kept(l.Session))
}

// planAfterLand takes a line that follows the typed land kept.
func planAfterLand(l log.Line, kept *Kept) (func(), error) {
	switch l.Action {
	case logline.ActionLandCalledOff:
		var d logline.CalledOff
		if err := logline.Read(l, &d); err != nil {
			return nil, err
		}
		return func() {
			kept.Land.Typed = 0
			note := "landing called off: new thread " + d.Thread
			if d.Branch != "" {
				note = "landing called off: " + d.Branch + " is to land first"
			}
			kept.label(l.Seq, note)
		}, nil
	case logline.ActionHandOffComplete:
		var d logline.HandOffComplete
		if err := logline.Read(l, &d); err != nil {
			return nil, err
		}
		if thread := kept.FirstAsk; thread != "" {
			return nil, log.Refuse(log.Conflict, "session %s posted thread %s since its land", l.Session, thread)
		}
		return func() {
			kept.Land.HandOff = d.HandOff
			note := ""
			if d.HandOff == "" {
				kept.Land.Over, note = true, landedNote
			}
			kept.label(l.Seq, note)
		}, nil
	case logline.ActionCloseFailed:
		var d logline.CloseFailed
		if err := logline.Read(l, &d); err != nil {
			return nil, err
		}
		return func() {
			kept.Land.CloseFailed = true
			kept.label(l.Seq, d.Error)
		}, nil
	case logline.ActionCloseLeft:
		return func() { kept.Land.Left = true }, nil
	case logline.ActionHandOffPasted:
		var d logline.HandOffPasted
		if err := logline.Read(l, &d); err != nil {
			return nil, err
		}
		return func() { kept.Land.Pasted = d.Block }, nil
	case logline.ActionHandOffAskedAgain:
		return func() {
			kept.Land.Asked = true
			kept.label(l.Seq, waitingNote)
		}, nil
	case logline.ActionHandOffAskFailed:
		var d logline.AskFailed
		if err := logline.Read(l, &d); err != nil {
			return nil, err
		}
		return func() {
			kept.Land.Asked = true
			kept.label(l.Seq, d.Error)
		}, nil
	case logline.ActionRestartOpening:
		var d logline.RestartOpening
		if err := logline.Read(l, &d); err != nil {
			return nil, err
		}
		return func() { kept.Land.Opening = d.TabLabel }, nil
	case logline.ActionRestartFailed:
		var d logline.RestartFailed
		if err := logline.Read(l, &d); err != nil {
			return nil, err
		}
		return func() {
			kept.Land.Over, kept.Land.Failed = true, true
			kept.label(l.Seq, "restart failed: "+d.Error)
		}, nil
	}
	var d logline.Replaced
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	return func() {
		kept.Land.Over = true
		kept.label(l.Seq, d.CloseError)
	}, nil
}

// planStarted takes a session.started line. One logged under a session with a
// hand-off is the start of its successor.
func (ls *Landings) planStarted(l log.Line) (func(), error) {
	var d logline.Started
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	if ls.landingOf(l.Session).Land.HandOff == "" {
		return nil, nil
	}
	return func() { ls.kept(l.Session).Land.Next = d.TabLabel }, nil
}

// planEnded takes a session.ended line.
func (ls *Landings) planEnded(l log.Line) (func(), error) {
	if !ls.sessions.Knows(l.Session) {
		return nil, nil
	}
	return func() { ls.kept(l.Session).end(l.Seq) }, nil
}

// planClosed takes a session.closed line, also for a session that is not landing.
func (ls *Landings) planClosed(l log.Line) (func(), error) {
	var d logline.Closed
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	id := cmp.Or(d.Session, l.Session)
	if !ls.sessions.Knows(id) {
		return nil, nil
	}
	return func() {
		kept := ls.kept(id)
		kept.Land.Closed, kept.Changed = true, l.Seq
	}, nil
}

// planRemoved takes a session.removed line, which stops the landing even when it
// leaves the session on the board.
func (ls *Landings) planRemoved(l log.Line) (func(), error) {
	var d logline.Removed
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	if !ls.sessions.Knows(d.Session) {
		return nil, nil
	}
	return func() { ls.kept(d.Session).stop(l.Seq, "") }, nil
}

// planLeft takes a session.left line.
func (ls *Landings) planLeft(l log.Line) (func(), error) {
	return func() { delete(ls.bySession, l.Session) }, nil
}

// refuseNotStarted is the Conflict Refusal of a session docket has no tab of.
func refuseNotStarted() error {
	return log.Refuse(log.Conflict, "Docket did not start this session, so it cannot land it.")
}

// CheckClosing returns a Conflict Refusal unless a session.closed line of the
// session would close it: for one docket did not start, and for one that is not
// landing. Replay takes such a line all the same, so it is to be asked before
// one is logged.
func (ls *Landings) CheckClosing(id string) error {
	if !ls.sessions.Started(id) {
		return refuseNotStarted()
	}
	return ls.checkTyped(id)
}

// checkTyped returns a Conflict Refusal unless the session is landing or has
// landed.
func (ls *Landings) checkTyped(id string) error {
	if ls.landingOf(id).Land.Typed == 0 {
		return log.Refuse(log.Conflict, "session %s is not landing", id)
	}
	return nil
}
