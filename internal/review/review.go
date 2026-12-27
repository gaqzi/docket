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
