package report

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"docket/internal/log"
	"docket/internal/logline"
)

// Beads returns each bead of the reports once, sorted.
func Beads(byReport map[string]string) []string {
	return slices.Compact(slices.Sorted(maps.Values(byReport)))
}

// Recovered returns what to log of the older reports, those reviewed before
// docket kept reports in beads, by id: older holds the bead of each, filed the
// line that filed it, where a log file kept holds one, and closed the beads that
// are closed. It leaves out those in a closed bead and those whose reviewed file
// is an attachment.
func Recovered(older map[string]string, filed map[string]log.Line, closed map[string]bool) ([]logline.ReportRecovered, error) {
	var out []logline.ReportRecovered
	for _, id := range slices.Sorted(maps.Keys(older)) {
		if closed[older[id]] {
			continue
		}
		recovered := logline.ReportRecovered{ID: id, Bead: older[id]}
		if line, found := filed[id]; found {
			var d logline.Filed
			if err := json.Unmarshal(line.Data, &d); err != nil {
				return nil, fmt.Errorf("the line of report %s: %w", id, err)
			}
			if HidesReview(d.Attachments) {
				continue
			}
			recovered.At, recovered.Text, recovered.Files = &line.At, d.Text, d.Attachments
		}
		out = append(out, recovered)
	}
	return out, nil
}
