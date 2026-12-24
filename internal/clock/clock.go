// Package clock reads the system clock and measures elapsed time, so that code
// under test can be handed both instead.
package clock

import "time"

var epoch = time.Now()

// Mark is a point to measure elapsed time from, as given by Start. It holds the
// monotonic time from a fixed point of this process's life, so it means nothing
// to another process. The zero Mark is not a point Start gave.
type Mark time.Duration

// System is the real clock, for code that takes its clock as a value. Its zero
// value is ready to use.
type System struct{}

// Now returns the current instant in UTC.
func (System) Now() time.Time {
	return time.Now().UTC()
}

// Start returns a mark of the current instant.
func (System) Start() Mark {
	return Mark(time.Since(epoch))
}

// Since returns the time elapsed since Start gave m.
func (System) Since(m Mark) time.Duration {
	return time.Since(epoch) - time.Duration(m)
}
