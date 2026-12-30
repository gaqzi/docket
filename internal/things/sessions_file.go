package things

import (
	"docket/internal/session"
	"docket/internal/session/landing"
	"docket/internal/thread"
)

// sessionsFile is what sessions.json holds: what the sessions, their landings and
// what is kept of their threads hold, joined. Its fields and those of keptSession
// stand in the order they have in the file, and each is exported, as encoding/json
// leaves out any other in silence.
type sessionsFile struct {
	LastThread  int `json:"LastCard"`
	Board       []*keptSession
	States      map[string]*session.HeldState
	Names       map[string]session.GivenName
	Stated      []*session.StatedSession
	Off         map[string]bool
	EndedAt     map[string]int
	Tabs        map[string]session.Tab
	Folders     []string
	LeftRemoved map[string]bool
}

// keptSession is a session on the board, with its landing and its threads.
type keptSession struct {
	ID               string
	Project          string
	Threads          []thread.Kept
	FirstAsk         string
	FirstBranch      string `json:",omitempty"`
	TabLabel         string `json:"Tab"`
	FirstPrompt      string
	Linked           int
	Land             landing.Progress
	Ended            bool
	ReplacedTabLabel string `json:"ReplacedTab"`
	// Changed is the larger of the session's and its landing's.
	Changed              int
	Removed, LastStopped int
	MessageClaimed       int `json:",omitempty"`
}

// emptySessionsFile returns what the file holds before any line.
func emptySessionsFile() any {
	s := session.New(nil, nil)
	return joinSessions(s, landing.New(s, nil, nil, nil, nil), thread.New(s.Knows))
}

// joinSessions returns what the file is to hold of the three. A list that is nil
// stays nil, as the file tells one from an empty one, and a nil session is
// carried as a null entry.
func joinSessions(s *session.Sessions, ls *landing.Landings, threads *thread.Threads) *sessionsFile {
	last, threadsOf := threads.Part()
	landings := ls.Part()
	f := &sessionsFile{LastThread: last, States: s.States, Names: s.Names, Stated: s.Stated, Off: s.Off,
		EndedAt: s.EndedAt, Tabs: s.Tabs, Folders: s.Folders, LeftRemoved: s.LeftRemoved}
	if s.Board != nil {
		f.Board = make([]*keptSession, 0, len(s.Board))
	}
	for _, sess := range s.Board {
		if sess == nil {
			f.Board = append(f.Board, nil)
			continue
		}
		var l landing.Kept
		if kept := landings[sess.ID]; kept != nil {
			l = *kept
		}
		f.Board = append(f.Board, &keptSession{ID: sess.ID, Project: sess.Project, Threads: threadsOf[sess.ID], FirstAsk: l.FirstAsk, FirstBranch: l.FirstBranch,
			TabLabel: sess.TabLabel, FirstPrompt: sess.FirstPrompt, Linked: sess.Linked, Land: l.Land, Ended: sess.Ended, ReplacedTabLabel: sess.ReplacedTabLabel,
			Changed: max(sess.Changed, l.Changed), Removed: sess.Removed, LastStopped: l.LastStopped, MessageClaimed: sess.MessageClaimed})
	}
	return f
}

// dealSessions gives each of the three its share of what was read, a *sessionsFile.
// The session and its landing both take Changed: whoever asks takes the larger. The
// session counts its open threads. A null entry of the Board is carried as a nil
// session, and of an id that stands twice the first entry's landing and threads are
// kept.
func dealSessions(read any, s *session.Sessions, ls *landing.Landings, threads *thread.Threads) {
	f, ok := read.(*sessionsFile)
	if !ok {
		panic("invariant: sessions.json is read into a sessionsFile")
	}
	s.States, s.Names, s.Stated, s.Off = f.States, f.Names, f.Stated, f.Off
	s.EndedAt, s.Tabs, s.Folders, s.LeftRemoved = f.EndedAt, f.Tabs, f.Folders, f.LeftRemoved
	s.Board = nil
	if f.Board != nil {
		s.Board = make([]*session.Session, 0, len(f.Board))
	}
	landingOf := make(map[string]*landing.Kept, len(f.Board))
	threadsOf := make(map[string][]thread.Kept, len(f.Board))
	for _, held := range f.Board {
		if held == nil {
			s.Board = append(s.Board, nil)
			continue
		}
		s.Board = append(s.Board, &session.Session{ID: held.ID, Project: held.Project, Asked: len(held.Threads) > 0, Open: openOf(held.Threads),
			TabLabel: held.TabLabel, FirstPrompt: held.FirstPrompt, Linked: held.Linked, Ended: held.Ended, ReplacedTabLabel: held.ReplacedTabLabel,
			Changed: held.Changed, Removed: held.Removed, MessageClaimed: held.MessageClaimed})
		if landingOf[held.ID] == nil {
			landingOf[held.ID] = &landing.Kept{Land: held.Land, FirstAsk: held.FirstAsk, FirstBranch: held.FirstBranch,
				LastStopped: held.LastStopped, Changed: held.Changed}
			threadsOf[held.ID] = held.Threads
		}
	}
	ls.SetPart(landingOf)
	threads.SetPart(f.LastThread, threadsOf)
}

// openOf returns the id of each thread neither sent nor withdrawn.
func openOf(threads []thread.Kept) map[string]bool {
	open := map[string]bool{}
	for _, t := range threads {
		if t.Settled == "" {
			open[t.ID] = true
		}
	}
	return open
}
