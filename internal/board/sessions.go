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
	// one on its own, or of a landed one when the owner asks.
	ActionClosed = "session.closed"
	// ActionReplaced is the successor's tab having taken over from the session.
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
// why the old tab is still open, if it is.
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
}

// land is how far the last land of a session has come.
type land struct {
	// requested and typed are the seqs of the land.requested and land.typed
	// lines; typed is 0 unless the session is landing or has landed.
	requested, typed int
	typedAt          time.Time
	// note is what the board shows in place of "landing".
	note    string
	asked   bool
	pasted  string
	handOff string
	opening string
	next    string
	closed  bool
	// over says that docket has nothing more to do, and failed that this is
	// because the restart failed.
	over, failed bool
}

// label sets the note the board shows of the land, as of the line at seq.
func (s *session) label(seq int, note string) {
	s.changed, s.land.note = seq, note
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

// Linked is the data of a session.linked line, logged under the Claude session
// id: the token of the tab the session runs in.
type Linked struct {
	Tab string `json:"tab"`
}

// IsLinked reports whether the session has reported in from the tab and has not
// ended since. No session has reported in from the empty tab.
func (s *State) IsLinked(id, tab string) bool {
	sess := s.session(id)
	return sess != nil && tab != "" && sess.tab == tab && !s.EndedSince(id, sess.linked)
}

// EndedSince reports whether a session.ended line of the session was applied
// after the line at seq, also for a session not on the board.
func (s *State) EndedSince(id string, seq int) bool {
	return s.endedAt[id] > seq
}

// planStarted is plan for a session.started line.
func (s *State) planStarted(l log.Line) (func(), error) {
	var d Started
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	if d.Token == "" || d.Dir == "" {
		return nil, refuse(Invalid, "data of %s needs a token and a dir", l.Action)
	}
	return func() {
		s.starts[d.Token] = d
		// A start logged under a session with a hand-off is its successor's.
		if sess := s.session(l.Session); sess != nil && sess.land.handOff != "" {
			sess.land.next = d.Token
		}
	}, nil
}

// planLinked is plan for a session.linked line.
func (s *State) planLinked(l log.Line) (func(), error) {
	var d Linked
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	start, ok := s.starts[d.Tab]
	if !ok {
		return nil, refuse(NotFound, "no session was started as tab %s", d.Tab)
	}
	return func() { s.link(l.Session, start) }, nil
}

// link puts the session of the started tab on the board. A session already
// there keeps its project.
func (s *State) link(sessionID string, start Started) {
	sess := s.session(sessionID)
	if sess == nil {
		sess = &session{id: sessionID, project: start.Dir}
		// One removed before the board held it stays removed until it asks.
		if st := s.statedSession(sessionID); st != nil {
			sess.removed = st.removed
		}
		s.sessions = append(s.sessions, sess)
	}
	sess.tab, sess.firstPrompt = start.Token, start.Prompt
	sess.linked, sess.changed = s.seq, s.seq
	for _, old := range s.sessions {
		if old.replacedTab == start.Token {
			old.changed = s.seq
		}
	}
}

// replacedBy returns the session that last reported in from the tab of the
// successor of sess, else that tab's token; "" for a session not replaced.
func (s *State) replacedBy(sess *session) string {
	if sess.replacedTab == "" {
		return ""
	}
	id, linked := sess.replacedTab, 0
	for _, next := range s.sessions {
		if next.tab == sess.replacedTab && next.linked > linked {
			id, linked = next.id, next.linked
		}
	}
	return id
}

// planEnded is plan for a session.ended line. It stops a land not yet logged as
// typed and a landing with no finished hand-off, and forgets what the session
// last said it is doing. A session not on the board stays off it, but its end
// is kept for EndedSince.
func (s *State) planEnded(l log.Line) (func(), error) {
	var d map[string]any
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	return func() {
		s.changeState(l.Session, func() { delete(s.states, l.Session) })
		s.endedAt[l.Session] = s.seq
		sess := s.session(l.Session)
		if sess == nil {
			return
		}
		sess.end(s.seq)
		if sess.land.typed == 0 || sess.land.handOff == "" && !sess.land.over {
			note := sess.land.note
			if note == waitingNote {
				note = ""
			}
			sess.stopLand(s.seq, note)
		}
	}, nil
}

// end marks the session ended, as of the line at seq.
func (s *session) end(seq int) {
	s.ended, s.changed = true, seq
}

// stopLand ends a land still in progress, as of the line at seq, after which the
// board shows note of it. A land not yet logged as typed never starts.
func (s *session) stopLand(seq int, note string) {
	if s.land.typed > 0 && !s.land.over {
		s.land.typed = 0
		s.label(seq, note)
	}
	s.lastStopped = seq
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
	if s.EndedSince(id, sess.linked) {
		return "", refuseNotStarted()
	}
	if underWay || sess.land.typed > 0 {
		return "", refuse(Conflict, "Already landing.")
	}
	if cards := sess.outstanding(); len(cards) > 0 {
		return "", refuse(Conflict, "Not landing: threads %s are still outstanding on the docket.", strings.Join(cards, ", "))
	}
	return s.starts[sess.tab].Window, nil
}

// CloseWindow returns the window docket opened for the session, to close it. It
// returns a Conflict Refusal, the first that applies, for a session docket did
// not open, one whose tab is already closed, one that has not landed and one
// with cards neither sent nor withdrawn.
func (s *State) CloseWindow(id string) (string, error) {
	sess := s.session(id)
	switch {
	case sess == nil || sess.tab == "":
		return "", refuse(Conflict, "%s was not opened by docket", id)
	case sess.land.closed:
		return "", refuse(Conflict, "%s is already closed", id)
	case !sess.land.landed():
		return "", refuse(Conflict, "%s has not landed", id)
	}
	if cards := sess.outstanding(); len(cards) > 0 {
		return "", refuse(Conflict, "%s has outstanding threads: %s", id, strings.Join(cards, ", "))
	}
	return s.starts[sess.tab].Window, nil
}

// landed reports whether the land is over with nothing to hand over. A failed
// restart has not landed, with a hand-off or without one.
func (l land) landed() bool {
	return l.over && !l.failed && l.handOff == ""
}

// startedSession returns the session, or a Conflict Refusal when docket did not
// start it.
func (s *State) startedSession(id string) (*session, error) {
	sess := s.session(id)
	if sess == nil || sess.tab == "" {
		return nil, refuseNotStarted()
	}
	return sess, nil
}

// refuseNotStarted is the Conflict Refusal of a session docket has no tab of.
func refuseNotStarted() error {
	return refuse(Conflict, "Docket did not start this session, so it cannot land it.")
}

// outstanding reports whether the card is neither sent nor withdrawn.
func (e *entry) outstanding() bool {
	return e.card.Status != "sent" && e.card.Status != "withdrawn"
}

// outstandingCards returns, in posting order, the outstanding cards of the
// session.
func (s *session) outstandingCards() []*entry {
	var cards []*entry
	for _, e := range s.cards {
		if e.outstanding() {
			cards = append(cards, e)
		}
	}
	return cards
}

// outstanding names, as "<id> (<status>)", each card of outstandingCards.
func (s *session) outstanding() []string {
	var cards []string
	for _, e := range s.outstandingCards() {
		cards = append(cards, fmt.Sprintf("%s (%s)", e.card.ID, e.card.Status))
	}
	return cards
}

// planLand is plan for a line of a land or of what follows it.
func (s *State) planLand(l log.Line) (func(), error) {
	sess, err := s.startedSession(l.Session)
	if err != nil {
		return nil, err
	}
	switch l.Action {
	case ActionLandRequested:
		return func() {
			sess.land.requested = s.seq
			delete(s.offSinceLand, l.Session)
		}, nil
	case ActionLandTyped:
		return func() {
			// A stop since the request came while the land was still being typed.
			if sess.lastStopped > sess.land.requested {
				return
			}
			sess.land = land{requested: sess.land.requested, typed: s.seq, typedAt: l.At}
			sess.changed = s.seq
		}, nil
	case ActionLandFailed:
		return func() {}, nil
	}
	if sess.land.typed == 0 {
		return nil, refuse(Conflict, "session %s is not landing", l.Session)
	}
	return s.planAfterLand(l, sess)
}

// planAfterLand is planLand for a line that follows a typed land.
func (s *State) planAfterLand(l log.Line, sess *session) (func(), error) {
	switch l.Action {
	case ActionLandCalledOff:
		var d CalledOff
		if err := decode(l, &d); err != nil {
			return nil, err
		}
		return func() {
			sess.land.typed = 0
			sess.label(s.seq, "landing called off: new thread "+d.Card)
		}, nil
	case ActionHandOffComplete:
		var d HandOffComplete
		if err := decode(l, &d); err != nil {
			return nil, err
		}
		if card := sess.newAsk(); card != "" {
			return nil, refuse(Conflict, "session %s posted thread %s since its land", l.Session, card)
		}
		return func() {
			sess.land.handOff = d.HandOff
			note := ""
			if d.HandOff == "" {
				sess.land.over, note = true, landedNote
			}
			sess.label(s.seq, note)
		}, nil
	case ActionHandOffPasted:
		var d HandOffPasted
		if err := decode(l, &d); err != nil {
			return nil, err
		}
		return func() { sess.land.pasted = d.Block }, nil
	case ActionHandOffAskedAgain:
		return func() {
			sess.land.asked = true
			sess.label(s.seq, waitingNote)
		}, nil
	case ActionHandOffAskFailed:
		var d AskFailed
		if err := decode(l, &d); err != nil {
			return nil, err
		}
		return func() {
			sess.land.asked = true
			sess.label(s.seq, d.Error)
		}, nil
	case ActionRestartOpening:
		var d RestartOpening
		if err := decode(l, &d); err != nil {
			return nil, err
		}
		return func() { sess.land.opening = d.Tab }, nil
	case ActionRestartFailed:
		var d RestartFailed
		if err := decode(l, &d); err != nil {
			return nil, err
		}
		return func() {
			sess.land.over, sess.land.failed = true, true
			sess.label(s.seq, "restart failed: "+d.Error)
		}, nil
	}
	var d Replaced
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	return func() {
		sess.land.over = true
		sess.label(s.seq, d.CloseError)
		sess.replacedTab = d.Tab
	}, nil
}

// CheckClosing returns a Conflict Refusal unless a session.closed line of the
// session would close it: for one docket did not start, and for one that is not
// landing. Replay takes such a line all the same, so it is to be asked before
// one is logged.
func (s *State) CheckClosing(id string) error {
	sess, err := s.startedSession(id)
	if err != nil {
		return err
	}
	if sess.land.typed == 0 {
		return refuse(Conflict, "session %s is not landing", id)
	}
	return nil
}

// planClosed is plan for a session.closed line. It asks for no tab and no typed
// land, and of a session not on the board it forgets what the session last said
// and keeps that it was closed, as a new file may not hold what it closes.
func (s *State) planClosed(l log.Line) (func(), error) {
	var d Closed
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	id := cmp.Or(d.Session, l.Session)
	return func() {
		s.changeState(id, func() { delete(s.states, id) })
		sess := s.session(id)
		if sess == nil {
			s.keptStated(id).closed = true
			return
		}
		sess.land.closed = true
		sess.end(s.seq)
	}, nil
}

// RestartPending reports whether a restart has logged the token for its
// successor's tab, has not logged that tab, and has neither failed nor been
// called off. It is never true for "".
func (s *State) RestartPending(token string) bool {
	return token != "" && slices.ContainsFunc(s.sessions, func(sess *session) bool {
		d := sess.land
		return d.opening == token && d.next == "" && d.typed > 0 && !d.over
	})
}

// NewAsk returns the first card the session posted since it asked to land, or
// "", also for a session not on the board.
func (s *State) NewAsk(id string) string {
	if sess := s.session(id); sess != nil {
		return sess.newAsk()
	}
	return ""
}

// newAsk returns the first card posted since the session asked to land, or "".
func (s *session) newAsk() string {
	for _, e := range s.cards {
		if e.posted > s.land.requested {
			return e.card.ID
		}
	}
	return ""
}

// Landings returns, in board order, each land docket typed and still has
// something to do about.
func (s *State) Landings() []Landing {
	var landings []Landing
	for _, sess := range s.sessions {
		d := sess.land
		if d.typed == 0 || d.over {
			continue
		}
		landings = append(landings, Landing{Session: sess.id, Seq: d.typed, TypedAt: d.typedAt, Started: s.starts[sess.tab],
			Asked: d.asked, Pasted: d.pasted, HandOff: d.handOff, Opening: d.opening, Next: d.next, Closed: d.closed})
	}
	return landings
}
