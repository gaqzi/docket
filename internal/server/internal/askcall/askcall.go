// Package askcall is a call of asks: the order of its steps, with docket's lock,
// its log and the owner's devices handed in.
package askcall

import (
	"context"
	"sync"
)

// Call answers one call of asks. Every field is set.
type Call struct {
	// Lock is docket's lock.
	Lock sync.Locker
	// Log logs the asks, or finds them logged before, while Lock is held. It
	// returns the reply to the call; fresh says that the asks were logged just
	// now, and ok is false when the call has been answered.
	Log func() (reply map[string]any, fresh, ok bool)
	// Notify tells the owner of fresh asks, while Lock is held.
	Notify func(ctx context.Context)
	// Unlocked runs once Lock is free again.
	Unlocked func()
}

// Run takes the steps of the call, and returns the reply to write, holding no
// lock. When false, the call has been answered.
func (c Call) Run(ctx context.Context) (map[string]any, bool) {
	reply, ok := c.logged(ctx)
	c.Unlocked()
	return reply, ok
}

// logged logs the asks and notifies the owner of them, holding Lock.
func (c Call) logged(ctx context.Context) (map[string]any, bool) {
	c.Lock.Lock()
	defer c.Lock.Unlock()
	reply, fresh, ok := c.Log()
	if fresh {
		c.Notify(ctx)
	}
	return reply, ok
}
