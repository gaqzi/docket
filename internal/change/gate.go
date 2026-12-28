package change

import "sync"

// Gate lets one request at a time work on a change id, so that a resend waits
// for the first send. It is safe for concurrent use.
type Gate struct {
	mu   sync.Mutex
	held map[string]chan struct{}
}

// Claim waits until no one holds the change id, takes it and returns the
// function that gives it back. The id "", a change sent with none, is never
// held.
func (g *Gate) Claim(id string) (release func()) {
	if id == "" {
		return func() {}
	}
	for {
		g.mu.Lock()
		busy, taken := g.held[id]
		if !taken {
			break
		}
		g.mu.Unlock()
		<-busy
	}
	defer g.mu.Unlock()
	if g.held == nil {
		g.held = map[string]chan struct{}{}
	}
	done := make(chan struct{})
	g.held[id] = done
	return func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		delete(g.held, id)
		close(done)
	}
}
