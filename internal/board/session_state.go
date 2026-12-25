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
	state SessionState
	// changed is the seq of the line that last changed the state.
	changed int
	// idleSince is the time, in unix ms, of the state line that began the
	// current run of idle states, 0 when the state is not idle. off says that
	// docket was turned off in the session since the state.
	idleSince int64
	off       bool
	// messageDoc is the last message rendered, nil until a view first needs it,
	// so that replaying a log renders none.
	messageDoc []richtext.Block
}

// SessionState returns the state the session's last session.state line left,
// and whether there is one.
func (s *State) SessionState(id string) (SessionState, bool) {
	held, ok := s.states[id]
	if !ok {
		return SessionState{}, false
	}
	return held.state, true
}

// IsWaiting reports whether the session last said it is waiting.
func (s *State) IsWaiting(id string) bool {
	state, ok := s.SessionState(id)
	return ok && state.Status == statusWaiting
}

// StateOff reports whether docket was turned off in the session since its last
// session.state line.
func (s *State) StateOff(id string) bool {
	held, ok := s.states[id]
	return ok && held.off
}

// OffSinceLand reports whether docket was turned off in the session since it
// last asked to land.
func (s *State) OffSinceLand(id string) bool {
	return s.offSinceLand[id]
}

// planDocketOff is planAction for a session.docket-off line. It keeps what the
// session last said it is doing, marked as from before docket was turned off.
func (s *State) planDocketOff(l log.Line) (func(), error) {
	var d map[string]any
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	return func() {
		s.offSinceLand[l.Session] = true
		s.changeState(l.Session, func() {
			if held, ok := s.states[l.Session]; ok {
				held.off, held.changed = true, s.seq
			}
		})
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

// planSessionState is planAction for a session.state line.
func (s *State) planSessionState(l log.Line) (func(), error) {
	var d SessionStateLine
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	switch d.Status {
	case statusBusy, statusIdle, statusWaiting:
	default:
		return nil, refuse(Invalid, "status %q is not %s, %s or %s", d.Status, statusBusy, statusIdle, statusWaiting)
	}
	held, _ := s.SessionState(l.Session)
	if d.SameMessage && held.LastMessage == "" {
		return nil, refuse(NotFound, "session %s holds no message for sameMessage to keep", l.Session)
	}
	if d.SamePrompt && held.LastPrompt == "" {
		return nil, refuse(NotFound, "session %s holds no message for samePrompt to keep", l.Session)
	}
	return func() {
		state := d.SessionState
		if d.SamePrompt {
			state.LastPrompt = held.LastPrompt
		}
		if d.SameMessage {
			state.LastMessage = held.LastMessage
		}
		next := &heldState{state: state, changed: s.seq, idleSince: idleRunStart(s.states[l.Session], state.Status, l.At)}
		s.noteStated(l.Session, state.Project)
		s.changeState(l.Session, func() { s.states[l.Session] = next })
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
	if h == nil || h.off {
		return 0
	}
	return h.idleSince
}

// stateChangedAfter reports whether a line after seq left the session's state.
func (s *State) stateChangedAfter(id string, seq int) bool {
	held, ok := s.states[id]
	return ok && held.changed > seq
}

// waiting returns the session's flag, nil when it is not waiting.
func (s *State) waiting(id string) *Waiting {
	held, ok := s.states[id]
	if !ok || held.state.Status != statusWaiting {
		return nil
	}
	w := &Waiting{WaitingFor: held.state.WaitingFor, Message: held.state.LastMessage}
	if w.Message == "" {
		return w
	}
	w.MessageDoc = held.renderedMessage()
	return w
}

// renderedMessage is the last message parsed as markdown.
func (h *heldState) renderedMessage() []richtext.Block {
	if h.messageDoc == nil {
		h.messageDoc = richtext.Markdown(h.state.LastMessage)
	}
	return h.messageDoc
}
