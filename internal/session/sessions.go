// Package session is one Claude Code session, from its start until nothing of it
// is left: its name, its tab, the tab label every try of one start gets and
// what it last said, and whether what it says now is news; idle, waiting, ended,
// gone, removed, running; whether a report from its tab still has to link it;
// the prompts waiting for it, and which prompt or rename is next in line;
// whether it takes a message; and whether its tab is off limits to docket. The
// rest of whether docket may type into its tab is of it too for a nudge, which
// is still asked in server; for a landing's text it is in session/landing. The
// text of its start is still in server. Its landing is not of it, nor is what it
// asks the owner.
package session

import (
	"cmp"
	"errors"
	"maps"
	"slices"

	"docket/internal/log"
	"docket/internal/log/projection"
	"docket/internal/logline"
)

// Session is what docket keeps of a session on the board, but for its landing and
// its threads. A field kept over a restart also goes into
// sessions_file.go in things.
type Session struct {
	ID      string
	Project string
	// Asked says that it has posted an ask, and Open holds the id of each thread
	// of it neither sent nor withdrawn. Neither is written: a load takes both from
	// the threads the file holds.
	Asked bool
	Open  map[string]bool
	// TabLabel is that of the tab docket started the session in, Linked the
	// seq of the line that linked them; zero values for any other session.
	TabLabel    string
	FirstPrompt string
	Linked      int
	// Ended says that the session has ended or its tab is closed, until it posts
	// an ask. ReplacedTabLabel is that of the successor's tab, "" for a session
	// not replaced.
	Ended            bool
	ReplacedTabLabel string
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

// Sessions are what docket knows of each session, but for its landing, its
// threads and the prompts that wait for it. They change by a line alone, told to
// their Projection, and are not safe for concurrent use.
type Sessions struct {
	Kept

	// messageDocs holds the last message of each session that was asked for,
	// rendered. It is in no file.
	messageDocs map[string]messageDoc
	// landingTabLabels returns the tab labels of the tabs the landings name. Only
	// a plan asks it.
	landingTabLabels func() []string
	// removeCovers reports whether a remove is of the thread. It reads the line alone.
	removeCovers func(d logline.Removed, thread string) bool
}

// Kept is what the Sessions keep in their part of sessions.json. A field of it
// also goes into sessions_file.go in things.
type Kept struct {
	Board []*Session
	// States is what each session last said it is doing, whether or not it has
	// asked anything.
	States map[string]*HeldState
	Names  map[string]GivenName
	// Stated holds each session that has said what it is doing, in the order of
	// its first state line.
	Stated []*StatedSession
	// Off holds each session docket was turned off in that has not asked to land
	// since.
	Off map[string]bool
	// EndedAt holds the seq of each session's last session.ended line, also for a
	// session not on the board.
	EndedAt map[string]int
	// Tabs holds each tab docket opened, by tab label.
	Tabs map[string]Tab
	// Folders are the project folders docket knows.
	Folders []string
	// LeftRemoved holds each session that left while it was removed, until its
	// next ask.
	LeftRemoved map[string]bool
}

// Tab is a tab docket opened.
type Tab struct {
	Started logline.Started
	// Unused says that no session on the board had used it when the log file
	// started.
	Unused bool
}

// New returns Sessions with none. landingTabLabels returns the tab labels of the
// tabs the landings name, and removeCovers reports whether a remove is of the
// thread.
func New(landingTabLabels func() []string, removeCovers func(d logline.Removed, thread string) bool) *Sessions {
	return &Sessions{States: map[string]*HeldState{}, Names: map[string]GivenName{}, Off: map[string]bool{},
		EndedAt: map[string]int{}, Tabs: map[string]Tab{}, LeftRemoved: map[string]bool{},
		messageDocs: map[string]messageDoc{}, landingTabLabels: landingTabLabels, removeCovers: removeCovers}
}

// Projection returns what the Sessions take of the log, their part of the state
// file in.
func (s *Sessions) Projection(in *projection.File) projection.Projection {
	return projection.Projection{In: in, Takes: map[string]projection.Plan{
		log.ActionOpened: s.planOpened, log.ActionStarted: s.planLogStarted,
		logline.ActionClaimed: s.planClaimed,
		logline.ActionPosted:  s.planPosted, logline.ActionSent: s.planSent, logline.ActionWithdrawn: s.planWithdrawn,
		logline.ActionRemoved: s.planRemoved, logline.ActionSessionLeft: s.planSessionLeft,
		logline.ActionSessionState: s.planSessionState, logline.ActionDocketOff: s.planDocketOff, logline.ActionSessionNamed: s.planNamed,
		logline.ActionRenamed: s.planRenamed, logline.ActionRenameSettled: s.planRenameSettled,
		logline.ActionProjectKnown: s.planProjectKnown, logline.ActionFeedPosted: s.planFeedPosted,
		logline.ActionStarted: s.planStarted, logline.ActionLinked: s.planLinked, logline.ActionClosed: s.planClosed, logline.ActionEnded: s.planEnded,
		logline.ActionLandRequested: s.planLandRequested, logline.ActionReplaced: s.planReplaced,
	}}
}

// StartedTab returns the data of the session.started line of the tab, and
// whether the state holds it.
func (s *Sessions) StartedTab(tabLabel string) (logline.Started, bool) {
	t, ok := s.Tabs[tabLabel]
	return t.Started, ok
}

// newSession returns a session that has asked nothing.
func newSession(id, project string) *Session {
	return &Session{ID: id, Project: project, Open: map[string]bool{}}
}

// Find returns the session the board holds, nil when it holds none of the id.
func (s *Sessions) Find(id string) *Session {
	for _, sess := range s.Board {
		if sess.ID == id {
			return sess
		}
	}
	return nil
}

// Knows reports whether the board holds the session: it has posted an ask or
// was linked to a tab docket started.
func (s *Sessions) Knows(id string) bool {
	return s.Find(id) != nil
}

// Project returns the project directory of the session, and whether the board
// holds the session.
func (s *Sessions) Project(id string) (string, bool) {
	sess := s.Find(id)
	if sess == nil {
		return "", false
	}
	return sess.Project, true
}

// Projects returns the project folders docket knows, each once: those of each
// session it ever had on the board, and those of a log.started or a
// project.known line.
func (s *Sessions) Projects() []string { return append([]string{}, s.Folders...) }

// planOpened takes a log.opened line, with which a tab no session used is
// forgotten in time.
func (s *Sessions) planOpened(log.Line) (func(), error) {
	named := s.landingTabLabels()
	return func() { s.dropUnusedTabs(named) }, nil
}

// dropUnusedTabs forgets each tab that no session used when the log file before
// started either, one a landing names aside. One opened since may still be
// starting.
func (s *Sessions) dropUnusedTabs(named []string) {
	for tabLabel, t := range s.Tabs {
		used := slices.Contains(named, tabLabel) || slices.ContainsFunc(s.Board, func(sess *Session) bool {
			return slices.Contains([]string{sess.TabLabel, sess.ReplacedTabLabel}, tabLabel)
		})
		if !used && t.Unused {
			delete(s.Tabs, tabLabel)
			continue
		}
		t.Unused = !used
		s.Tabs[tabLabel] = t
	}
}

// planPosted takes an asks.posted line, which puts its session on the board.
func (s *Sessions) planPosted(l log.Line) (func(), error) {
	d, err := logline.ReadPosted(l)
	if err != nil {
		return nil, err
	}
	return func() {
		delete(s.LeftRemoved, l.Session)
		sess := s.Find(l.Session)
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
func (s *Sessions) planSent(l log.Line) (func(), error) {
	d, err := logline.ReadSent(l)
	if err != nil {
		return nil, err
	}
	return func() {
		for _, a := range d.Answers {
			s.settle(d.Session, a.Thread)
		}
	}, nil
}

// planWithdrawn takes a cards.withdrawn line, after which the threads it names are
// open no more.
func (s *Sessions) planWithdrawn(l log.Line) (func(), error) {
	var d logline.Withdrawn
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	return func() {
		for _, id := range d.Threads {
			s.settle(l.Session, id)
		}
	}, nil
}

// settle notes that the thread of the session is open no more. The board may hold
// no such session.
func (s *Sessions) settle(id, thread string) {
	if sess := s.Find(id); sess != nil {
		delete(sess.Open, thread)
	}
}

// planFeedPosted takes a feed.posted line for the project's folder.
func (s *Sessions) planFeedPosted(l log.Line) (func(), error) {
	var d logline.FeedPosted
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	return func() { s.addFolder(d.Project) }, nil
}

// addFolder keeps a project folder.
func (s *Sessions) addFolder(dir string) {
	if dir != "" && !slices.Contains(s.Folders, dir) {
		s.Folders = append(s.Folders, dir)
	}
}

// IsLinked reports whether the session has reported in from the tab of tabLabel
// and has not ended since. No session has reported in from the empty tab label.
func (s *Sessions) IsLinked(id, tabLabel string) bool {
	sess := s.Find(id)
	return sess != nil && tabLabel != "" && sess.TabLabel == tabLabel && !s.EndedSince(id, sess.Linked)
}

// Unlinked reports whether the session, which reported in from the tab of
// tabLabel when the last line was the one at arrived, is still to be linked to
// that tab: it has not ended since that line, and is not linked to it. The
// caller holds the Sessions' lock.
func (s *Sessions) Unlinked(id, tabLabel string, arrived int) bool {
	return !s.EndedSince(id, arrived) && !s.IsLinked(id, tabLabel)
}

// EndedSince reports whether a session.ended line of the session was applied
// after the line at seq, also for a session not on the board.
func (s *Sessions) EndedSince(id string, seq int) bool {
	return s.EndedAt[id] > seq
}

// planStarted takes a session.started line.
func (s *Sessions) planStarted(l log.Line) (func(), error) {
	var d logline.Started
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	if d.TabLabel == "" || d.Dir == "" {
		return nil, log.Refuse(log.Invalid, "data of %s needs a token and a dir", l.Action)
	}
	return func() {
		s.Tabs[d.TabLabel] = Tab{Started: d}
	}, nil
}

// IsTabUnknown reports whether err is, or wraps, a refusal of the kind
// NotFound. err must come from writing a session.linked line, where that kind
// means that no line started the line's tab.
func IsTabUnknown(err error) bool {
	refusal, ok := errors.AsType[*log.RefusalError](err)
	return ok && refusal.Kind == log.NotFound
}

// planLinked takes a session.linked line.
func (s *Sessions) planLinked(l log.Line) (func(), error) {
	var d logline.Linked
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	start, ok := s.Tabs[d.TabLabel]
	if !ok {
		return nil, log.Refuse(log.NotFound, "no session was started as tab %s", d.TabLabel)
	}
	return func() { s.link(l.Session, start.Started, l.Seq) }, nil
}

// link puts the session of the started tab on the board. A session already
// there keeps its project. seq is that of the line that links it.
func (s *Sessions) link(sessionID string, start logline.Started, seq int) {
	sess := s.Find(sessionID)
	if sess == nil {
		sess = newSession(sessionID, start.Dir)
		// One removed before the board held it stays removed until it asks.
		if st := s.statedSession(sessionID); st != nil {
			sess.Removed = st.Removed
		}
		s.Board = append(s.Board, sess)
		s.addFolder(start.Dir)
	}
	sess.TabLabel, sess.FirstPrompt = start.TabLabel, start.Prompt
	sess.Linked, sess.Changed = seq, seq
	for _, old := range s.Board {
		if old.ReplacedTabLabel == start.TabLabel {
			old.Changed = seq
		}
	}
}

// ReplacedBy returns the session that last reported in from the tab of the
// successor of sess, else that tab's tab label; "" for a session not replaced.
func (s *Sessions) ReplacedBy(sess *Session) string {
	if sess.ReplacedTabLabel == "" {
		return ""
	}
	return cmp.Or(s.LinkedFrom(sess.ReplacedTabLabel), sess.ReplacedTabLabel)
}

// LinkedFrom returns the session that last reported in from the tab of
// tabLabel, "" when none has.
func (s *Sessions) LinkedFrom(tabLabel string) string {
	id, linked := "", 0
	for _, sess := range s.Board {
		if sess.TabLabel == tabLabel && sess.Linked > linked {
			id, linked = sess.ID, sess.Linked
		}
	}
	return id
}

// planEnded takes a session.ended line. It forgets what the session last said it is
// doing. A session not on the board stays off it, but its end is kept for
// EndedSince.
func (s *Sessions) planEnded(l log.Line) (func(), error) {
	var d map[string]any
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	return func() {
		s.changeState(l.Session, l.Seq, func() { delete(s.States, l.Session) })
		s.EndedAt[l.Session] = l.Seq
		if sess := s.Find(l.Session); sess != nil {
			sess.end(l.Seq)
		}
	}, nil
}

// end marks the session ended, as of the line at seq.
func (s *Session) end(seq int) {
	s.Ended, s.Changed = true, seq
}

// Started reports whether docket started the session: it has reported in from a tab
// docket opened.
func (s *Sessions) Started(id string) bool {
	sess := s.Find(id)
	return sess != nil && sess.TabLabel != ""
}

// planLandRequested takes a land.requested line, with which docket is on in the
// session again.
func (s *Sessions) planLandRequested(l log.Line) (func(), error) {
	return func() { delete(s.Off, l.Session) }, nil
}

// planReplaced takes a session.replaced line. It refuses none, not even one it
// cannot read: that is left to the landing, which first refuses a session that is
// not landing.
func (s *Sessions) planReplaced(l log.Line) (func(), error) {
	var d logline.Replaced
	readable := logline.Read(l, &d) == nil
	sess := s.Find(l.Session)
	if !readable || sess == nil {
		return nil, nil
	}
	return func() { sess.ReplacedTabLabel, sess.Changed = d.TabLabel, l.Seq }, nil
}

// planClosed takes a session.closed line. It asks for no tab and no typed
// land, as a log.started file may not name their lines. Of a session not on the
// board it forgets what the session last said and keeps that it was closed.
func (s *Sessions) planClosed(l log.Line) (func(), error) {
	var d logline.Closed
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	id := cmp.Or(d.Session, l.Session)
	return func() {
		s.changeState(id, l.Seq, func() { delete(s.States, id) })
		sess := s.Find(id)
		if sess == nil {
			s.keptStated(id).Closed = true
			return
		}
		sess.end(l.Seq)
	}, nil
}

// Running reports whether the session is running: a process holds it, as held
// says, or the latest line, last, is its own and not its end.
func Running(id string, held map[string]bool, last log.Line) bool {
	return held[id] || last.Session == id && last.Action != logline.ActionEnded
}

// Leaving returns the line of each session that is gone with nothing open. No
// func may be nil. runs reports whether the session is running, as Running says,
// and told is false when the session files cannot tell. underWay reports
// whether a run of it is under way, waits whether an answer or a message waits
// for it, and landing whether its landing still keeps it, given whether it is
// removed.
func (s *Sessions) Leaving(
	runs func(session string) (runs, told bool),
	underWay, waits func(session string) bool,
	landing func(session string, removed bool) bool,
) []log.Entry {
	var lines []log.Entry
	for _, id := range s.everySession() {
		if s.isGone(id, runs) && !s.hasOpen(id, underWay, waits, landing) {
			lines = append(lines, log.Entry{Session: id, Action: logline.ActionSessionLeft, Data: s.leftData(id)})
		}
	}
	return lines
}

// everySession returns each session the state files name, each once, except one that
// has left already and is only in LeftRemoved.
func (s *Sessions) everySession() []string {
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

// isGone reports whether the session is not running or, when the session files
// cannot tell, whether it is shown ended.
func (s *Sessions) isGone(id string, runs func(session string) (runs, told bool)) bool {
	running, told := runs(id)
	if running {
		return false
	}
	return told || s.ShowsEnded(id)
}

// hasOpen reports whether an answer or a message waits for the session, its run
// is under way, or it is on the board and its landing still keeps it.
func (s *Sessions) hasOpen(id string, underWay, waits func(session string) bool, landing func(session string, removed bool) bool) bool {
	if waits(id) || underWay(id) {
		return true
	}
	sess := s.Find(id)
	return sess != nil && landing(id, sess.Removed != 0)
}

// leftData is the data of the session.left line of the session.
func (s *Sessions) leftData(id string) logline.SessionLeft {
	if _, removed := s.RemovedAt(id); removed {
		return logline.SessionLeft{Format: logline.FormatRemoved, Removed: true}
	}
	return logline.SessionLeft{}
}

// planSessionLeft takes a session.left line. Whether the session left removed is
// read from the line alone, so that a replay marks what the writer marked.
func (s *Sessions) planSessionLeft(l log.Line) (func(), error) {
	var d logline.SessionLeft
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	id := l.Session
	return func() {
		if d.Removed {
			s.LeftRemoved[id] = true
		}
		s.Board = slices.DeleteFunc(s.Board, func(sess *Session) bool { return sess.ID == id })
		s.Stated = slices.DeleteFunc(s.Stated, func(st *StatedSession) bool { return st.ID == id })
		delete(s.States, id)
		delete(s.Names, id)
		delete(s.Off, id)
		delete(s.EndedAt, id)
	}, nil
}

// NewFolders returns the line that keeps each folder of found that the sessions do
// not hold yet.
func (s *Sessions) NewFolders(found []string) []log.Entry {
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
func (s *Sessions) planProjectKnown(l log.Line) (func(), error) {
	var d logline.ProjectKnown
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	return func() { s.addFolder(d.Dir) }, nil
}

// planLogStarted takes a log.started line, which holds the project folders docket
// knew.
func (s *Sessions) planLogStarted(l log.Line) (func(), error) {
	var d log.Started
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	return func() {
		for _, dir := range d.Projects {
			s.addFolder(dir)
		}
	}, nil
}
