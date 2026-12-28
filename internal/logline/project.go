package logline

// ActionFileOpened is the action of a file.opened line, whose data is the
// server's fileOpened.
const ActionFileOpened = "file.opened"

// The action of a line docket writes itself, as a new log file starts.
const (
	// ActionProjectKnown is docket keeping the folder of a project it found.
	ActionProjectKnown = "project.known"
)

// ProjectKnown is the data of a project.known line.
type ProjectKnown struct {
	Dir string `json:"dir"`
}
