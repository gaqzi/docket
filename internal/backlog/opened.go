package backlog

import (
	"encoding/json"
	"fmt"
	"slices"
)

// Opened is the part of a bead the page shows when it is opened.
type Opened struct {
	ID                 string   `json:"id"`
	Title              string   `json:"title"`
	Status             string   `json:"status"`
	Description        string   `json:"description,omitempty"`
	Design             string   `json:"design,omitempty"`
	AcceptanceCriteria string   `json:"acceptance_criteria,omitempty"`
	Notes              string   `json:"notes,omitempty"`
	Labels             []string `json:"labels"`
}

// ReadOpened reads the bead of what bd show answered: the first entry, whatever
// its id, its labels never nil. found is false when the answer holds none.
func ReadOpened(text []byte) (opened Opened, found bool, err error) {
	var beads []Opened
	if err := json.Unmarshal(text, &beads); err != nil {
		return Opened{}, false, fmt.Errorf("parsing bd show output: %w", err)
	}
	if len(beads) == 0 {
		return Opened{}, false, nil
	}
	opened = beads[0]
	// bd prints no labels for a bead without any; the page reads an empty list.
	opened.Labels = append([]string{}, opened.Labels...)
	return opened, true, nil
}

// ReadFound reads how far the bead is from what bd show answered for it. bd show
// answers a shortened id with the bead it matches, so only an entry of the id
// itself counts.
func ReadFound(id string, text []byte) (Found, error) {
	var beads []Opened
	if err := json.Unmarshal(text, &beads); err != nil {
		return Found{}, fmt.Errorf("cannot parse what bd show answered for %s: %w", id, err)
	}
	i := slices.IndexFunc(beads, func(b Opened) bool { return b.ID == id })
	if i < 0 {
		return Found{ID: id, Error: NotFound}, nil
	}
	return Found{ID: id, Title: beads[i].Title, Status: beads[i].Status}, nil
}
