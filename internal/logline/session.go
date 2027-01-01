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
// session. session.Sessions.OffSinceLand holds from it until the session's next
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

// Claimed is the data of a batch.claimed line: the prompt id that is claimed. The
// line of a message has Kind "message". That of answers has none, as has every
// older line.
type Claimed struct {
	Prompt string `json:"batch"`
	Kind   string `json:"kind,omitempty"`
}

// ClaimedOf returns the data of the line that claims the prompt of the kind.
func ClaimedOf(prompt, kind string) Claimed {
	if kind != MessageKind {
		return Claimed{Prompt: prompt}
	}
	return Claimed{Prompt: prompt, Kind: kind}
}

// MessageKind is the Claimed.Kind of a message, and its session.Prompt.Kind.
const MessageKind = "message"

// Messaged is the data of a session.messaged line: the session written to, the
// prompt id the message is claimed under and the owner's text.
type Messaged struct {
	Mark

	Session string `json:"session"`
	Prompt  string `json:"batch"`
	Text    string `json:"text"`
}

// Started is the data of a session.started line: the tab and its tab label,
// the project by name and directory, and how claude was run in it.
// WithoutDirenv says that the owner asked for a start without direnv; a line of
// a version before 3 never says it. Model is the one claude was started with, ""
// for Claude Code's own default. A line of any version may lack it.
type Started struct {
	Mark

	TabLabel string `json:"token"`
	Tab      string `json:"window"`
	Project  string `json:"project"`
	Dir      string `json:"dir"`
	Mode     string `json:"mode"`
	Model    string `json:"model,omitzero"`
	Prompt   string `json:"prompt"`

	WithoutDirenv bool `json:"withoutDirenv,omitzero"`
}

// Linked is the data of a session.linked line, logged under the Claude session
// id: the tab label of the tab the session runs in.
type Linked struct {
	TabLabel string `json:"tab"`
}

// The statuses a session.state line can carry.
const (
	StatusBusy    = "busy"
	StatusIdle    = "idle"
	StatusWaiting = "waiting"
)

// SessionState is what a session was last doing, as it posts it. Status is
// "busy", "idle" or "waiting"; the other fields are empty when the session sent
// none. The page shows of it what a waiting session waits for, the last message
// of a session that is waiting or flagged as idle, and the owner's last prompt
// only of one flagged as idle.
type SessionState struct {
	Status      string `json:"status"`
	WaitingFor  string `json:"waitingFor,omitempty"`
	LastMessage string `json:"lastMessage,omitempty"`
	// LastPrompt is the owner's last message to the session.
	LastPrompt string `json:"lastPrompt,omitempty"`
	Project    string `json:"project,omitempty"`
}

// SessionStateLine is the data of a session.state line as the log holds it.
// SameMessage stands in for a last message that is unchanged from the one the
// session's previous line left, which the line then does not repeat, and
// SamePrompt does the same for the owner's message.
type SessionStateLine struct {
	SessionState

	SamePrompt  bool `json:"samePrompt,omitzero"`
	SameMessage bool `json:"sameMessage,omitzero"`
}

// Renamed is the data of a session.renamed line: the session renamed and the
// name the owner gave it. Its Change is what the session names once it has run
// the rename.
type Renamed struct {
	Mark

	Session string `json:"session"`
	Name    string `json:"name"`
}

// RenameSettled is the data of a session.rename-settled line, logged under the
// session: the change id of the rename it ran.
type RenameSettled struct {
	Change string `json:"change"`
}

// Removed is the data of a session.removed line: the session removed, and the
// threads the owner named. A nil Threads, which the line then leaves out, names
// every thread of the session; an empty one names none.
type Removed struct {
	Mark

	Session string   `json:"session"`
	Threads []string `json:"cards,omitzero"`
}

// SessionLeft is the data of a session.left line. The line of a session that
// left while it was removed has Removed set.
type SessionLeft struct {
	Removed bool `json:"removed,omitzero"`
}

// Named is the data of a session.named line.
type Named struct {
	Name string `json:"name"`
}
