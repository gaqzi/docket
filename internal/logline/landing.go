package logline

import (
	"encoding/json/jsontext"
	"strconv"

	"docket/internal/log"
)

// The actions of how a session finishes.
const (
	// ActionLandRequested is a session docket started asking to land the plane.
	ActionLandRequested = "land.requested"
	// ActionLandTyped is docket having typed "land the plane" into its tab, from
	// which on the session is landing.
	ActionLandTyped = "land.typed"
	// ActionLandFailed is docket having failed to type it.
	ActionLandFailed = "land.failed"
	// ActionLandCalledOff is a card posted or a branch handed in by a landing
	// session, which ends the landing.
	ActionLandCalledOff = "land.called-off"
	// ActionHandOffComplete is the session having written its whole hand-off.
	ActionHandOffComplete = "handoff.complete"
	// ActionHandOffPasted is docket having pasted the request for the hand-off
	// and held its Enter back.
	ActionHandOffPasted = "handoff.pasted"
	// ActionHandOffAskedAgain is docket having typed the request for the
	// hand-off, and ActionHandOffAskFailed its having failed to.
	ActionHandOffAskedAgain = "handoff.asked-again"
	ActionHandOffAskFailed  = "handoff.ask-failed"
	// ActionRestartOpening is docket about to ask rex for the successor's tab.
	ActionRestartOpening = "restart.opening"
	// ActionRestartFailed is docket having failed to restart the session: its
	// hand-off cannot be taken, or the successor's tab did not open.
	ActionRestartFailed = "restart.failed"
	// ActionClosed is docket having closed the tab of a session: of a replaced
	// or a landed one, on its own or when the owner asks.
	ActionClosed = "session.closed"
	// ActionReplaced is the successor's tab having taken over from the session.
	// The session's own tab may still be open: left to the owner, or one rex could
	// not list or close.
	ActionReplaced = "session.replaced"
)

// ActionCloseFailed is docket having failed to close, on its own, the tab of a
// landed session. It does not try again.
const ActionCloseFailed = "session.close-failed"

// ActionCloseLeft is docket having left the tab of a session, landed or being
// restarted, to the owner, as it is split, holding more than one block, or, at
// a restart, as the session picked up a message since it asked to land. Its data
// is {}.
const ActionCloseLeft = "session.close-left"

// CalledOff is the data of a land.called-off line: the first thread posted since
// the land, or, with Format "branch", the first branch handed in since.
type CalledOff struct {
	Format string `json:"format,omitempty"`
	Thread string `json:"card,omitempty"`
	Branch string `json:"branch,omitempty"`
}

// FormatCalledOffBranch is the CalledOff.Format of a line that names a branch.
const FormatCalledOffBranch = "branch"

// HandOffComplete is the data of a handoff.complete line: the hand-off, "" when
// there is nothing to hand over.
type HandOffComplete struct {
	HandOff string `json:"handoff"`
}

// HandOffPasted is the data of a handoff.pasted line: the block the request was
// pasted into.
type HandOffPasted struct {
	Block string `json:"block"`
}

// RestartOpening is the data of a restart.opening line: the successor's tab
// label.
type RestartOpening struct {
	TabLabel string `json:"tab"`
}

// AskFailed is the data of a handoff.ask-failed line.
type AskFailed struct {
	Error string `json:"error"`
}

// RestartFailed is the data of a restart.failed line.
type RestartFailed struct {
	Error string `json:"error"`
}

// Closed is the data of a session.closed line: the tab closed. A close the
// owner asked for is logged under the page's id and names the Session; one
// docket made on its own is logged under the session and leaves Session empty.
type Closed struct {
	Mark

	Session string `json:"session,omitempty"`
	Tab     string `json:"window"`
}

// Replaced is the data of a session.replaced line: the successor's tab label,
// and why the old tab is still open, when rex could not list its blocks or
// close it. A tab left to the owner has a session.close-left line before this
// one, and no CloseError.
type Replaced struct {
	TabLabel   string `json:"tab"`
	CloseError string `json:"closeError,omitempty"`
}

// CloseFailed is the data of a session.close-failed line.
type CloseFailed struct {
	Error string `json:"error"`
}

// readCalledOffMark is ReadPlainMark for a land.called-off line, which has
// formats of its own and no change id.
func readCalledOffMark(l log.Line) (Mark, error) {
	var keys map[string]jsontext.Value
	if err := Read(l, &keys); err != nil {
		return Mark{}, err
	}
	format, present := keys["format"]
	if !present {
		return Mark{}, nil
	}
	if string(format) != strconv.Quote(FormatCalledOffBranch) {
		return Mark{}, log.Refuse(log.Invalid, "data of %s has an unknown format %s", l.Action, format)
	}
	var d CalledOff
	if err := Read(l, &d); err != nil {
		return Mark{}, err
	}
	if d.Branch == "" {
		return Mark{}, log.Refuse(log.Invalid, "data of %s has the format %q and no branch", l.Action, d.Format)
	}
	return Mark{}, nil
}
