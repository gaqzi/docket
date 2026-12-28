package session

import (
	"slices"

	"docket/internal/log"
	"docket/internal/logline"
)

// Message is a message not claimed, as the page shows it. Prompt is the prompt's
// id. Change is the change id it was sent with, "" for one sent without.
type Message struct {
	Prompt string `json:"batch"`
	Text   string `json:"text"`
	Change string `json:"change,omitempty"`
}

// planMessaged takes a session.messaged line. It takes one of any session;
// Reachable is to be asked before one is logged.
func (a *answers) planMessaged(l log.Line) (func(), error) {
	var d logline.Messaged
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	return func() {
		a.Waiting = append(a.Waiting, prompt{ID: d.Prompt, Session: d.Session, Text: d.Text, Kind: logline.MessageKind, Change: d.Change})
		a.Last++
		a.MessagesChanged[d.Session] = l.Seq
	}, nil
}

// planRemoved takes a session.removed line, which drops the session's messages
// whatever cards it names. Its answers stay.
func (a *answers) planRemoved(l log.Line) (func(), error) {
	var d logline.Removed
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	return func() {
		if !a.HasMessage(d.Session) {
			return
		}
		a.Waiting = slices.DeleteFunc(a.Waiting, func(p prompt) bool { return p.isMessageTo(d.Session) })
		a.MessagesChanged[d.Session] = l.Seq
	}, nil
}

// planOpened takes a log.opened line. A page that has seen none of the new file
// is sent the whole board, so no change before it is asked for.
func (a *answers) planOpened(log.Line) (func(), error) {
	return func() { clear(a.MessagesChanged) }, nil
}

// Messages returns the session's messages not claimed, oldest first, nil when
// there are none.
func (a *answers) Messages(session string) []Message {
	var messages []Message
	for _, p := range a.Waiting {
		if p.isMessageTo(session) {
			messages = append(messages, Message{Prompt: p.ID, Text: p.Text, Change: p.Change})
		}
	}
	return messages
}

// HasMessage reports whether a message of the session is not claimed.
func (a *answers) HasMessage(session string) bool { return len(a.Messages(session)) > 0 }

func (p prompt) isMessageTo(session string) bool {
	return p.Kind == logline.MessageKind && p.Session == session
}

// MessagesChangedAfter reports whether a line after seq added, claimed or
// dropped a message of the session, in the current log file.
func (a *answers) MessagesChangedAfter(session string, seq int) bool {
	return a.MessagesChanged[session] > seq
}
