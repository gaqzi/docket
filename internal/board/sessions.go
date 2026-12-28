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
	return sessions{landings: newLandings(), States: map[string]*heldState{}, Names: map[string]sessionName{}, Off: map[string]bool{},
		EndedAt: map[string]int{}, Tabs: map[string]tab{}, LeftRemoved: map[string]bool{}}
}

// StartedTab returns the data of the session.started line of the tab, and
// whether the state holds it.
func (s *sessions) StartedTab(token string) (logline.Started, bool) {
	t, ok := s.Tabs[token]
	return t.Started, ok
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
func (s *sessions) planOpened(log.Line) (func(), error) { return s.dropUnusedTabs, nil }

// dropUnusedTabs forgets each tab that no session used when the log file before
// started either. One opened since may still be starting.
func (s *sessions) dropUnusedTabs() {
	for token, t := range s.Tabs {
		used := slices.ContainsFunc(s.Board, func(sess *session) bool {
			return slices.Contains([]string{sess.Tab, sess.ReplacedTab}, token)
		}) || s.namesTab(token)
		if !used && t.Unused {
			delete(s.Tabs, token)
			continue
		}
		t.Unused = !used
		s.Tabs[token] = t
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
		// A start logged under a session with a hand-off is its successor's.
		if s.landingOf(l.Session).Land.HandOff != "" {
			s.kept(l.Session).Land.Next = d.Token
		}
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
	if err := logline.Read(l, &d); err != nil {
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
		s.kept(l.Session).end(l.Seq)
	}, nil
}

// end marks the session ended, as of the line at seq.
func (s *session) end(seq int) {
	s.Ended, s.Changed = true, seq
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
	case logline.ActionLandRequested:
		return func() {
			kept := s.kept(l.Session)
			kept.Land.Requested, kept.FirstAsk = l.Seq, ""
			delete(s.Off, l.Session)
		}, nil
	case logline.ActionLandTyped:
		return func() {
			kept := s.kept(l.Session)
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
	if s.landingOf(l.Session).Land.Typed == 0 {
		return nil, log.Refuse(log.Conflict, "session %s is not landing", l.Session)
	}
	return s.planAfterLand(l, sess, s.kept(l.Session))
}

// planAfterLand takes a line that follows a typed land.
func (s *sessions) planAfterLand(l log.Line, sess *session, kept *landing) (func(), error) {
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
	if s.landingOf(sess.ID).Land.Typed == 0 {
		return log.Refuse(log.Conflict, "session %s is not landing", id)
	}
	return nil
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
		s.kept(id).Land.Closed = true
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
		delete(s.bySession, id)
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
