package logline

// ActionPrioritized is the action of a bead.prioritized line.
const ActionPrioritized = "bead.prioritized"

// Prioritized is the data of a bead.prioritized line: the bead, the project bd
// ran in and the priority it was set to.
type Prioritized struct {
	Mark

	ID       string `json:"id"`
	Project  string `json:"project"`
	Priority int    `json:"priority"`
}
