// Package envload waits for the environments of folders to load: one load at a
// time for each key, apart from whoever asked for it, so that a try that comes
// again is answered by the load under way.
package envload

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"docket/internal/direnv"
)

// limit is how long a load is waited for.
const limit = 5 * time.Minute

// errTooSlow ends a load that has reached the limit.
var errTooSlow = errors.New("the load is too slow")

// Loads holds the loads by key, each until it is forgotten. It is made once, with
// each exported field set, and is safe for concurrent use.
type Loads struct {
	// Needed reports whether dir has an environment to load.
	Needed func(dir string) bool
	// Load loads the environment of dir until ctx ends, which it says with a
	// *direnv.UnfinishedError.
	Load func(ctx context.Context, dir string) error
	// Start runs work apart from the caller, on a context that does not end with
	// ctx, and reports whether it did.
	Start func(ctx context.Context, work func(context.Context)) bool
	// Stopped is the error of a load that docket's stop ended.
	Stopped error

	mu      sync.Mutex
	byKey   map[string]*Pending
	cancels map[*Pending]context.CancelCauseFunc
	stopped bool
}

// Pending is one load of one folder, under way or ended.
type Pending struct {
	done chan struct{}
	// err is written before done is closed.
	err error
}

// Done is closed when the load has ended.
func (l *Pending) Done() <-chan struct{} { return l.done }

// Wait returns once the load has ended, with what it failed with.
func (l *Pending) Wait() error {
	<-l.done
	return l.err
}

// Ended reports whether the load has ended, and then what it failed with.
func (l *Pending) Ended() (ended bool, err error) {
	select {
	case <-l.done:
		return true, l.err
	default:
		return false, nil
	}
}

func (l *Pending) end(err error) {
	l.err = err
	close(l.done)
}

// Find returns the load held for key.
func (ls *Loads) Find(key string) (*Pending, bool) {
	ls.mu.Lock()
	defer ls.mu.Unlock()
	load, found := ls.byKey[key]
	return load, found
}

// Forget drops the load held for key, so that the next Begin loads again. One
// under way goes on.
func (ls *Loads) Forget(key string) {
	ls.mu.Lock()
	defer ls.mu.Unlock()
	delete(ls.byKey, key)
}

// Begin returns the load held for key, or else begins one of dir and holds it. A
// folder with nothing to load gives a load that has ended. then, unless nil, is
// called once a load that this call began apart from it has ended.
func (ls *Loads) Begin(ctx context.Context, key, dir string, then func()) *Pending {
	ls.mu.Lock()
	defer ls.mu.Unlock()
	if load, found := ls.byKey[key]; found {
		return load
	}
	load := &Pending{done: make(chan struct{})}
	if ls.byKey == nil {
		ls.byKey = map[string]*Pending{}
	}
	ls.byKey[key] = load
	switch {
	case !ls.Needed(dir):
		load.end(nil)
	case ls.stopped || !ls.Start(ctx, func(ctx context.Context) { ls.run(ctx, load, dir, then) }):
		load.end(ls.Stopped)
	}
	return load
}

// run loads dir for the load, within the limit. It waits for Begin to have let
// go of mu.
func (ls *Loads) run(ctx context.Context, load *Pending, dir string, then func()) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	if !ls.watch(load, cancel) {
		cancel(ls.Stopped)
	}
	bounded, release := context.WithTimeoutCause(ctx, limit, errTooSlow)
	defer release()
	err := ls.Load(bounded, dir)
	if unfinished, ok := errors.AsType[*direnv.UnfinishedError](err); ok && errors.Is(unfinished.Cause, errTooSlow) {
		err = fmt.Errorf("the .envrc in %s did not load within %d minutes", unfinished.Dir, limit/time.Minute)
	}
	// Ended from outside, by Stop or as docket closes.
	if ctx.Err() != nil {
		err = ls.Stopped
	}
	ls.unwatch(load)
	load.end(err)
	if then != nil {
		then()
	}
}

// watch keeps cancel for Stop, unless that has been.
func (ls *Loads) watch(load *Pending, cancel context.CancelCauseFunc) bool {
	ls.mu.Lock()
	defer ls.mu.Unlock()
	if ls.stopped {
		return false
	}
	if ls.cancels == nil {
		ls.cancels = map[*Pending]context.CancelCauseFunc{}
	}
	ls.cancels[load] = cancel
	return true
}

func (ls *Loads) unwatch(load *Pending) {
	ls.mu.Lock()
	defer ls.mu.Unlock()
	delete(ls.cancels, load)
}

// Stop ends the loads under way and keeps more from beginning.
func (ls *Loads) Stop() {
	ls.mu.Lock()
	defer ls.mu.Unlock()
	ls.stopped = true
	for _, cancel := range ls.cancels {
		cancel(ls.Stopped)
	}
}
