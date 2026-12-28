package board

import (
	"slices"

	"docket/internal/log"
	"docket/internal/logline"
)

// settle keeps that the card is sent or withdrawn. The session may have none.
func (s *sessions) settle(id string, settled keptThread) {
	sess := s.session(id)
	if sess == nil {
		return
	}
	for i, t := range sess.Threads {
		if t.ID == settled.ID {
			settled.Question = t.Question
			sess.Threads[i] = settled
		}
	}
}

// settled returns the session's card settled in an earlier log file, nil for any
// other.
func (s *State) settled(session, id string) *keptThread {
	sess := s.session(session)
	if sess == nil || s.cards[id] != nil {
		return nil
	}
	i := slices.IndexFunc(sess.Threads, func(t keptThread) bool { return t.ID == id && t.Settled != "" })
	if i < 0 {
		return nil
	}
	return &sess.Threads[i]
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
			sess = &session{ID: l.Session, Project: d.Project}
			s.Board = append(s.Board, sess)
			s.addFolder(d.Project)
		}
		sess.Removed = 0
		sess.Ended = false
		if kept := s.kept(l.Session); kept.FirstAsk == "" {
			kept.FirstAsk = d.Asks[0].ID
		}
		for _, a := range d.Asks {
			sess.Threads = append(sess.Threads, keptThread{ID: a.ID, Question: a.Question})
		}
		s.LastCard += len(d.Asks)
	}, nil
}

func (s *sessions) planSent(l log.Line) (func(), error) {
	d, err := logline.ReadSent(l)
	if err != nil {
		return nil, err
	}
	return func() {
		for _, a := range d.Answers {
			s.settle(d.Session, keptThread{ID: a.Card, Settled: "sent", Answer: a.Answer, Reply: a.Reply})
		}
	}, nil
}

func (s *sessions) planWithdrawn(l log.Line) (func(), error) {
	var d logline.Withdrawn
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	return func() { s.withdraw(l.Session, d.Cards) }, nil
}

func (s *sessions) withdraw(session string, cards []string) {
	for _, id := range cards {
		s.settle(session, keptThread{ID: id, Settled: "withdrawn"})
	}
}
