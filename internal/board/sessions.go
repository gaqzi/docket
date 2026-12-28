package board

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"docket/internal/log"
)

// The actions of the sessions docket starts.
const (
	// ActionStarted is a tab docket opened for a new session.
	ActionStarted = "session.started"
	// ActionLinked is the Claude session in such a tab reporting in.
	ActionLinked = "session.linked"
	// ActionLandRequested is such a session asking to land the plane.
	ActionLandRequested = "land.requested"
	// ActionLandTyped is docket having typed "land the plane" into its tab, from
	// which on the session is landing.
	ActionLandTyped = "land.typed"
	// ActionLandFailed is docket having failed to type it.
	ActionLandFailed = "land.failed"
	// ActionLandCalledOff is a card posted by a landing session, which ends the
	// landing.
	ActionLandCalledOff = "land.called-off"
	// ActionHandOffComplete is the session having written its whole hand-off.
	ActionHandOffComplete = "handoff.complete"
	// ActionHandOffPasted is docket having pasted the request for the hand-off
	// and held its Enter back.
	ActionHandOffPasted = "handoff.pasted"
	// ActionHandOffAskedAgain is docket having typed the request for the
	// hand-off, and ActionHandOffAskFailed its having failed to.
	ActionHandOffAskedAgain = "handoff.asked-again"
	ActionHandOffAskFailed  = "handoff.ask-failed"
	// ActionRestartOpening is docket about to ask rex for the successor's tab.
	ActionRestartOpening = "restart.opening"
	// ActionRestartFailed is docket having failed to restart the session: its
	// hand-off cannot be taken, or the successor's tab did not open.
	ActionRestartFailed = "restart.failed"
	// ActionClosed is docket having closed the tab of a session: of a replaced
	// or a landed one, on its own or when the owner asks.
	ActionClosed = "session.closed"
	// ActionReplaced is the successor's tab having taken over from the session.
	// The session's own tab may still be open: left to the owner, or one rex could
	// not list or close.
	ActionReplaced = "session.replaced"
	// ActionEnded is the Claude session having ended.
	ActionEnded = "session.ended"
)

// The notes of a land that had nothing to hand over and of one docket has asked
// for its hand-off.
const (
	landedNote  = "landed"
	waitingNote = "waiting for hand-off"
)

// CalledOff is the data of a land.called-off line: the first card posted since
// the land.
type CalledOff struct {
	Card string `json:"card"`
}

// HandOffComplete is the data of a handoff.complete line: the hand-off, "" when
// there is nothing to hand over.
type HandOffComplete struct {
	HandOff string `json:"handoff"`
}

// HandOffPasted is the data of a handoff.pasted line: the block the request was
// pasted into.
type HandOffPasted struct {
	Block string `json:"block"`
}

// RestartOpening is the data of a restart.opening line: the successor's token.
type RestartOpening struct {
	Tab string `json:"tab"`
}

// AskFailed is the data of a handoff.ask-failed line.
type AskFailed struct {
	Error string `json:"error"`
}

// RestartFailed is the data of a restart.failed line.
type RestartFailed struct {
	Error string `json:"error"`
}

// Closed is the data of a session.closed line: the window closed. A close the
// owner asked for is logged under the page's id and names the Session; one
// docket made on its own is logged under the session and leaves Session empty.
type Closed struct {
	Mark

	Session string `json:"session,omitempty"`
	Window  string `json:"window"`
}

// Replaced is the data of a session.replaced line: the successor's token, and
// why the old tab is still open, when rex could not list its blocks or close it.
// A tab left to the owner has a session.close-left line before this one, and no
// CloseError.
type Replaced struct {
	Tab        string `json:"tab"`
	CloseError string `json:"closeError,omitempty"`
}

// Landing is a land docket typed and still has something to do about.
type Landing struct {
	Session string
	// Seq is that of the land.typed line, which tells one land from another.
	Seq     int
	TypedAt time.Time
	// Started is the start of the session's tab.
	Started Started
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
func (s *session) label(seq int, note string) {
	s.Changed, s.Land.Note = seq, note
}

// Started is the data of a session.started line: the token and window of the
// tab, the project by name and directory, and how claude was run in it.
type Started struct {
	Mark

	Token   string `json:"token"`
	Window  string `json:"window"`
	Project string `json:"project"`
	Dir     string `json:"dir"`
	Mode    string `json:"mode"`
	Prompt  string `json:"prompt"`
}

// StartedTab returns the data of the session.started line of the tab, and
// whether the state holds it.
func (s *sessions) StartedTab(token string) (Started, bool) {
	t, ok := s.Tabs[token]
	return t.Started, ok
}

// Linked is the data of a session.linked line, logged under the Claude session
// id: the token of the tab the session runs in.
type Linked struct {
	Tab string `json:"tab"`
}

// ClaimedMessageSinceLand reports whether the session, if the board holds it,
// has picked up a message since it last asked to land.
func (s *sessions) ClaimedMessageSinceLand(id string) bool {
	sess := s.session(id)
	return sess != nil && sess.claimedMessageSinceLand()
}

// claimedMessageSinceLand reports whether the session has picked up a message
// since it last asked to land, also one picked up while the land was typed.
func (s *session) claimedMessageSinceLand() bool { return s.MessageClaimed > s.Land.Requested }

func (s *sessions) session(id string) *session {
	for _, sess := range s.Board {
		if sess.ID == id {
			return sess
		}
	}
	return nil
}

// planOpened takes a log.opened line, with which a tab no session used is
// forgotten in time.
func (s *sessions) planOpened(log.Line) (func(), error) { return s.dropUnusedTabs, nil }

// dropUnusedTabs forgets each tab that no session used when the log file before
// started either. One opened since may still be starting.
func (s *sessions) dropUnusedTabs() {
	for token, t := range s.Tabs {
		used := slices.ContainsFunc(s.Board, func(sess *session) bool {
			return slices.Contains([]string{sess.Tab, sess.ReplacedTab, sess.Land.Opening, sess.Land.Next}, token)
		})
		if !used && t.Unused {
			delete(s.Tabs, token)
			continue
		}
		t.Unused = !used
		s.Tabs[token] = t
	}
}

// addFolder keeps a project folder.
func (s *sessions) addFolder(dir string) {
	if dir != "" && !slices.Contains(s.Folders, dir) {
		s.Folders = append(s.Folders, dir)
	}
}

// IsLinked reports whether the session has reported in from the tab and has not
// ended since. No session has reported in from the empty tab.
func (s *sessions) IsLinked(id, tab string) bool {
	sess := s.session(id)
	return sess != nil && tab != "" && sess.Tab == tab && !s.EndedSince(id, sess.Linked)
}

// EndedSince reports whether a session.ended line of the session was applied
// after the line at seq, also for a session not on the board.
func (s *sessions) EndedSince(id string, seq int) bool {
	return s.EndedAt[id] > seq
}

// planStarted takes a session.started line.
func (s *sessions) planStarted(l log.Line) (func(), error) {
	var d Started
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	if d.Token == "" || d.Dir == "" {
		return nil, log.Refuse(log.Invalid, "data of %s needs a token and a dir", l.Action)
	}
	return func() {
		s.Tabs[d.Token] = tab{Started: d}
		// A start logged under a session with a hand-off is its successor's.
		if sess := s.session(l.Session); sess != nil && sess.Land.HandOff != "" {
			sess.Land.Next = d.Token
		}
	}, nil
}

// planLinked takes a session.linked line.
func (s *sessions) planLinked(l log.Line) (func(), error) {
	var d Linked
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	start, ok := s.Tabs[d.Tab]
	if !ok {
		return nil, log.Refuse(log.NotFound, "no session was started as tab %s", d.Tab)
	}
	return func() { s.link(l.Session, start.Started, l.Seq) }, nil
}

// link puts the session of the started tab on the board. A session already
// there keeps its project. seq is that of the line that links it.
func (s *sessions) link(sessionID string, start Started, seq int) {
	sess := s.session(sessionID)
	if sess == nil {
		sess = &session{ID: sessionID, Project: start.Dir}
		// One removed before the board held it stays removed until it asks.
		if st := s.statedSession(sessionID); st != nil {
			sess.Removed = st.Removed
		}
		s.Board = append(s.Board, sess)
		s.addFolder(start.Dir)
	}
	sess.Tab, sess.FirstPrompt = start.Token, start.Prompt
	sess.Linked, sess.Changed = seq, seq
	for _, old := range s.Board {
		if old.ReplacedTab == start.Token {
			old.Changed = seq
		}
	}
}

// replacedBy returns the session that last reported in from the tab of the
// successor of sess, else that tab's token; "" for a session not replaced.
func (s *sessions) replacedBy(sess *session) string {
	if sess.ReplacedTab == "" {
		return ""
	}
	return cmp.Or(s.LinkedFrom(sess.ReplacedTab), sess.ReplacedTab)
}

// LinkedFrom returns the session that last reported in from the tab, "" when
// none has.
func (s *sessions) LinkedFrom(tab string) string {
	id, linked := "", 0
	for _, sess := range s.Board {
		if sess.Tab == tab && sess.Linked > linked {
			id, linked = sess.ID, sess.Linked
		}
	}
	return id
}

// planEnded takes a session.ended line. It stops a land not yet logged as
// typed and a landing with no finished hand-off, and forgets what the session
// last said it is doing. A session not on the board stays off it, but its end
// is kept for EndedSince.
func (s *sessions) planEnded(l log.Line) (func(), error) {
	var d map[string]any
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	return func() {
		s.changeState(l.Session, l.Seq, func() { delete(s.States, l.Session) })
		s.EndedAt[l.Session] = l.Seq
		sess := s.session(l.Session)
		if sess == nil {
			return
		}
		sess.end(l.Seq)
		if sess.Land.Typed == 0 || sess.Land.HandOff == "" && !sess.Land.Over {
			note := sess.Land.Note
			if note == waitingNote {
				note = ""
			}
			sess.stopLand(l.Seq, note)
		}
	}, nil
}

// end marks the session ended, as of the line at seq.
func (s *session) end(seq int) {
	s.Ended, s.Changed = true, seq
}

// stopLand ends a land still in progress, as of the line at seq, after which the
// board shows note of it. A land not yet logged as typed never starts.
func (s *session) stopLand(seq int, note string) {
	if s.Land.Typed > 0 && !s.Land.Over {
		s.Land.Typed = 0
		s.label(seq, note)
	}
	s.LastStopped = seq
}

// LandWindow returns the window docket opened for the session, to type "land
// the plane" into; underWay says that a land of the session is running. It
// returns a Conflict Refusal, the first that applies, for a session docket did
// not start or that has ended since it last reported in, one already landing or
// under way, and one with cards neither sent nor withdrawn.
func (s *State) LandWindow(id string, underWay bool) (string, error) {
	sess, err := s.startedSession(id)
	if err != nil {
		return "", err
	}
	// Its tab may run another session by now.
	if s.EndedSince(id, sess.Linked) {
		return "", refuseNotStarted()
	}
	if underWay || sess.Land.Typed > 0 {
		return "", log.Refuse(log.Conflict, "Already landing.")
	}
	if cards := s.outstanding(id); len(cards) > 0 {
		return "", log.Refuse(log.Conflict, "Not landing: threads %s are still outstanding on the docket.", strings.Join(cards, ", "))
	}
	return s.Tabs[sess.Tab].Started.Window, nil
}

// CloseWindow returns the window docket opened for the session, to close it. It
// returns a Conflict Refusal, the first that applies, for a session docket did
// not open, one whose tab is already closed, one that has neither landed with
// nothing to hand over nor been replaced, and one with cards neither sent nor
// withdrawn.
func (s *State) CloseWindow(id string) (string, error) {
	sess := s.session(id)
	switch {
	case sess == nil || sess.Tab == "":
		return "", log.Refuse(log.Conflict, "%s was not opened by docket", id)
	case sess.Land.Closed:
		return "", log.Refuse(log.Conflict, "%s is already closed", id)
	case !sess.Land.succeeded():
		return "", log.Refuse(log.Conflict, "%s has not landed", id)
	}
	if cards := s.outstanding(id); len(cards) > 0 {
		return "", log.Refuse(log.Conflict, "%s has outstanding threads: %s", id, strings.Join(cards, ", "))
	}
	return s.Tabs[sess.Tab].Started.Window, nil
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

// startedSession returns the session, or a Conflict Refusal when docket did not
// start it.
func (s *sessions) startedSession(id string) (*session, error) {
	sess := s.session(id)
	if sess == nil || sess.Tab == "" {
		return nil, refuseNotStarted()
	}
	return sess, nil
}

// refuseNotStarted is the Conflict Refusal of a session docket has no tab of.
func refuseNotStarted() error {
	return log.Refuse(log.Conflict, "Docket did not start this session, so it cannot land it.")
}

// outstanding reports whether the card is neither sent nor withdrawn.
func (e *entry) outstanding() bool {
	return e.card.Status != "sent" && e.card.Status != "withdrawn"
}

// outstandingCards returns, in posting order, the outstanding cards of the
// session.
func (s *State) outstandingCards(id string) []*entry {
	var cards []*entry
	for _, e := range s.asked {
		if e.session == id && e.outstanding() {
			cards = append(cards, e)
		}
	}
	return cards
}

// outstanding names, as "<id> (<status>)", each card of outstandingCards.
func (s *State) outstanding(id string) []string {
	var cards []string
	for _, e := range s.outstandingCards(id) {
		cards = append(cards, fmt.Sprintf("%s (%s)", e.card.ID, e.card.Status))
	}
	return cards
}

// planLand takes a line of a land or of what follows it.
func (s *sessions) planLand(l log.Line) (func(), error) {
	sess, err := s.startedSession(l.Session)
	if err != nil {
		return nil, err
	}
	switch l.Action {
	case ActionLandRequested:
		return func() {
			sess.Land.Requested, sess.FirstAsk = l.Seq, ""
			delete(s.Off, l.Session)
		}, nil
	case ActionLandTyped:
		return func() {
			// A stop since the request came while the land was still being typed.
			if sess.LastStopped > sess.Land.Requested {
				return
			}
			sess.Land = land{Requested: sess.Land.Requested, Typed: l.Seq, TypedAt: l.At}
			sess.Changed = l.Seq
		}, nil
	case ActionLandFailed:
		return func() {}, nil
	}
	if sess.Land.Typed == 0 {
		return nil, log.Refuse(log.Conflict, "session %s is not landing", l.Session)
	}
	return s.planAfterLand(l, sess)
}

// planAfterLand takes a line that follows a typed land.
func (s *sessions) planAfterLand(l log.Line, sess *session) (func(), error) {
	switch l.Action {
	case ActionLandCalledOff:
		var d CalledOff
		if err := decode(l, &d); err != nil {
			return nil, err
		}
		return func() {
			sess.Land.Typed = 0
			sess.label(l.Seq, "landing called off: new thread "+d.Card)
		}, nil
	case ActionHandOffComplete:
		var d HandOffComplete
		if err := decode(l, &d); err != nil {
			return nil, err
		}
		if card := sess.FirstAsk; card != "" {
			return nil, log.Refuse(log.Conflict, "session %s posted thread %s since its land", l.Session, card)
		}
		return func() {
			sess.Land.HandOff = d.HandOff
			note := ""
			if d.HandOff == "" {
				sess.Land.Over, note = true, landedNote
			}
			sess.label(l.Seq, note)
		}, nil
	case ActionCloseFailed:
		var d CloseFailed
		if err := decode(l, &d); err != nil {
			return nil, err
		}
		return func() {
			sess.Land.CloseFailed = true
			sess.label(l.Seq, d.Error)
		}, nil
	case ActionCloseLeft:
		return func() { sess.Land.Left = true }, nil
	case ActionHandOffPasted:
		var d HandOffPasted
		if err := decode(l, &d); err != nil {
			return nil, err
		}
		return func() { sess.Land.Pasted = d.Block }, nil
	case ActionHandOffAskedAgain:
		return func() {
			sess.Land.Asked = true
			sess.label(l.Seq, waitingNote)
		}, nil
	case ActionHandOffAskFailed:
		var d AskFailed
		if err := decode(l, &d); err != nil {
			return nil, err
		}
		return func() {
			sess.Land.Asked = true
			sess.label(l.Seq, d.Error)
		}, nil
	case ActionRestartOpening:
		var d RestartOpening
		if err := decode(l, &d); err != nil {
			return nil, err
		}
		return func() { sess.Land.Opening = d.Tab }, nil
	case ActionRestartFailed:
		var d RestartFailed
		if err := decode(l, &d); err != nil {
			return nil, err
		}
		return func() {
			sess.Land.Over, sess.Land.Failed = true, true
			sess.label(l.Seq, "restart failed: "+d.Error)
		}, nil
	}
	var d Replaced
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	return func() {
		sess.Land.Over = true
		sess.label(l.Seq, d.CloseError)
		sess.ReplacedTab = d.Tab
	}, nil
}

// CheckClosing returns a Conflict Refusal unless a session.closed line of the
// session would close it: for one docket did not start, and for one that is not
// landing. Replay takes such a line all the same, so it is to be asked before
// one is logged.
func (s *sessions) CheckClosing(id string) error {
	sess, err := s.startedSession(id)
	if err != nil {
		return err
	}
	if sess.Land.Typed == 0 {
		return log.Refuse(log.Conflict, "session %s is not landing", id)
	}
	return nil
}

// planClosed takes a session.closed line. It asks for no tab and no typed
// land, as a log.started file may not name their lines. Of a session not on the
// board it forgets what the session last said and keeps that it was closed.
func (s *sessions) planClosed(l log.Line) (func(), error) {
	var d Closed
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	id := cmp.Or(d.Session, l.Session)
	return func() {
		s.changeState(id, l.Seq, func() { delete(s.States, id) })
		sess := s.session(id)
		if sess == nil {
			s.keptStated(id).Closed = true
			return
		}
		sess.Land.Closed = true
		sess.end(l.Seq)
	}, nil
}

// RestartPending reports whether a restart has logged the token for its
// successor's tab, has not logged that tab, and has neither failed nor been
// called off. It is never true for "".
func (s *sessions) RestartPending(token string) bool {
	return token != "" && slices.ContainsFunc(s.Board, func(sess *session) bool {
		d := sess.Land
		return d.Opening == token && d.Next == "" && d.Typed > 0 && !d.Over
	})
}

// NewAsk returns the first card the session posted since it asked to land, or
// "", also for a session not on the board.
func (s *sessions) NewAsk(id string) string {
	if sess := s.session(id); sess != nil {
		return sess.FirstAsk
	}
	return ""
}

// Landings returns, in board order, each land docket typed and still has
// something to do about.
func (s *sessions) Landings() []Landing {
	var landings []Landing
	for _, sess := range s.Board {
		d := sess.Land
		if d.Typed == 0 || d.Over {
			continue
		}
		landings = append(landings, Landing{Session: sess.ID, Seq: d.Typed, TypedAt: d.TypedAt, Started: s.Tabs[sess.Tab].Started,
			Asked: d.Asked, Pasted: d.Pasted, HandOff: d.HandOff, Opening: d.Opening, Next: d.Next, Closed: d.Closed, Left: d.Left})
	}
	return landings
}
