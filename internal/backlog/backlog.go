// Package backlog is the beads that are not closed, by project: which of them
// are shown, in what order, which are ready or taken, and the priority and epic
// of each. It tells which beads hold the backlog back, as others wait for them,
// wait in a loop or are stuck, and decides the standing of each: its state with
// the reason. It also finds a report's bead among them, reads one opened bead, holds
// the reasons told why one could not be read and the beads bd said it does not
// have, and says which priority one can be set to.
//
// Running bd is not of it. Which project a bead's id belongs to is of project,
// and which bead is started is the scheduler's.
package backlog

import (
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"path/filepath"
	"slices"
)

// statusClosed is the status of a bead that is closed.
const statusClosed = "closed"

// TypeEpic is the type of a bead that is an epic.
const TypeEpic = "epic"

// readyLabel marks a bead that dispatch can take once bd ready lists it too.
const readyLabel = "ready:dispatch"

// defineLabel marks a bead whose stories are to be written once bd ready lists
// it.
const defineLabel = "ready:define"

// Listed is a bead as bd list and bd ready give it.
type Listed struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Status   string   `json:"status"`
	Priority int      `json:"priority"`
	Type     string   `json:"issue_type"`
	Parent   string   `json:"parent"`
	Labels   []string `json:"labels"`
	// Dependencies are those the bead has on others.
	Dependencies []Dependency `json:"dependencies"`
}

// Dependency is one bead's dependency on another, as bd list gives it.
type Dependency struct {
	On   string `json:"depends_on_id"`
	Type string `json:"type"`
}

// Bead is a bead as the backlog shows it.
type Bead struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Status   string   `json:"status"`
	Priority int      `json:"priority"`
	Type     string   `json:"type"`
	Parent   string   `json:"parent,omitempty"`
	Labels   []string `json:"labels"`
	Ready    bool     `json:"ready"`
	// AwaitsStories says that bd ready lists the bead, an epic or one with no
	// parent, and that it waits for its stories to be written. The page is not
	// told.
	AwaitsStories bool `json:"-"`
}

// HasReadyLabel reports whether the bead itself has the label that marks it
// ready, whether or not bd ready lists it.
func (b Bead) HasReadyLabel() bool {
	return slices.Contains(b.Labels, readyLabel)
}

// HasDefineLabel reports whether the bead itself has the label that asks for its
// stories to be written, whether or not bd ready lists it.
func (b Bead) HasDefineLabel() bool {
	return slices.Contains(b.Labels, defineLabel)
}

// Section is one project's beads. Error says why its beads could not be listed,
// and ReadyError why none of them could be told ready. StartAs is the name a
// start takes for the project, blank when no session can be started in it.
type Section struct {
	Project    string `json:"project"`
	Name       string `json:"name"`
	StartAs    string `json:"startAs,omitempty"`
	Beads      []Bead `json:"beads"`
	Error      string `json:"error,omitempty"`
	ReadyError string `json:"readyError,omitempty"`
	// Listed holds, by id, every bead bd list gave, nil when it failed.
	Listed map[string]Listed `json:"-"`
	// NoRun holds, by id, why docket starts no run of the kind of each of Beads
	// and of NotesWithParent.
	NoRun map[string]NoRun `json:"-"`
	// Going holds the beads, by id, of which a run of docket's is going.
	Going map[string]bool `json:"-"`
	// Runs holds, by bead, docket's run of it that is going or ended unfinished.
	Runs map[string]Run `json:"-"`
	// Units holds, by bead, the unit of it that has not landed.
	Units map[string]Unit `json:"-"`
	// Said holds, by session id, what each session last said.
	Said map[string]Said `json:"-"`
	// StartedBefore holds the beads the scheduler does not start as it has
	// before, and Refused, by id, why the last start of a bead was refused.
	StartedBefore map[string]bool   `json:"-"`
	Refused       map[string]string `json:"-"`
	// UnitsUnread says that no units scan has ended yet, so that a unit that
	// works on a bead may be unknown.
	UnitsUnread bool `json:"-"`
	// StartsUnlisted says that the workspace could not be listed, so that a
	// blank StartAs tells nothing.
	StartsUnlisted bool `json:"-"`
	// SchedulerOff says that the scheduler is switched off.
	SchedulerOff bool `json:"-"`
}

// Unsee drops from NoRun the marked ones of the beads, which the scheduler
// never sees, so that docket is said never to start them. What an epic decides
// of a story is kept. It changes the section's NoRun.
func (s Section) Unsee(ids []string) {
	for _, id := range ids {
		if s.Listed[id].marked() && !s.NoRun[id].byEpic() {
			delete(s.NoRun, id)
		}
	}
}

// Run is what docket knows of its run of a bead.
type Run struct {
	// Ended says that the run ended, or its unit failed, before the unit landed,
	// and ForStories that it writes the bead's stories, so that no unit is its
	// own. Flagged says that it is flagged as idle after its nudge.
	Ended, ForStories, Flagged bool
	// Sessions are the run's own, the last of them last.
	Sessions []string
}

// Said is what a session last said it is doing: that it waits for the owner in
// its tab, or that it is idle. OpenThread says that it has a thread neither sent
// nor withdrawn.
type Said struct{ Waiting, Idle, OpenThread bool }

// Unit is what docket knows of a unit that has not landed.
type Unit struct {
	// Session is the one its record names, and Running says that it runs.
	// Failed says that dispatch has stopped the unit, and AwaitsOwner that it is
	// blocked on the owner.
	Session                      string
	Running, Failed, AwaitsOwner bool
}

// Projects returns the distinct known projects that have a prefix or a failed
// lookup, ordered by directory name, then path.
func Projects(known []string, prefixes, failures map[string]string) []string {
	var out []string
	for _, p := range known {
		if prefixes[p] != "" || failures[p] != "" {
			out = append(out, p)
		}
	}
	slices.SortFunc(out, func(a, b string) int {
		return cmp.Or(cmp.Compare(filepath.Base(a), filepath.Base(b)), cmp.Compare(a, b))
	})
	return slices.Compact(out)
}

// NameStarts sets StartAs on each section whose project canStart says a session
// can be started in.
func NameStarts(sections []Section, canStart func(project string) bool) {
	for i, section := range sections {
		if canStart(section.Project) {
			sections[i].StartAs = section.Name
		}
	}
}

// ParseListed parses bd list's output.
func ParseListed(out []byte) ([]Listed, error) {
	var listed []Listed
	if err := decode(out, &listed); err != nil {
		return nil, fmt.Errorf("parsing bd list output: %w", err)
	}
	return listed, nil
}

// decode reads what bd answered into into. A byte of it that is not UTF-8 is
// read as U+FFFD.
func decode(out []byte, into any) error {
	return json.Unmarshal(out, into, jsontext.AllowInvalidUTF8(true))
}

// ByID returns the beads by id, never nil.
func ByID(beads []Listed) map[string]Listed {
	byID := make(map[string]Listed, len(beads))
	for _, b := range beads {
		byID[b.ID] = b
	}
	return byID
}

// isNote reports whether the bead is a feedback or a ruling one, which keeps
// what was said and is no work of its own.
func (l Listed) isNote() bool {
	return slices.Contains(l.Labels, "feedback") || slices.Contains(l.Labels, "ruling")
}

// NotesWithParent returns the unclosed feedback and ruling beads that are no
// epic and have a parent, in no order. The backlog does not show them, and yet
// the epic tree holds them as it holds a story.
func NotesWithParent(listed map[string]Listed) []Bead {
	var notes []Bead
	for _, b := range listed {
		if b.isNote() && b.Type != TypeEpic && b.Parent != "" && b.Status != statusClosed {
			notes = append(notes, Bead{ID: b.ID, Status: b.Status, Type: b.Type, Parent: b.Parent, Labels: b.Labels})
		}
	}
	return notes
}

// Unclosed returns the listed beads the backlog shows, ordered by priority,
// then id.
func Unclosed(listed []Listed) []Bead {
	beads := []Bead{}
	for _, b := range listed {
		if b.Status == statusClosed || b.isNote() {
			continue
		}
		labels := b.Labels
		if labels == nil {
			labels = []string{}
		}
		beads = append(beads, Bead{ID: b.ID, Title: b.Title, Status: b.Status, Priority: b.Priority,
			Type: b.Type, Parent: b.Parent, Labels: labels})
	}
	slices.SortFunc(beads, func(a, b Bead) int {
		return cmp.Or(cmp.Compare(a.Priority, b.Priority), cmp.Compare(a.ID, b.ID))
	})
	return beads
}

// Taken reports whether someone works on a bead already: one of its units, whose
// standings these are, has not landed.
func Taken(standings []string) bool {
	return slices.ContainsFunc(standings, func(standing string) bool { return standing != "landed" })
}

// ownLabelsCount reports whether the ready and define labels of the bead say
// something of it: of an epic, or of a bead with no parent, as bd copies an
// epic's labels to the stories created under it.
func ownLabelsCount(b Bead) bool {
	return b.Type == TypeEpic || b.Parent == ""
}

// MarkReady returns a copy of the beads in which those that are in bd ready's
// output and are an epic or have no parent are ready when they have the ready
// label, and await their stories when they have the label ready:define.
func MarkReady(beads []Bead, out []byte) ([]Bead, error) {
	var listed []Listed
	if err := decode(out, &listed); err != nil {
		return nil, fmt.Errorf("parsing bd ready output: %w", err)
	}
	unblocked := make(map[string]bool, len(listed))
	for _, b := range listed {
		unblocked[b.ID] = true
	}
	marked := slices.Clone(beads)
	for i, b := range marked {
		marked[i].Ready = unblocked[b.ID] && slices.Contains(b.Labels, readyLabel) && ownLabelsCount(b)
		marked[i].AwaitsStories = unblocked[b.ID] && slices.Contains(b.Labels, defineLabel) && ownLabelsCount(b)
	}
	return marked, nil
}
