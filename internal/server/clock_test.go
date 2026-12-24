package server_test

import (
	"sync"
	"time"

	"docket/internal/clock"
)

// pastScanAge is the shortest move of a testClock after which a scan is due
// again.
const pastScanAge = 3*time.Second + time.Nanosecond

// testClock is the clock of a test's server; its zero value is ready to use.
// Its time of day is the real time plus what the test has moved it, so it starts
// at the real time and only moves forward, except while hold fixes it at a time
// of the test's choosing, which can be earlier: the network compares a write
// deadline with the real clock, and a push service a token's expiry. Its elapsed time is
// only what the test has moved it, so a measured duration is exact. Handlers
// read it while the test moves it.
type testClock struct {
	mu    sync.Mutex
	moved time.Duration
	// slow is how far the next Since moves the clock before it measures.
	slow time.Duration
	// held, unless zero, is what Now answers.
	held time.Time
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.held.IsZero() {
		return c.held
	}
	return time.Now().UTC().Add(c.moved)
}

func (c *testClock) Start() clock.Mark {
	c.mu.Lock()
	defer c.mu.Unlock()
	return clock.Mark(c.moved)
}

func (c *testClock) Since(m clock.Mark) time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.moved += c.slow
	c.slow = 0
	return c.moved - time.Duration(m)
}

// advance moves the clock forward by d.
func (c *testClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.moved += d
}

// hold makes Now answer at until it is held at the zero time again.
func (c *testClock) hold(at time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.held = at
}

// slowNext makes what the server measures next take d: the next Since moves the
// clock by d before it measures.
func (c *testClock) slowNext(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.slow = d
}
