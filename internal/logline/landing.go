package logline

// The actions of how a session finishes.
const (
	// ActionLandRequested is a session docket started asking to land the plane.
	ActionLandRequested = "land.requested"
	// ActionLandTyped is docket having typed "land the plane" into its tab, from
	// which on the session is landing.
	ActionLandTyped = "land.typed"
	// ActionLandFailed is docket having failed to type it.
	ActionLandFailed = "land.failed"
	// ActionLandCalledOff is a card posted by a landing session, which ends the
	// landing.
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
