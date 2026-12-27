// Package review holds what a review of a report may say became of it.
package review

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var beadID = regexp.MustCompile(`^[a-z]+-[a-z0-9]+(\.[0-9]+)*$`)

// Check refuses an outcome that is neither a bead id nor dropped: why.
func Check(outcome string) error {
	if why, ok := strings.CutPrefix(outcome, "dropped:"); ok {
		if strings.TrimSpace(why) == "" {
			return errors.New("dropped needs a why")
		}
		return nil
	}
	if !beadID.MatchString(outcome) {
		return fmt.Errorf("an outcome is a bead id or dropped: why, got %q", outcome)
	}
	return nil
}

// Parse reads the content of a report's "reviewed" file. It returns the bead the
// report went into, blank for a dropped one, and false while the content is no
// outcome Check takes.
func Parse(content string) (bead string, reviewed bool) {
	outcome := strings.TrimRight(content, "\n")
	if Check(outcome) != nil {
		return "", false
	}
	if strings.HasPrefix(outcome, "dropped:") {
		return "", true
	}
	return outcome, true
}
