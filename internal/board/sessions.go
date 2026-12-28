package board

import (
	"cmp"
	"fmt"
	"maps"
	"slices"

	"docket/internal/log"
	"docket/internal/logline"
)

func newSessions() sessions {
	return sessions{States: map[string]*heldState{}, Names: map[string]sessionName{}, Off: map[string]bool{},
		EndedAt: map[string]int{}, Tabs: map[string]tab{}, LeftRemoved: map[string]bool{}}
}

// StartedTab returns the data of the session.started line of the tab, and
// whether the state holds it.
func (s *sessions) StartedTab(token string) (logline.Started, bool) {
	t, ok := s.Tabs[token]
	return t.Started, ok
}

// newSession returns a session that has asked nothing.
func newSession(id, project string) *session {
	return &session{ID: id, Project: project, Open: map[string]bool{}}
}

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
func (s *sessions) planOpened(log.Line) (func(), error) {
	named := s.landingTabs()
	return func() { s.dropUnusedTabs(named) }, nil
}

// dropUnusedTabs forgets each tab that no session used when the log file before
// started either, one a landing names aside. One opened since may still be
// starting.
func (s *sessions) dropUnusedTabs(named []string) {
	for token, t := range s.Tabs {
		used := slices.Contains(named, token) || slices.ContainsFunc(s.Board, func(sess *session) bool {
			return slices.Contains([]string{sess.Tab, sess.ReplacedTab}, token)
		})
		if !used && t.Unused {
			delete(s.Tabs, token)
			continue
		}
		t.Unused = !used
		s.Tabs[token] = t
	}
}

// planPosted takes an asks.posted line, which puts its session on the board.
func (s *sessions) planPosted(l log.Line) (func(), error) {
	d, err := logline.ReadPosted(l)
	if err != nil {
		return nil, err
	}
	return func() {
		delete(s.LeftRemoved, l.Session)
		sess := s.session(l.Session)
		if sess == nil {
			sess = newSession(l.Session, d.Project)
			s.Board = append(s.Board, sess)
			s.addFolder(d.Project)
		}
		sess.Removed = 0
		sess.Ended = false
		sess.Asked = true
		for _, a := range d.Asks {
			sess.Open[a.ID] = true
		}
	}, nil
}

// planSent takes a session.sent line, after which the threads answered in it are
// open no more.
func (s *sessions) planSent(l log.Line) (func(), error) {
	d, err := logline.ReadSent(l)
	if err != nil {
		return nil, err
	}
	return func() {
		for _, a := range d.Answers {
			s.settle(d.Session, a.Card)
		}
	}, nil
}

// planWithdrawn takes a cards.withdrawn line, after which the threads it names are
// open no more.
func (s *sessions) planWithdrawn(l log.Line) (func(), error) {
	var d logline.Withdrawn
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	return func() {
		for _, id := range d.Cards {
			s.settle(l.Session, id)
		}
	}, nil
}

// settle notes that the thread of the session is open no more. The board may hold
// no such session.
func (s *sessions) settle(id, thread string) {
	if sess := s.session(id); sess != nil {
		delete(sess.Open, thread)
	}
}

// planFeedPosted takes a feed.posted line for the project's folder.
func (s *sessions) planFeedPosted(l log.Line) (func(), error) {
	var d logline.FeedPosted
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	return func() { s.addFolder(d.Project) }, nil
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
	var d logline.Started
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	if d.Token == "" || d.Dir == "" {
		return nil, log.Refuse(log.Invalid, "data of %s needs a token and a dir", l.Action)
	}
	return func() {
		s.Tabs[d.Token] = tab{Started: d}
	}, nil
}

// planLinked takes a session.linked line.
func (s *sessions) planLinked(l log.Line) (func(), error) {
	var d logline.Linked
	if err := logline.Read(l, &d); err != nil {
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
func (s *sessions) link(sessionID string, start logline.Started, seq int) {
	sess := s.session(sessionID)
	if sess == nil {
		sess = newSession(sessionID, start.Dir)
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

// planEnded takes a session.ended line. It forgets what the session last said it is
// doing. A session not on the board stays off it, but its end is kept for
// EndedSince.
func (s *sessions) planEnded(l log.Line) (func(), error) {
	var d map[string]any
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	return func() {
		s.changeState(l.Session, l.Seq, func() { delete(s.States, l.Session) })
		s.EndedAt[l.Session] = l.Seq
		if sess := s.session(l.Session); sess != nil {
			sess.end(l.Seq)
		}
	}, nil
}

// end marks the session ended, as of the line at seq.
func (s *session) end(seq int) {
	s.Ended, s.Changed = true, seq
}

// onBoard reports whether the board holds the session.
func (s *sessions) onBoard(id string) bool { return s.session(id) != nil }

// started reports whether docket started the session: it has reported in from a tab
// docket opened.
func (s *sessions) started(id string) bool {
	sess := s.session(id)
	return sess != nil && sess.Tab != ""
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

// planLandRequested takes a land.requested line, with which docket is on in the
// session again.
func (s *sessions) planLandRequested(l log.Line) (func(), error) {
	return func() { delete(s.Off, l.Session) }, nil
}

// planReplaced takes a session.replaced line. It refuses none, not even one it
// cannot read: that is left to the landing, which first refuses a session that is
// not landing.
func (s *sessions) planReplaced(l log.Line) (func(), error) {
	var d logline.Replaced
	readable := logline.Read(l, &d) == nil
	sess := s.session(l.Session)
	if !readable || sess == nil {
		return nil, nil
	}
	return func() { sess.ReplacedTab, sess.Changed = d.Tab, l.Seq }, nil
}

// planClosed takes a session.closed line. It asks for no tab and no typed
// land, as a log.started file may not name their lines. Of a session not on the
// board it forgets what the session last said and keeps that it was closed.
func (s *sessions) planClosed(l log.Line) (func(), error) {
	var d logline.Closed
	if err := logline.Read(l, &d); err != nil {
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
		sess.end(l.Seq)
	}, nil
}

// sessionsLeaving returns the line of each session that is gone with nothing
// open. No func may be nil. runs reports whether a running process holds the
// session, and told is false when the session files cannot tell. landing reports
// whether docket is running a land of the session now, underWay whether a run of
// it is under way, waits whether an answer or a message waits for it, and toClose
// whether docket is still to close its tab.
func (s *State) sessionsLeaving(
	runs func(session string) (runs, told bool),
	landing, underWay, waits, toClose func(session string) bool,
) []log.Entry {
	var lines []log.Entry
	for _, id := range s.everySession() {
		if s.isGone(id, runs) && !s.hasOpen(id, landing, underWay, waits, toClose) {
			lines = append(lines, log.Entry{Session: id, Action: logline.ActionSessionLeft, Data: s.leftData(id)})
		}
	}
	return lines
}

// everySession returns each session the state files name, each once, except one that
// has left already and is only in LeftRemoved.
func (s *sessions) everySession() []string {
	ids := s.KnownSessions()
	add := func(id string) {
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(s.Names)) {
		add(id)
	}
	for _, id := range slices.Sorted(maps.Keys(s.EndedAt)) {
		add(id)
	}
	for _, id := range slices.Sorted(maps.Keys(s.Off)) {
		add(id)
	}
	return ids
}

// isGone reports whether no running process holds the session or, when the
// session files cannot tell, whether it is shown ended.
func (s *sessions) isGone(id string, runs func(session string) (runs, told bool)) bool {
	running, told := runs(id)
	if running {
		return false
	}
	return told || s.showsEnded(id)
}

// hasOpen reports whether an answer or a message waits for the session, its run is
// under way, docket is landing or restarting it, its restart failed and the owner
// has not removed it, or docket is still to close its tab.
func (s *State) hasOpen(id string, landing, underWay, waits, toClose func(session string) bool) bool {
	if waits(id) || underWay(id) {
		return true
	}
	sess := s.session(id)
	if sess == nil {
		return false
	}
	land := s.landingOf(id)
	return land.goesOn(landing(id)) || toClose(id) || land.restartFailed() && sess.Removed == 0
}

// leftData is the data of the session.left line of the session.
func (s *sessions) leftData(id string) logline.SessionLeft {
	if _, removed := s.RemovedAt(id); removed {
		return logline.SessionLeft{Format: logline.FormatRemoved, Removed: true}
	}
	return logline.SessionLeft{}
}

// planSessionLeft takes a session.left line. Whether the session left removed is
// read from the line alone, so that a replay marks what the writer marked.
func (s *sessions) planSessionLeft(l log.Line) (func(), error) {
	var d logline.SessionLeft
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	id := l.Session
	return func() {
		if d.Removed {
			s.LeftRemoved[id] = true
		}
		s.Board = slices.DeleteFunc(s.Board, func(sess *session) bool { return sess.ID == id })
		s.Stated = slices.DeleteFunc(s.Stated, func(st *statedSession) bool { return st.ID == id })
		delete(s.States, id)
		delete(s.Names, id)
		delete(s.Off, id)
		delete(s.EndedAt, id)
	}, nil
}

// newFolders returns the line that keeps each folder of found that the sessions do
// not hold yet.
func (s *sessions) newFolders(found []string) []log.Entry {
	var lines []log.Entry
	known := slices.Clone(s.Folders)
	for _, dir := range found {
		if !slices.Contains(known, dir) {
			known = append(known, dir)
			lines = append(lines, log.Entry{Action: logline.ActionProjectKnown, Data: logline.ProjectKnown{Dir: dir}})
		}
	}
	return lines
}

// planProjectKnown takes a project.known line.
func (s *sessions) planProjectKnown(l log.Line) (func(), error) {
	var d logline.ProjectKnown
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	return func() { s.addFolder(d.Dir) }, nil
}
