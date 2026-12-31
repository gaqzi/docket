// What bd says of the beads.

package cost

import (
	"encoding/json/v2"
	"fmt"
	"time"
)

// record is what is read of a bead as bd lists it.
type record struct {
	ID      string    `json:"id"`
	Title   string    `json:"title"`
	Type    string    `json:"issue_type"`
	Parent  string    `json:"parent"`
	Status  string    `json:"status"`
	Created time.Time `json:"created_at"`
	Started time.Time `json:"started_at"`
	Closed  time.Time `json:"closed_at"`
}

// ReadBeads reads bd's list; only a bead whose status is closed has Closed. It
// returns an error for a list it cannot decode or a bead with no id.
func ReadBeads(list []byte) ([]Bead, error) {
	var records []record
	if err := json.Unmarshal(list, &records, asWritten); err != nil {
		return nil, fmt.Errorf("read bd's list of beads: %w", err)
	}
	beads := make([]Bead, len(records))
	for i, r := range records {
		if r.ID == "" {
			return nil, fmt.Errorf("a bead in bd's list has no id: title %q", r.Title)
		}
		beads[i] = Bead{ID: r.ID, Title: r.Title, Type: r.Type, Parent: r.Parent, Created: r.Created.UTC(), Started: r.Started.UTC()}
		if r.Status == "closed" {
			beads[i].Closed = r.Closed.UTC()
		}
	}
	return beads, nil
}
