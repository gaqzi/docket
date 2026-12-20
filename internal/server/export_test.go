package server

import "time"

// ResolvedBdTimeout is the limit a server built with Options.BdTimeout of d
// puts on each bd run.
func ResolvedBdTimeout(d time.Duration) time.Duration {
	return newPrefixBook("", d).timeout
}
