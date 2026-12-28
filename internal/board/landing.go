package board

import (
	"cmp"
	"time"

	"docket/internal/log"
	"docket/internal/logline"
)

// The notes of a land that had nothing to hand over and of one docket has asked
// for its hand-off.
const (
	landedNote  = "landed"
	waitingNote = "waiting for hand-off"
)

// landings is what docket keeps of how each session lands.
type landings struct {
	// bySession holds the landing of each session on the board that has had a line
	// change it.
	bySession map[string]*landing
	// onBoard reports whether the board holds the session, and started whether
	// docket started it. Only a plan or the server asks them, never a change.
	onBoard, started func(session string) bool
}

func newLandings() landings { return landings{bySession: map[string]*landing{}} }

// landing is what docket keeps of how a session lands. The zero value is that of
// a session with nothing kept. A field kept over a restart also goes into
// sessions_file.go.
type landing struct {
	// Land is how far its last land has come.
	Land land
	// FirstAsk is the first card posted since the session last asked to land, or
	// ever when it has not, "" for none.
	FirstAsk string
	// LastStopped is the seq of the last line that stopped its landing: a remove,
	// or an end with no finished hand-off.
	LastStopped int
	// Changed is the seq of the last line that changed what the board shows of the
	// landing.
	Changed int
}

// landingOf returns the landing of the session, the zero value for one with
// nothing kept.
func (ls *landings) landingOf(id string) landing {
	if kept := ls.bySession[id]; kept != nil {
		return *kept
	}
	return landing{}
}

// kept returns what is kept of the session's landing, to change it. The session
// is on the board, or put there by the same line.
func (ls *landings) kept(id string) *landing {
	kept := ls.bySession[id]
	if kept == nil {
		kept = &landing{}
		ls.bySession[id] = kept
	}
	return kept
}

// tabs returns the tab each landing names as its successor's, opened or to be
// opened, "" for one that names none.
func (ls *landings) tabs() []string {
	var tabs []string
	for _, l := range ls.bySession {
		tabs = append(tabs, l.Land.Opening, l.Land.Next)
	}
	return tabs
}

// land is how far the last land of a session has come.
type land struct {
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
func (l *landing) label(seq int, note string) {
	l.Changed, l.Land.Note = seq, note
}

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

// stop ends a land still in progress, as of the line at seq, after which the
// board shows note of it. A land not yet logged as typed never starts.
func (l *landing) stop(seq int, note string) {
	if l.Land.inProgress() {
		l.Land.Typed = 0
		l.label(seq, note)
	}
	l.LastStopped = seq
}

// end takes the end of the session, as of the line at seq: it stops a land not yet
// logged as typed and a landing with no finished hand-off.
func (l *landing) end(seq int) {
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
func (l landing) goesOn(running bool) bool {
	// The server goes on marking a land that is over.
	if running && (!l.Land.Over || l.Land.Requested > l.Land.Typed) {
		return true
	}
	return l.Land.inProgress()
}

// restartFailed reports whether docket could not start the session's successor.
func (l landing) restartFailed() bool { return l.Land.Failed }

// closeFailed reports whether docket failed to close the session's tab, and it is
// not closed since.
func (l landing) closeFailed() bool { return l.Land.CloseFailed && !l.Land.Closed }

// ClaimedMessageSinceLand reports whether the session, if the board holds it,
// has picked up a message since it last asked to land, also one picked up while
// the land was typed.
func (s *State) ClaimedMessageSinceLand(id string) bool {
	sess := s.Session.Find(id)
	return sess != nil && sess.MessageClaimed > s.landingOf(id).Land.Requested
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
		return "", refuseNotStarted()
	}
	if underWay || s.landingOf(id).Land.Typed > 0 {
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
	sess, land := s.Session.Find(id), s.landingOf(id).Land
	switch {
	case sess == nil || sess.Tab == "":
		return "", log.Refuse(log.Conflict, "%s was not opened by docket", id)
	case land.Closed:
		return "", log.Refuse(log.Conflict, "%s is already closed", id)
	case !land.succeeded():
		return "", log.Refuse(log.Conflict, "%s has not landed", id)
	}
	if names := s.Thread.OutstandingNames(id); names != "" {
		return "", log.Refuse(log.Conflict, "%s has outstanding threads: %s", id, names)
	}
	return s.Session.Tabs[sess.Tab].Started.Window, nil
}

// inProgress reports whether docket has typed the land and still has something to
// do about it.
func (l land) inProgress() bool {
	return l.Typed > 0 && !l.Over
}

// succeeded reports whether the land is over and has not failed: it landed with
// nothing to hand over, or the session was replaced.
func (l land) succeeded() bool {
	return l.Over && !l.Failed
}

// landed reports whether the land is over with nothing to hand over. A failed
// restart has not landed, with a hand-off or without one.
func (l land) landed() bool {
	return l.succeeded() && l.HandOff == ""
}

// shown is what the board shows of the land: whether the session is landing, and
// the note it shows in place of that. An end takes the place of "landing",
// "landed" and the wait for the hand-off, not of a failure; a replacement takes
// the place of every note.
func (l land) shown(ended, replaced bool) (landing bool, note string) {
	if !ended {
		return l.inProgress() && l.Note == "", l.Note
	}
	if replaced || l.landed() || l.Note == waitingNote {
		return false, ""
	}
	return false, l.Note
}

// hidesIdle reports whether the landing of a session not replaced hides that it
// is idle, given whether it has ended: while the board shows it as landing,
// landed or waiting for its hand-off, and while docket failed to close its tab
// and that is open.
func (ls *landings) hidesIdle(id string, ended bool) bool {
	kept := ls.landingOf(id)
	landing, note := kept.Land.shown(ended, false)
	return landing || note == landedNote || note == waitingNote || kept.closeFailed()
}

// RestartPending reports whether a restart has logged the token for its
// successor's tab, has not logged that tab, and has neither failed nor been
// called off. It is never true for "".
func (ls *landings) RestartPending(token string) bool {
	if token == "" {
		return false
	}
	for _, l := range ls.bySession {
		if l.Land.Opening == token && l.Land.Next == "" && l.Land.inProgress() {
			return true
		}
	}
	return false
}

// NewAsk returns the first card the session posted since it asked to land, or
// "", also for a session not on the board.
func (ls *landings) NewAsk(id string) string { return ls.landingOf(id).FirstAsk }

// Landings returns, in board order, each land docket typed and still has
// something to do about.
func (s *State) Landings() []Landing {
	var landings []Landing
	for _, sess := range s.Session.Board {
		d := s.landingOf(sess.ID).Land
		if !d.inProgress() {
			continue
		}
		landings = append(landings, Landing{Session: sess.ID, Seq: d.Typed, TypedAt: d.TypedAt, Started: s.Session.Tabs[sess.Tab].Started,
			Asked: d.Asked, Pasted: d.Pasted, HandOff: d.HandOff, Opening: d.Opening, Next: d.Next, Closed: d.Closed, Left: d.Left})
	}
	return landings
}

// LandStoppedSince reports whether a line after seq stopped the landing of the
// session: a remove, whether or not that took it off the board, or an end with
// no finished hand-off.
func (ls *landings) LandStoppedSince(id string, seq int) bool {
	return ls.landingOf(id).LastStopped > seq
}

// planPosted takes an asks.posted line, which puts its session on the board.
func (ls *landings) planPosted(l log.Line) (func(), error) {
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

// planLand takes a line of a land or of what follows it.
func (ls *landings) planLand(l log.Line) (func(), error) {
	if !ls.started(l.Session) {
		return nil, refuseNotStarted()
	}
	switch l.Action {
	case logline.ActionLandRequested:
		return func() {
			kept := ls.kept(l.Session)
			kept.Land.Requested, kept.FirstAsk = l.Seq, ""
		}, nil
	case logline.ActionLandTyped:
		return func() {
			kept := ls.kept(l.Session)
			// A stop since the request came while the land was still being typed.
			if kept.LastStopped > kept.Land.Requested {
				return
			}
			kept.Land = land{Requested: kept.Land.Requested, Typed: l.Seq, TypedAt: l.At}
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
func planAfterLand(l log.Line, kept *landing) (func(), error) {
	switch l.Action {
	case logline.ActionLandCalledOff:
		var d logline.CalledOff
		if err := logline.Read(l, &d); err != nil {
			return nil, err
		}
		return func() {
			kept.Land.Typed = 0
			kept.label(l.Seq, "landing called off: new thread "+d.Card)
		}, nil
	case logline.ActionHandOffComplete:
		var d logline.HandOffComplete
		if err := logline.Read(l, &d); err != nil {
			return nil, err
		}
		if card := kept.FirstAsk; card != "" {
			return nil, log.Refuse(log.Conflict, "session %s posted thread %s since its land", l.Session, card)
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
		return func() { kept.Land.Opening = d.Tab }, nil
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
func (ls *landings) planStarted(l log.Line) (func(), error) {
	var d logline.Started
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	if ls.landingOf(l.Session).Land.HandOff == "" {
		return nil, nil
	}
	return func() { ls.kept(l.Session).Land.Next = d.Token }, nil
}

// planEnded takes a session.ended line.
func (ls *landings) planEnded(l log.Line) (func(), error) {
	if !ls.onBoard(l.Session) {
		return nil, nil
	}
	return func() { ls.kept(l.Session).end(l.Seq) }, nil
}

// planClosed takes a session.closed line, also for a session that is not landing.
func (ls *landings) planClosed(l log.Line) (func(), error) {
	var d logline.Closed
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	id := cmp.Or(d.Session, l.Session)
	if !ls.onBoard(id) {
		return nil, nil
	}
	return func() {
		kept := ls.kept(id)
		kept.Land.Closed, kept.Changed = true, l.Seq
	}, nil
}

// planRemoved takes a session.removed line, which stops the landing even when it
// leaves the session on the board.
func (ls *landings) planRemoved(l log.Line) (func(), error) {
	var d logline.Removed
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	if !ls.onBoard(d.Session) {
		return nil, nil
	}
	return func() { ls.kept(d.Session).stop(l.Seq, "") }, nil
}

// planLeft takes a session.left line.
func (ls *landings) planLeft(l log.Line) (func(), error) {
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
func (ls *landings) CheckClosing(id string) error {
	if !ls.started(id) {
		return refuseNotStarted()
	}
	return ls.checkTyped(id)
}

// checkTyped returns a Conflict Refusal unless the session is landing or has
// landed.
func (ls *landings) checkTyped(id string) error {
	if ls.landingOf(id).Land.Typed == 0 {
		return log.Refuse(log.Conflict, "session %s is not landing", id)
	}
	return nil
}
