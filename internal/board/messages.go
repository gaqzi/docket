package board

import (
	"slices"

	"docket/internal/log"
)

// ActionMessaged is the owner writing a message to a session.
const ActionMessaged = "session.messaged"

// messageKind is the Batch.Kind of a message.
const messageKind = "message"

// Messaged is the data of a session.messaged line: the session written to, the
// batch id the message is claimed under and the owner's text.
type Messaged struct {
	Mark

	Session string `json:"session"`
	Batch   string `json:"batch"`
	Text    string `json:"text"`
}

// Message is a message not claimed, as the page shows it. Change is the change
// id it was sent with, "" for one sent without.
type Message struct {
	Batch  string `json:"batch"`
	Text   string `json:"text"`
	Change string `json:"change,omitempty"`
}

// CheckMessage returns nil when docket takes a message for the session now.
// Else it returns a *log.RefusalError, the first that applies: NotFound for a
// session docket has had no ask and no state from, or that is removed, also one
// that has since left, Conflict for one a successor replaced, and Conflict for
// one that has ended or whose tab is closed, with no ask and no state since.
func (s *sessions) CheckMessage(id string) error {
	if _, removed := s.RemovedAt(id); removed || s.LeftRemoved[id] || !s.heardFrom(id) {
		return log.Refuse(log.NotFound, "unknown session %s", id)
	}
	if sess := s.session(id); sess != nil && sess.ReplacedTab != "" {
		return log.Refuse(log.Conflict, "session %s was replaced", id)
	}
	if s.endedLast(id) {
		return log.Refuse(log.Conflict, "session %s has ended", id)
	}
	return nil
}

// heardFrom reports whether the session has posted an ask or a state. It says so
// too of one closed while the board did not hold it.
func (s *sessions) heardFrom(id string) bool {
	return s.hasAsked(id) || s.statedSession(id) != nil
}

func (s *sessions) hasAsked(id string) bool {
	sess := s.session(id)
	return sess != nil && len(sess.Threads) > 0
}

// endedLast reports whether the session has ended, or its tab was closed, and it
// has posted no state and no ask since. An end or a close forgets its state.
func (s *sessions) endedLast(id string) bool {
	if _, said := s.States[id]; said {
		return false
	}
	if sess := s.session(id); sess != nil && (sess.Ended || s.hasAsked(id)) {
		// Its next ask clears the mark.
		return sess.Ended
	}
	st := s.statedSession(id)
	return s.EndedAt[id] > 0 || st != nil && st.Closed
}

// planMessaged takes a session.messaged line. It takes one of any session;
// CheckMessage is to be asked before one is logged.
func (a *answers) planMessaged(l log.Line) (func(), error) {
	var d Messaged
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	return func() {
		a.Waiting = append(a.Waiting, batch{ID: d.Batch, Session: d.Session, Text: d.Text, Kind: messageKind, Change: d.Change})
		a.Last++
		a.MessagesChanged[d.Session] = l.Seq
	}, nil
}

// planRemoved takes a session.removed line, which drops the session's messages
// whatever cards it names. Its answers stay.
func (a *answers) planRemoved(l log.Line) (func(), error) {
	var d Removed
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	return func() {
		if !a.hasMessage(d.Session) {
			return
		}
		a.Waiting = slices.DeleteFunc(a.Waiting, func(b batch) bool { return b.isMessageTo(d.Session) })
		a.MessagesChanged[d.Session] = l.Seq
	}, nil
}

// planOpened takes a log.opened line. A page that has seen none of the new file
// is sent the whole board, so no change before it is asked for.
func (a *answers) planOpened(log.Line) (func(), error) {
	return func() { clear(a.MessagesChanged) }, nil
}

// messages returns the session's messages not claimed, oldest first, nil when
// there are none.
func (a *answers) messages(session string) []Message {
	var messages []Message
	for _, b := range a.Waiting {
		if b.isMessageTo(session) {
			messages = append(messages, Message{Batch: b.ID, Text: b.Text, Change: b.Change})
		}
	}
	return messages
}

func (a *answers) hasMessage(session string) bool { return len(a.messages(session)) > 0 }

func (b batch) isMessageTo(session string) bool {
	return b.Kind == messageKind && b.Session == session
}

func (a *answers) messagesChangedAfter(session string, seq int) bool {
	return a.MessagesChanged[session] > seq
}
