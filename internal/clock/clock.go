// Package clock reads the system clock, so that code under test can be handed
// the time instead.
package clock

import "time"

// Now returns the current instant in UTC.
func Now() time.Time {
	return time.Now().UTC()
}
