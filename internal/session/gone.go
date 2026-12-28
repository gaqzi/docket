package session

import "docket/internal/session/internal/gone"

// Gone returns, in the order of flagged, the sessions flagged as idle that
// docket ends as their process is gone, and the sessions missed as of this scan
// of the session files. held are the sessions a running process holds, told says
// whether the scan could tell, and missed is what the scan before returned.
func Gone(flagged []string, held map[string]bool, told bool, missed map[string]bool) (ended []string, stillMissed map[string]bool) {
	return gone.Sessions(flagged, held, told, missed)
}
