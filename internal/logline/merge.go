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
