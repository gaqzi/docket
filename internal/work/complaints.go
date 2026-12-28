package work

import (
	"crypto/sha256"
	"fmt"
	"strconv"
	"strings"

	"docket/internal/errout"
)

// Complaints are what there is to say of the records that cannot be read, each
// said once. The zero value has said nothing. It is not safe for concurrent use.
type Complaints struct {
	// reported holds each record line, and each record's set of missing
	// progress keys, already reported.
	reported map[[sha256.Size]byte]bool
}

// Counts are how many of the lines of one call to Complaints.New are of each
// kind.
type Counts struct {
	NoColon            int
	UnreadableProgress int
	IncompleteProgress int
}

// New returns the stderr lines of the records of located that it has not
// returned before, and takes them as said from then on: each record line with no
// colon, then each progress value that cannot be read, then each progress group
// that lacks a required line, each kind in the order of located.
func (c *Complaints) New(located []Located) (lines []string, counts Counts) {
	noColon := c.newLineReports(located, func(l Located) []Line { return l.NoColon }, "has no colon")
	unreadable := c.newLineReports(located, func(l Located) []Line { return l.UnreadableProgress }, "has a progress value docket cannot read")
	incomplete := c.newIncomplete(located)
	counts = Counts{NoColon: len(noColon), UnreadableProgress: len(unreadable), IncompleteProgress: len(incomplete)}
	return append(append(noColon, unreadable...), incomplete...), counts
}

// newIncomplete returns one stderr line for each record progress group that
// lacks a required line, unless that record was already reported as lacking the
// same lines.
func (c *Complaints) newIncomplete(located []Located) []string {
	var reports []string
	for _, l := range located {
		if len(l.MissingProgress) == 0 || !c.first(missingKey(l.Path, l.MissingProgress)) {
			continue
		}
		reports = append(reports, incompleteProgressLine(l.Path, l.MissingProgress))
	}
	return reports
}

// incompleteProgressLine is the stderr line for the record at path whose
// progress group lacks the keys of missing.
func incompleteProgressLine(path string, missing []string) string {
	quoted := make([]string, len(missing))
	for i, key := range missing {
		quoted[i] = strconv.Quote(key)
	}
	return fmt.Sprintf("work-status record %s has an incomplete progress group, missing %s\n",
		errout.OneLine(path), strings.Join(quoted, ", "))
}

// newLineReports returns one stderr line, saying complaint, for each record
// line that linesOf picks and that was not reported before.
func (c *Complaints) newLineReports(located []Located, linesOf func(Located) []Line, complaint string) []string {
	var reports []string
	for _, l := range located {
		for _, line := range linesOf(l) {
			if !c.first(lineKey(l.Path, line)) {
				continue
			}
			reports = append(reports, fmt.Sprintf("work-status record %s line %d %s: %q\n",
				errout.OneLine(l.Path), line.Number, complaint, line.Text))
		}
	}
	return reports
}

// first reports whether the key was not reported before, and takes it as
// reported from then on.
func (c *Complaints) first(key [sha256.Size]byte) bool {
	if c.reported[key] {
		return false
	}
	if c.reported == nil {
		c.reported = map[[sha256.Size]byte]bool{}
	}
	c.reported[key] = true
	return true
}

// lineKey is a fixed-size identity for a record line: the path's length and the
// line number frame the fields, so no two lines share a key.
func lineKey(path string, line Line) [sha256.Size]byte {
	return sha256.Sum256([]byte(fmt.Sprintf("%d:%s\x00%d\x00%s", len(path), path, line.Number, line.Text)))
}

// missingKey is a fixed-size identity for a record's set of missing progress
// keys: the path's length frames the path, and "missing" stands where lineKey
// has a line number, so it matches no line's key.
func missingKey(path string, missing []string) [sha256.Size]byte {
	return sha256.Sum256([]byte(fmt.Sprintf("%d:%s\x00missing\x00%s", len(path), path, strings.Join(missing, ","))))
}
