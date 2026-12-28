package backlog

import (
	"slices"
	"sync"
)

// maxReasons is how many reasons Reasons keeps of one bead.
const maxReasons = 5

// Reasons holds, by bead, the reasons told why it could not be read. Its zero
// value holds none, and it is safe for concurrent use.
type Reasons struct {
	mu     sync.Mutex
	byBead map[string][]string
}

// Add keeps the reason of the bead and reports true, unless it is held already
// or the bead has as many as are kept.
func (r *Reasons) Add(id, reason string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	held := r.byBead[id]
	if len(held) >= maxReasons || slices.Contains(held, reason) {
		return false
	}
	if r.byBead == nil {
		r.byBead = map[string][]string{}
	}
	r.byBead[id] = append(held, reason)
	return true
}
