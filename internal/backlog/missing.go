package backlog

import "sync"

// Missing holds the beads bd said it does not have, so that they are not asked
// for again. Its zero value holds none, and it is safe for concurrent use.
type Missing struct {
	mu     sync.Mutex
	byBead map[string]bool
}

// Ask returns what ask found of the bead. A bead ask says is missing is kept and
// returned as NotFound, and one already kept is returned so without calling ask.
// No lock is held while ask runs, so calls at once may each call it.
func (m *Missing) Ask(id string, ask func() (found Found, missing bool)) Found {
	if m.holds(id) {
		return Found{ID: id, Error: NotFound}
	}
	found, missing := ask()
	if !missing {
		return found
	}
	m.keep(id)
	return Found{ID: id, Error: NotFound}
}

func (m *Missing) holds(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.byBead[id]
}

func (m *Missing) keep(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.byBead == nil {
		m.byBead = map[string]bool{}
	}
	m.byBead[id] = true
}
