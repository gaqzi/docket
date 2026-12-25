package server

import (
	"context"
	"sync"
)

// background owns the work that Close has to end and wait for: what outlives
// the request that asked for it, and the bd and rex runs of requests. Close
// ends the bd runs; it waits for the rex runs and does not end them. It is safe
// for concurrent use.
type background struct {
	running sync.WaitGroup

	mu     sync.Mutex
	closed bool
	// cancels holds the cancel of each piece of work still running.
	cancels map[uint64]context.CancelFunc
	started uint64
}

func newBackground() *background {
	return &background{cancels: map[uint64]context.CancelFunc{}}
}

// start runs work on its own goroutine, on a context that keeps the values of
// ctx and that only Close cancels. After Close it does nothing. It reports
// whether it started the work.
func (b *background) start(ctx context.Context, work func(context.Context)) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return false
	}
	ctx, id := b.register(context.WithoutCancel(ctx))
	b.running.Go(func() {
		defer b.end(id)
		work(ctx)
	})
	return true
}

// join takes on a piece of work that the caller runs itself. It returns a
// context that ends when ctx does or at Close, and done, which the caller calls
// once the work has returned: Close waits for that. A caller whose work is to
// outlive ctx passes context.WithoutCancel(ctx). After Close, ok is false and
// there is nothing to call.
func (b *background) join(ctx context.Context) (joined context.Context, done func(), ok bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return nil, nil, false
	}
	joined, id := b.register(ctx)
	b.running.Add(1)
	return joined, func() {
		defer b.running.Done()
		b.end(id)
	}, true
}

// register returns a context that ends when ctx does or at Close, and the id
// that end releases it by, for a caller that holds b.mu.
func (b *background) register(ctx context.Context) (context.Context, uint64) {
	ctx, cancel := context.WithCancel(ctx)
	id := b.started
	b.started++
	b.cancels[id] = cancel
	return ctx, id
}

// end releases the context of a piece of work that has returned.
func (b *background) end(id uint64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.cancels[id]()
	delete(b.cancels, id)
}

// Close cancels all running work and returns once it has returned.
func (b *background) Close() {
	b.cancelAll()
	// Waited for without the lock, which work that is ending takes.
	b.running.Wait()
}

// cancelAll cancels all running work and keeps more from starting.
func (b *background) cancelAll() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.closed = true
	for _, cancel := range b.cancels {
		cancel()
	}
}
