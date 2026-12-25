// Package gone decides which sessions flagged as idle docket ends because their
// process is gone.
package gone

import "maps"

// Sessions returns, in the order of flagged, the flagged sessions that are not
// held and were missed by the scan before, and the sessions missed as of this
// scan, those returned as gone included. A scan that could not tell ends none
// and returns missed as it was.
func Sessions(flagged []string, held map[string]bool, told bool, missed map[string]bool) (ended []string, stillMissed map[string]bool) {
	if !told {
		return nil, maps.Clone(missed)
	}
	stillMissed = map[string]bool{}
	for _, session := range flagged {
		if held[session] {
			continue
		}
		if missed[session] {
			ended = append(ended, session)
		}
		stillMissed[session] = true
	}
	return ended, stillMissed
}
