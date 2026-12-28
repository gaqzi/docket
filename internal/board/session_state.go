package board

import (
	"encoding/json"
	"strconv"
	"time"

	"docket/internal/log"
	"docket/internal/richtext"
)

// ActionSessionState is the action of the line that says what a session is
// doing.
const ActionSessionState = "session.state"

// ActionDocketOff is the action of the line that says docket was turned off in a
// session. OffSinceLand holds from it until the session's next land.requested
// line.
const ActionDocketOff = "session.docket-off"

// FormatPrompt is the SessionStateLine.Format of a line that holds the owner's
// last message.
const FormatPrompt = "prompt"

// The statuses a session.state line can carry.
const (
	statusBusy    = "busy"
	statusIdle    = "idle"
	statusWaiting = "waiting"
)

// SessionState is what a session was last doing, as it posts it. Status is
// "busy", "idle" or "waiting"; the other fields are empty when the session sent
// none.
type SessionState struct {
	Status      string `json:"status"`
	WaitingFor  string `json:"waitingFor,omitempty"`
	LastMessage string `json:"lastMessage,omitempty"`
	// LastPrompt is the owner's last message to the session.
	LastPrompt string `json:"lastPrompt,omitempty"`
	Project    string `json:"project,omitempty"`
}

// Waiting is the flag of a session that is waiting: what it waits for, and its
// last message with that message parsed as markdown. A message past richtext's
// limits is parsed as plain text, and still whole.
type Waiting struct {
	WaitingFor string           `json:"waitingFor"`
	Message    string           `json:"message,omitempty"`
	MessageDoc []richtext.Block `json:"messageDoc,omitempty"`
}

// SessionStateLine is the data of a session.state line as the log holds it.
// SameMessage stands in for a last message that is unchanged from the one the
// session's previous line left, which the line then does not repeat, and
// SamePrompt does the same for the owner's message. A line that holds the
// owner's message, either way, has Format set to FormatPrompt.
type SessionStateLine struct {
	SessionState

	Format      string `json:"format,omitempty"`
	SamePrompt  bool   `json:"samePrompt,omitempty"`
	SameMessage bool   `json:"sameMessage,omitempty"`
}

type heldState struct {
	State SessionState
	// Changed is the seq of the line that last changed the state.
	Changed int
	// IdleSince is the time, in unix ms, of the state line that began the
	// current run of idle states, 0 when the state is not idle. Off says that
	// docket was turned off in the session since the state, and Claimed that the
	// session picked up answers or a message since it.
	IdleSince int64
	Off       bool
	Claimed   bool
}

// messageDoc is a session's last message and its trees.
type messageDoc struct {
	message string
	doc     []richtext.Block
}

// SessionState returns the state the session's last session.state line left,
// and whether there is one.
func (s *sessions) SessionState(id string) (SessionState, bool) {
	held, ok := s.States[id]
	if !ok {
		return SessionState{}, false
	}
	return held.State, true
}

// IsWaiting reports whether the session last said it is waiting.
func (s *sessions) IsWaiting(id string) bool {
	state, ok := s.SessionState(id)
	return ok && state.Status == statusWaiting
}

// StateOff reports whether docket was turned off in the session since its last
// session.state line.
func (s *sessions) StateOff(id string) bool {
	held, ok := s.States[id]
	return ok && held.Off
}

// OffSinceLand reports whether docket was turned off in the session since it
// last asked to land.
func (s *sessions) OffSinceLand(id string) bool {
	return s.Off[id]
}

// planDocketOff takes a session.docket-off line. It keeps what the
// session last said it is doing, marked as from before docket was turned off.
func (s *sessions) planDocketOff(l log.Line) (func(), error) {
	var d map[string]any
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	return func() {
		s.Off[l.Session] = true
		s.changeState(l.Session, l.Seq, func() {
			if held, ok := s.States[l.Session]; ok {
				held.Off, held.Changed = true, l.Seq
			}
		})
	}, nil
}

// planClaimed takes a batch.claimed line. It marks what the session last said
// it is doing as from before the claim and, when the line is that of a message,
// keeps its seq on the session. Whether it is one is read from the line alone.
// It returns no change when the session has neither to mark.
func (s *sessions) planClaimed(l log.Line) (func(), error) {
	var d Claimed
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	held, said := s.States[l.Session]
	sess := s.session(l.Session)
	marksSession := sess != nil && d.Kind == messageKind
	if !said && !marksSession {
		return nil, nil
	}
	return func() {
		if said {
			held.Claimed = true
		}
		if marksSession {
			sess.MessageClaimed = l.Seq
		}
	}, nil
}

// readStateMark is readMark for a session.state line, which has a format of its
// own.
func readStateMark(l log.Line) (Mark, error) {
	var keys map[string]json.RawMessage
	if err := decode(l, &keys); err != nil {
		return Mark{}, err
	}
	if string(keys["format"]) == strconv.Quote(FormatPrompt) {
		return Mark{}, nil
	}
	return readMark(l)
}

// planSessionState takes a session.state line.
func (s *sessions) planSessionState(l log.Line) (func(), error) {
	var d SessionStateLine
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	switch d.Status {
	case statusBusy, statusIdle, statusWaiting:
	default:
		return nil, log.Refuse(log.Invalid, "status %q is not %s, %s or %s", d.Status, statusBusy, statusIdle, statusWaiting)
	}
	held, _ := s.SessionState(l.Session)
	if d.SameMessage && held.LastMessage == "" {
		return nil, log.Refuse(log.NotFound, "session %s holds no message for sameMessage to keep", l.Session)
	}
	if d.SamePrompt && held.LastPrompt == "" {
		return nil, log.Refuse(log.NotFound, "session %s holds no message for samePrompt to keep", l.Session)
	}
	return func() {
		state := d.SessionState
		if d.SamePrompt {
			state.LastPrompt = held.LastPrompt
		}
		if d.SameMessage {
			state.LastMessage = held.LastMessage
		}
		next := &heldState{State: state, Changed: l.Seq, IdleSince: idleRunStart(s.States[l.Session], state.Status, l.At)}
		s.noteWritten(l.Session, d)
		s.noteStated(l.Session, state.Project)
		s.changeState(l.Session, l.Seq, func() { s.States[l.Session] = next })
	}, nil
}

// idleRunStart returns the idleSince of a state of the status, said at the
// time, that follows previous, nil for a session that holds no state.
func idleRunStart(previous *heldState, status string, at time.Time) int64 {
	if status != statusIdle {
		return 0
	}
	if since := previous.idleFlag(); since != 0 {
		return since
	}
	return at.UnixMilli()
}

// idleFlag returns since when a session with nothing else to show for itself is
// flagged as idle, 0 when its state flags nothing. The state may be nil.
func (h *heldState) idleFlag() int64 {
	if h == nil || h.Off {
		return 0
	}
	return h.IdleSince
}

// stateChangedAfter reports whether a line after seq left the session's state.
func (s *sessions) stateChangedAfter(id string, seq int) bool {
	held, ok := s.States[id]
	return ok && held.Changed > seq
}

// waiting returns the session's flag, nil when it is not waiting.
func (s *State) waiting(id string) *Waiting {
	held, ok := s.States[id]
	if !ok || held.State.Status != statusWaiting {
		return nil
	}
	w := &Waiting{WaitingFor: held.State.WaitingFor, Message: held.State.LastMessage}
	if w.Message == "" {
		return w
	}
	w.MessageDoc = s.renderedMessage(id)
	return w
}

// renderedMessage is the last message of the session, which holds a state,
// parsed as markdown.
func (s *State) renderedMessage(id string) []richtext.Block {
	message := s.States[id].State.LastMessage
	if rendered := s.messageDocs[id]; rendered.message != message {
		s.messageDocs[id] = messageDoc{message, richtext.Markdown(message)}
	}
	return s.messageDocs[id].doc
}
