package board

import (
	"fmt"
	"strings"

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
)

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

// IsLinked reports whether the session has already reported in from the tab. No
// session has reported in from the empty tab.
func (s *State) IsLinked(id, tab string) bool {
	sess := s.session(id)
	return sess != nil && tab != "" && sess.tab == tab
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
	return func() { s.starts[d.Token] = d }, nil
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
		s.sessions = append(s.sessions, sess)
	}
	sess.tab, sess.firstPrompt, sess.linked = start.Token, start.Prompt, s.seq
}

// LandWindow returns the window docket opened for the session, to type "land
// the plane" into; underWay says that a land of the session is running. It
// returns a Conflict Refusal, the first that applies, for a session docket did
// not start, one already landing or under way, and one with cards neither sent
// nor withdrawn.
func (s *State) LandWindow(id string, underWay bool) (string, error) {
	sess, err := s.startedSession(id)
	if err != nil {
		return "", err
	}
	if underWay || sess.landing > 0 {
		return "", refuse(Conflict, "Already landing.")
	}
	if cards := sess.outstanding(); len(cards) > 0 {
		return "", refuse(Conflict, "Not landing: threads %s are still outstanding on the docket.", strings.Join(cards, ", "))
	}
	return s.starts[sess.tab].Window, nil
}

// startedSession returns the session, or a Conflict Refusal when docket did not
// start it.
func (s *State) startedSession(id string) (*session, error) {
	sess := s.session(id)
	if sess == nil || sess.tab == "" {
		return nil, refuse(Conflict, "Docket did not start this session, so it cannot land it.")
	}
	return sess, nil
}

// outstanding names, as "<id> (<status>)" in posting order, each card of the
// session that is neither sent nor withdrawn.
func (s *session) outstanding() []string {
	var cards []string
	for _, e := range s.cards {
		if e.card.Status != "sent" && e.card.Status != "withdrawn" {
			cards = append(cards, fmt.Sprintf("%s (%s)", e.card.ID, e.card.Status))
		}
	}
	return cards
}

// planLand is plan for a land line. Only land.typed changes the session.
func (s *State) planLand(l log.Line) (func(), error) {
	sess, err := s.startedSession(l.Session)
	if err != nil {
		return nil, err
	}
	if l.Action != ActionLandTyped {
		return func() {}, nil
	}
	return func() { sess.landing = s.seq }, nil
}
