package board

import "docket/internal/log"

// The actions of the sessions docket starts.
const (
	// ActionStarted is a tab docket opened for a new session.
	ActionStarted = "session.started"
	// ActionLinked is the Claude session in such a tab reporting in.
	ActionLinked = "session.linked"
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
