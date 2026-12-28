package board

// sessionsFile is what sessions.json holds: what the sessions and their landings
// keep, joined. Its fields and those of keptSession stand in the order they have
// in the file, and each is exported, as encoding/json leaves out any other in
// silence.
type sessionsFile struct {
	LastCard    int
	Board       []*keptSession
	States      map[string]*heldState
	Names       map[string]sessionName
	Stated      []*statedSession
	Off         map[string]bool
	EndedAt     map[string]int
	Tabs        map[string]tab
	Folders     []string
	LeftRemoved map[string]bool
}

// keptSession is a session on the board, with its landing.
type keptSession struct {
	ID          string
	Project     string
	Threads     []keptThread
	FirstAsk    string
	Tab         string
	FirstPrompt string
	Linked      int
	Land        land
	Ended       bool
	ReplacedTab string
	// Changed is the larger of the session's and its landing's.
	Changed              int
	Removed, LastStopped int
	MessageClaimed       int `json:",omitempty"`
}

// emptySessionsFile returns what the file holds before any line.
func emptySessionsFile() any {
	s, ls := newSessions(), newLandings()
	return joinSessions(&s, &ls)
}

// joinSessions returns what the file is to hold of the two. A list that is nil
// stays nil, as the file tells one from an empty one, and a nil session is
// carried as a null entry.
func joinSessions(s *sessions, ls *landings) *sessionsFile {
	f := &sessionsFile{LastCard: s.LastCard, States: s.States, Names: s.Names, Stated: s.Stated, Off: s.Off,
		EndedAt: s.EndedAt, Tabs: s.Tabs, Folders: s.Folders, LeftRemoved: s.LeftRemoved}
	if s.Board != nil {
		f.Board = make([]*keptSession, 0, len(s.Board))
	}
	for _, sess := range s.Board {
		if sess == nil {
			f.Board = append(f.Board, nil)
			continue
		}
		l := ls.landingOf(sess.ID)
		f.Board = append(f.Board, &keptSession{ID: sess.ID, Project: sess.Project, Threads: sess.Threads, FirstAsk: l.FirstAsk,
			Tab: sess.Tab, FirstPrompt: sess.FirstPrompt, Linked: sess.Linked, Land: l.Land, Ended: sess.Ended, ReplacedTab: sess.ReplacedTab,
			Changed: max(sess.Changed, l.Changed), Removed: sess.Removed, LastStopped: l.LastStopped, MessageClaimed: sess.MessageClaimed})
	}
	return f
}

// dealSessions gives each of the two its share of what was read, a *sessionsFile.
// Both take Changed: whoever asks takes the larger. A null entry of the Board is
// carried as a nil session, and of an id that stands twice the first entry's
// landing is kept.
func dealSessions(read any, s *sessions, ls *landings) {
	f, ok := read.(*sessionsFile)
	if !ok {
		panic("invariant: sessions.json is read into a sessionsFile")
	}
	s.LastCard, s.States, s.Names, s.Stated, s.Off = f.LastCard, f.States, f.Names, f.Stated, f.Off
	s.EndedAt, s.Tabs, s.Folders, s.LeftRemoved = f.EndedAt, f.Tabs, f.Folders, f.LeftRemoved
	s.Board = nil
	if f.Board != nil {
		s.Board = make([]*session, 0, len(f.Board))
	}
	ls.bySession = make(map[string]*landing, len(f.Board))
	for _, k := range f.Board {
		if k == nil {
			s.Board = append(s.Board, nil)
			continue
		}
		s.Board = append(s.Board, &session{ID: k.ID, Project: k.Project, Threads: k.Threads,
			Asked: len(k.Threads) > 0, Open: openOf(k.Threads), Tab: k.Tab, FirstPrompt: k.FirstPrompt,
			Linked: k.Linked, Ended: k.Ended, ReplacedTab: k.ReplacedTab, Changed: k.Changed, Removed: k.Removed, MessageClaimed: k.MessageClaimed})
		if ls.bySession[k.ID] == nil {
			ls.bySession[k.ID] = &landing{Land: k.Land, FirstAsk: k.FirstAsk, LastStopped: k.LastStopped, Changed: k.Changed}
		}
	}
}

// openOf returns the id of each thread neither sent nor withdrawn.
func openOf(threads []keptThread) map[string]bool {
	open := map[string]bool{}
	for _, t := range threads {
		if t.Settled == "" {
			open[t.ID] = true
		}
	}
	return open
}
