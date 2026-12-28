package backlog

import (
	"fmt"
	"strconv"
)

// highestPriority and lowestPriority bound the priorities bd knows.
const (
	highestPriority = 0
	lowestPriority  = 4
)

// ReadPriority reads a priority the owner sets from its text. violation says why
// the text is none, and is blank when it is one.
func ReadPriority(text string) (priority int, violation string) {
	priority, err := strconv.Atoi(text)
	if err != nil || priority < highestPriority || priority > lowestPriority {
		return 0, fmt.Sprintf("priority must be %d to %d", highestPriority, lowestPriority)
	}
	return priority, ""
}
