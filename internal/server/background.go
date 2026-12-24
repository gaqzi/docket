package server

import (
	"context"
	"sync"
)

// background owns the work the server does outside its requests: it can end
// that work and wait for it. It is safe for concurrent use.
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
// ctx and that only Close cancels. After Close it does nothing.
func (b *background) start(ctx context.Context, work func(context.Context)) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return
	}
	ctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	id := b.started
	b.started++
	b.cancels[id] = cancel
	b.running.Go(func() {
		defer b.end(id)
		work(ctx)
	})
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
