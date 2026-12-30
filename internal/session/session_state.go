package session

import (
	"time"

	"docket/internal/log"
	"docket/internal/logline"
	"docket/internal/richtext"
)

// Waiting is the flag of a session that is waiting: what it waits for, and its
// last message with that message parsed as markdown. A message past richtext's
// limits is parsed as plain text, and still whole.
type Waiting struct {
	WaitingFor string           `json:"waitingFor"`
	Message    string           `json:"message,omitempty"`
	MessageDoc []richtext.Block `json:"messageDoc,omitempty"`
}

// HeldState is what a session last said it is doing, and what has happened to
// it since.
type HeldState struct {
	State logline.SessionState
	// Changed is the seq of the line that last changed the state.
	Changed int
	// IdleSince is the time, in unix ms, of the state line that began the
	// current run of idle states, 0 when the state is not idle. Off says that
	// docket was turned off in the session since the state, and Claimed that the
	// session picked up something from docket since it: answers, a message or what
	// came of its branch.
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
func (s *Sessions) SessionState(id string) (logline.SessionState, bool) {
	held, ok := s.States[id]
	if !ok {
		return logline.SessionState{}, false
	}
	return held.State, true
}

// IsWaiting reports whether the session last said it is waiting.
func (s *Sessions) IsWaiting(id string) bool {
	state, ok := s.SessionState(id)
	return ok && state.Status == logline.StatusWaiting
}

// StateOff reports whether docket was turned off in the session since its last
// session.state line.
func (s *Sessions) StateOff(id string) bool {
	held, ok := s.States[id]
	return ok && held.Off
}

// News reports whether state, which the session says, is worth a line in the
// log: the session holds no state, state differs from the one it holds in more
// than its project, or docket was turned off in the session since. The caller
// holds the Sessions' lock.
func (s *Sessions) News(id string, state logline.SessionState) bool {
	held, ok := s.SessionState(id)
	return !ok || !sameButProject(held, state) || s.StateOff(id)
}

// OffSinceLand reports whether docket was turned off in the session since it
// last asked to land.
func (s *Sessions) OffSinceLand(id string) bool {
	return s.Off[id]
}

// planDocketOff takes a session.docket-off line. It keeps what the
// session last said it is doing, marked as from before docket was turned off.
func (s *Sessions) planDocketOff(l log.Line) (func(), error) {
	var d map[string]any
	if err := logline.Read(l, &d); err != nil {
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
func (s *Sessions) planClaimed(l log.Line) (func(), error) {
	var d logline.Claimed
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	held, said := s.States[l.Session]
	sess := s.Find(l.Session)
	marksSession := sess != nil && d.Kind == logline.MessageKind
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

// planSessionState takes a session.state line.
func (s *Sessions) planSessionState(l log.Line) (func(), error) {
	var d logline.SessionStateLine
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	switch d.Status {
	case logline.StatusBusy, logline.StatusIdle, logline.StatusWaiting:
	default:
		return nil, log.Refuse(log.Invalid, "status %q is not %s, %s or %s", d.Status, logline.StatusBusy, logline.StatusIdle, logline.StatusWaiting)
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
		next := &HeldState{State: state, Changed: l.Seq, IdleSince: idleRunStart(s.States[l.Session], state.Status, l.At)}
		s.noteStated(l.Session, state.Project)
		s.changeState(l.Session, l.Seq, func() { s.States[l.Session] = next })
	}, nil
}

// idleRunStart returns the idleSince of a state of the status, said at the
// time, that follows previous, nil for a session that holds no state. It goes on
// from previous unless the session has picked up something from docket since.
func idleRunStart(previous *HeldState, status string, at time.Time) int64 {
	if status != logline.StatusIdle {
		return 0
	}
	if since := previous.IdleFlag(); since != 0 && !previous.Claimed {
		return since
	}
	return at.UnixMilli()
}

// IdleFlag returns since when a session with nothing else to show for itself is
// flagged as idle, 0 when its state flags nothing. The state may be nil.
func (h *HeldState) IdleFlag() int64 {
	if h == nil || h.Off {
		return 0
	}
	return h.IdleSince
}

// StateChangedAfter reports whether a line after seq left the session's state.
func (s *Sessions) StateChangedAfter(id string, seq int) bool {
	held, ok := s.States[id]
	return ok && held.Changed > seq
}

// Waiting returns the session's flag, nil when it is not waiting.
func (s *Sessions) Waiting(id string) *Waiting {
	held, ok := s.States[id]
	if !ok || held.State.Status != logline.StatusWaiting {
		return nil
	}
	w := &Waiting{WaitingFor: held.State.WaitingFor, Message: held.State.LastMessage}
	if w.Message == "" {
		return w
	}
	w.MessageDoc = s.RenderedMessage(id)
	return w
}

// RenderedMessage is the last message of the session, which holds a state,
// parsed as markdown.
func (s *Sessions) RenderedMessage(id string) []richtext.Block {
	message := s.States[id].State.LastMessage
	if rendered := s.messageDocs[id]; rendered.message != message {
		s.messageDocs[id] = messageDoc{message, richtext.Markdown(message)}
	}
	return s.messageDocs[id].doc
}

// BeginsWait reports whether state starts a wait, given whether the session was
// waiting and whether docket was turned off in it since.
func BeginsWait(state logline.SessionState, waiting, off bool) bool {
	return state.Status == "waiting" && (!waiting || off)
}

// LoggedState is the log data for a state that follows held, the zero value for a
// session with no state yet. A message equal to the held one is only marked.
// The format and the marks are docket's own, never the session's.
func LoggedState(held, state logline.SessionState) logline.SessionStateLine {
	line := logline.SessionStateLine{SessionState: state}
	if state.LastMessage != "" && state.LastMessage == held.LastMessage {
		line.LastMessage = ""
		line.SameMessage = true
	}
	if state.LastPrompt != "" {
		line.Format = logline.FormatPrompt
	}
	if state.LastPrompt != "" && state.LastPrompt == held.LastPrompt {
		line.LastPrompt = ""
		line.SamePrompt = true
	}
	return line
}

// sameButProject reports whether the two states differ in nothing but their
// project, which alone is not worth a line in the log.
func sameButProject(a, b logline.SessionState) bool {
	a.Project = b.Project
	return a == b
}
