package backlog

// What is said of a bead whose state is not known.
const (
	// UnknownProject is said of a bead whose id is of no project.
	UnknownProject = "docket does not know its project"
	// NotFound is said of a bead bd does not know.
	NotFound = "not found"
	// Unread is said of a bead bd could not be asked about.
	Unread = "bd could not say how far it is"
)

// Found is how far a bead is. Title and Status are blank when Error says why
// they are not known, and all three while docket is still looking for the bead's
// project.
type Found struct {
	ID     string `json:"id"`
	Title  string `json:"title,omitempty"`
	Status string `json:"status,omitempty"`
	Error  string `json:"error,omitempty"`
}

// Index is what one read of the backlog knows of where beads are.
type Index struct {
	listed  map[string]map[string]Listed
	owner   func(id string) (project string, ok bool)
	looking bool
}

// NewIndex indexes the sections of a read by project. owner says which project's
// bead an id is, and looking that a project may still get its prefix.
func NewIndex(sections []Section, owner func(id string) (project string, ok bool), looking bool) Index {
	listed := make(map[string]map[string]Listed, len(sections))
	for _, section := range sections {
		listed[section.Project] = section.Listed
	}
	return Index{listed: listed, owner: owner, looking: looking}
}

// Find returns what the read says of the bead. When that takes a bd show, ask is
// the project to run it in, and blank otherwise.
func (x Index) Find(id string) (found Found, ask string) {
	found = Found{ID: id}
	project, ok := x.owner(id)
	if !ok {
		if !x.looking {
			found.Error = UnknownProject
		}
		return found, ""
	}
	listed := x.listed[project]
	if listed == nil {
		found.Error = Unread
		return found, ""
	}
	if b, held := listed[id]; held {
		found.Title, found.Status = b.Title, b.Status
		return found, ""
	}
	return found, project
}

// Closed returns the ids of the beads that bd says are closed.
func Closed(beads []Found) map[string]bool {
	closed := map[string]bool{}
	for _, b := range beads {
		if b.Status == statusClosed {
			closed[b.ID] = true
		}
	}
	return closed
}
