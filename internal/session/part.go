// What the page shows of each session that is the session's own, and which
// sessions it lists.

package session

import "docket/internal/richtext"

// Part is what the page shows of one session that is the session's own.
type Part struct {
	// Held is the session whose threads, landing and run the page shows with
	// this, nil for one the board does not hold and for a removed one.
	Held                   *Session
	Session, Name, Project string
	// Waiting is nil unless the session is waiting.
	Waiting   *Waiting
	IdleSince int64
	// LastPrompt and LastMessageDoc are set only with IdleSince.
	LastPrompt     string
	LastMessageDoc []richtext.Block
	FirstPrompt    string
	Ended          bool
	ReplacedBy     string
	// Messages are those not claimed, oldest first.
	Messages []Message
	// Removed says that the owner removed the session, which then has nothing
	// else but its id, name and project.
	Removed bool
}

// Shown returns the sessions the page lists when it loads: those on the board and
// not removed, in the order they came, then, in the order of their first state
// line, each the board does not hold that is flagged as idle or has a message
// not claimed. prompts are those that wait for the sessions, and openThread and
// hidden are those of IdleSince.
func (s *Sessions) Shown(prompts *Prompts, openThread func(session string) bool, hidden func(session string, ended bool) bool) []Part {
	var parts []Part
	for _, sess := range s.Board {
		if sess.Removed > 0 {
			continue
		}
		parts = append(parts, s.heldPart(sess, prompts, openThread, hidden))
	}
	return append(parts, s.statedParts(func(st *StatedSession) (Part, bool) { return s.shownStated(st, prompts, hidden) })...)
}

// ChangedSince returns, in the order of Shown, the sessions the page is to be
// told of after the line at seq. One on the board is listed when its state, its
// name or its own Changed changed after seq, a message of it was added, claimed
// or dropped after it, or elsewhere reports that what others show of it did. A
// removed one is listed, marked Removed, only when it was removed after seq. One
// the board does not hold is listed when it is flagged as idle or has a message
// not claimed, and its state or its name changed after seq, when its flag went
// after seq, without IdleSince, and when a message of it was added, claimed or
// dropped after seq, or elsewhere reports that what others show of it changed.
// prompts, openThread and hidden are those of Shown.
func (s *Sessions) ChangedSince(seq int, prompts *Prompts, openThread func(session string) bool, hidden func(session string, ended bool) bool, elsewhere func(session string) bool) []Part {
	var parts []Part
	for _, sess := range s.Board {
		if sess.Removed > 0 {
			if sess.Removed > seq {
				parts = append(parts, s.removedPart(sess.ID, sess.Project))
			}
			continue
		}
		if elsewhere(sess.ID) || s.ownChangedAfter(sess, prompts, seq) {
			parts = append(parts, s.heldPart(sess, prompts, openThread, hidden))
		}
	}
	return append(parts, s.statedParts(func(st *StatedSession) (Part, bool) {
		p, changed := s.changedStated(st, prompts, hidden, seq)
		return p, changed || st.Removed == 0 && elsewhere(st.ID)
	})...)
}

// ownChangedAfter reports whether a line after seq changed what the page shows of
// a session on the board that is its own.
func (s *Sessions) ownChangedAfter(sess *Session, prompts *Prompts, seq int) bool {
	return s.StateChangedAfter(sess.ID, seq) || s.NameChangedAfter(sess.ID, seq) || prompts.MessagesChangedAfter(sess.ID, seq) || sess.Changed > seq
}

// heldPart is the part of a session on the board and not removed.
func (s *Sessions) heldPart(sess *Session, prompts *Prompts, openThread func(session string) bool, hidden func(session string, ended bool) bool) Part {
	p := Part{Held: sess, Session: sess.ID, Project: sess.Project, FirstPrompt: sess.FirstPrompt,
		Ended:      sess.Ended && sess.ReplacedTabLabel == "",
		Waiting:    s.Waiting(sess.ID),
		ReplacedBy: s.ReplacedBy(sess),
		IdleSince:  s.IdleSince(sess, openThread, hidden)}
	return s.withAbout(p, prompts)
}

// removedPart is the part of a removed session.
func (s *Sessions) removedPart(id, project string) Part {
	return Part{Session: id, Name: s.Name(id), Project: project, Removed: true}
}

// withAbout is the part with the session's name, its messages not claimed and,
// while it is flagged as idle, the last message and the last prompt of its
// state.
func (s *Sessions) withAbout(p Part, prompts *Prompts) Part {
	p.Name = s.Name(p.Session)
	p.Messages = prompts.Messages(p.Session)
	if p.IdleSince == 0 {
		return p
	}
	held := s.States[p.Session]
	p.LastPrompt = held.State.LastPrompt
	if held.State.LastMessage != "" {
		p.LastMessageDoc = s.RenderedMessage(p.Session)
	}
	return p
}

// statedParts returns, in the order they were first kept, the parts picked of
// the sessions the board does not hold.
func (s *Sessions) statedParts(pick func(*StatedSession) (Part, bool)) []Part {
	var parts []Part
	for _, st := range s.Stated {
		if s.Find(st.ID) != nil {
			continue
		}
		if p, ok := pick(st); ok {
			parts = append(parts, p)
		}
	}
	return parts
}

// shownStated is the part of a session the board does not hold, while it is
// flagged as idle, which hidden takes away, or has a message not claimed.
func (s *Sessions) shownStated(st *StatedSession, prompts *Prompts, hidden func(session string, ended bool) bool) (Part, bool) {
	since := s.States[st.ID].IdleFlag()
	if hidden(st.ID, s.ShowsEnded(st.ID)) {
		since = 0
	}
	p := Part{Session: st.ID, Project: st.Project, IdleSince: since}
	p.Ended = since != 0 && s.ShowsEnded(st.ID)
	return s.withAbout(p, prompts), st.Removed == 0 && (since != 0 || prompts.HasMessage(st.ID))
}

// changedStated is the part of a session the board does not hold, when it was
// removed, its idle flag changed or went, or a message of it was added, claimed
// or dropped, after seq.
func (s *Sessions) changedStated(st *StatedSession, prompts *Prompts, hidden func(session string, ended bool) bool, seq int) (Part, bool) {
	p, shown := s.shownStated(st, prompts, hidden)
	switch {
	case st.Removed > 0:
		return s.removedPart(st.ID, st.Project), st.Removed > seq
	case shown:
		return p, st.Unflagged > seq || s.StateChangedAfter(st.ID, seq) || s.NameChangedAfter(st.ID, seq) || prompts.MessagesChangedAfter(st.ID, seq)
	}
	return p, st.Unflagged > seq || prompts.MessagesChangedAfter(st.ID, seq)
}
