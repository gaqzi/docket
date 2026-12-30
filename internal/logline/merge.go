package logline

// ActionMergeRequested is a session handing in a branch to land on main.
const ActionMergeRequested = "merge.requested"

// MergeRequested is the data of a merge.requested line: the main checkout of
// the branch's repository, the branch and the commit it was at.
type MergeRequested struct {
	Mark

	Project string `json:"project"`
	Branch  string `json:"branch"`
	Commit  string `json:"commit"`
}

// ActionMergeLanded is land-branches having landed a branch on main.
const ActionMergeLanded = "merge.landed"

// MergeLanded is the data of a merge.landed line: the branch, the commit main
// has with it and how many times its tests were run.
type MergeLanded struct {
	Project string `json:"project"`
	Branch  string `json:"branch"`
	Commit  string `json:"commit"`
	Tests   int    `json:"tests"`
}

// ActionMergeFinished is docket being done with a branch, which leaves the
// queue, and telling its session what came of it.
const ActionMergeFinished = "merge.finished"

// The Push of a branch whose main was pushed, and of one whose main had no
// upstream to push to. A push that failed has git's reason in their place.
const (
	PushDone = "done"
	PushNone = "none"
)

// MergeFinished is the data of a merge.finished line: the branch, what became
// of pushing main, and the id and text of the prompt its session is given.
type MergeFinished struct {
	Project string `json:"project"`
	Branch  string `json:"branch"`
	Push    string `json:"push"`
	Batch   string `json:"batch"`
	Text    string `json:"text"`
}

// ActionMergeReturned is docket giving a branch that did not land back to its
// session: the branch leaves the queue.
const ActionMergeReturned = "merge.returned"

// The Outcome of a branch that was given back: it conflicts with main, its tests
// failed on top of main, or it is no longer there.
const (
	ReturnedConflict = "conflict"
	ReturnedFailed   = "failed"
	ReturnedGone     = "gone"
)

// MergeReturned is the data of a merge.returned line: the branch, why it did not
// land, what that outcome holds, and the id and text of the prompt its session
// is given. Onto is the commit of main it was tried on, Files those in conflict,
// Log the file the failed tests wrote and Tests how many times they were run.
type MergeReturned struct {
	Project string   `json:"project"`
	Branch  string   `json:"branch"`
	Outcome string   `json:"outcome"`
	Onto    string   `json:"onto,omitempty"`
	Files   []string `json:"files,omitempty"`
	Log     string   `json:"log,omitempty"`
	Tests   *int     `json:"tests,omitempty"`
	Batch   string   `json:"batch"`
	Text    string   `json:"text"`
}
