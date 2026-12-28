package session

import "time"

// What the board says of a running session's use of docket.
const (
	DocketOn      = "on"
	DocketOff     = "off"
	DocketUnknown = "unknown"
)

// unclaimedOff is how long after a session is first found running with no claim
// it is taken to run without docket.
const unclaimedOff = 30 * time.Second

// DocketUse is said, what the last claim for the session said. When said is "",
// as no claim was heard, it is off once the session has been found running for
// unclaimedOff, else unknown. running is how long ago it was first found
// running, zero for one not found.
func DocketUse(said string, running time.Duration) string {
	if said != "" {
		return said
	}
	if running >= unclaimedOff {
		return DocketOff
	}
	return DocketUnknown
}
