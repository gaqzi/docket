package thread

import (
	"fmt"
	"slices"
	"strings"

	"docket/internal/logline"
)

// Violation returns the text of the first missing part of the call, or "".
func Violation(posted logline.Posted) string {
	if posted.Source == "" || len(posted.Asks) == 0 {
		return "A call that opens threads needs a source and at least one thread, and each thread must ask the owner something: a question with options."
	}
	if posted.Briefing == "" {
		return "A call that opens threads needs a briefing: where the work stands and what waits on the answers."
	}
	if strings.TrimSpace(posted.Kind) == "" {
		return "A call that opens threads needs a kind: security, bug, review, story, or a short tag of your own."
	}
	for i, a := range posted.Asks {
		n := i + 1
		switch {
		case a.Question == "" || a.Recommendation == "":
			return fmt.Sprintf("Entry %d in asks: a thread must ask something, so it needs a question and a recommendation.", n)
		case len(a.Options) < 2 || len(a.Options) > 9:
			return fmt.Sprintf("Entry %d in asks: a thread needs two to nine options that could settle its question; put the one you suggest first, the same choice as its recommendation.", n)
		case a.Why == "":
			return fmt.Sprintf("Entry %d in asks: a thread needs a why, two or three lines on why the recommendation beats the others.", n)
		case len(a.Details) > 8:
			return fmt.Sprintf("Entry %d in asks: the thread has more than eight details.", n)
		case hasDetailForUnlistedOption(a.Details, a.Options):
			return fmt.Sprintf("Entry %d in asks: the thread has a detail for an option it does not list.", n)
		}
	}
	if posted.Project == "" {
		return "project is empty"
	}
	return ""
}

// hasDetailForUnlistedOption reports whether a detail names an option that
// equals none of options exactly.
func hasDetailForUnlistedOption(details []logline.Detail, options []string) bool {
	for _, d := range details {
		if d.Option != "" && !slices.Contains(options, d.Option) {
			return true
		}
	}
	return false
}
