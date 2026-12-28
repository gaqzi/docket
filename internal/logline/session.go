package logline

// The actions of the sessions docket starts.
const (
	// ActionStarted is a tab docket opened for a new session.
	ActionStarted = "session.started"
	// ActionLinked is the Claude session in such a tab reporting in.
	ActionLinked = "session.linked"
	// ActionEnded is the Claude session having ended.
	ActionEnded = "session.ended"
)

// ActionSessionNamed is the action of the line that says what a session is
// called.
const ActionSessionNamed = "session.named"

// The actions of renaming a session.
const (
	// ActionRenamed is the owner giving a session a name on the page.
	ActionRenamed = "session.renamed"
	// ActionRenameSettled is the session having run the rename, whether Claude
	// took it or refused it.
	ActionRenameSettled = "session.rename-settled"
)

// ActionSessionState is the action of the line that says what a session is
// doing.
const ActionSessionState = "session.state"

// ActionDocketOff is the action of the line that says docket was turned off in a
// session. board.State.OffSinceLand holds from it until the session's next
// land.requested line.
const ActionDocketOff = "session.docket-off"

// ActionMessaged is the owner writing a message to a session.
const ActionMessaged = "session.messaged"

// ActionClaimed is the action of a batch.claimed line.
const ActionClaimed = "batch.claimed"

// ActionRemoved is the owner removing a session from the board.
const ActionRemoved = "session.removed"

// The action of the line that takes an entry out of a state file and that
// docket writes itself, as a new log file starts.
const (
	// ActionSessionLeft is docket having found that a session is gone with
	// nothing open.
	ActionSessionLeft = "session.left"
)
