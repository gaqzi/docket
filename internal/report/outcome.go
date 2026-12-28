package report

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// ReviewedFile is the file in a report's folder that says it is reviewed.
const ReviewedFile = "reviewed"

// MaxReviewed is the most bytes of a reviewed file that are read, its newline
// included. CheckOutcome takes a "dropped: why" of any length, but `script/reports
// done` gets it as one command line argument, which Linux limits to 128 KiB with
// 4 KiB pages, so no outcome it records there comes near.
const MaxReviewed = 1 << 20

// HidesReview reports whether one of a report's attachments is named
// ReviewedFile: it then takes the place of the review, and the report counts as
// not reviewed.
func HidesReview(attachments []string) bool {
	return slices.Contains(attachments, ReviewedFile)
}

var beadID = regexp.MustCompile(`^[a-z]+-[a-z0-9]+(\.[0-9]+)*$`)

// CheckOutcome refuses an outcome that is neither a bead id nor dropped: why.
func CheckOutcome(outcome string) error {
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

// ParseOutcome reads the content of a report's "reviewed" file. It returns the bead the
// report went into, blank for a dropped one, and false while the content is no
// outcome CheckOutcome takes.
func ParseOutcome(content string) (bead string, reviewed bool) {
	outcome := strings.TrimRight(content, "\n")
	if CheckOutcome(outcome) != nil {
		return "", false
	}
	if strings.HasPrefix(outcome, "dropped:") {
		return "", true
	}
	return outcome, true
}
