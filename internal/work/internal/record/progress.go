package record

import (
	"strconv"
	"strings"
	"time"
)

// Progress is how far a feature has come, as the progress group of its record
// says. Worked, Waited and StoryTimes are whole seconds.
type Progress struct {
	Stories     int
	StoriesDone int
	// LastStep is empty when the record has no "last step" line.
	LastStep string
	Started  time.Time
	TimedTo  time.Time
	Worked   int
	Waited   int
	// StoryTimes holds the time each finished story took, in the order they
	// finished; nil when the record has no "story times" line.
	StoryTimes []int
}

// secondUTC is the only form of a time in the progress group.
const secondUTC = "2006-01-02T15:04:05Z"

// progressOf reads the progress group from a record's values by key. It
// returns nil for a group that lacks a line other than "last step" and "story
// times", or has a value that breaks the contract.
func progressOf(values map[string]string) *Progress {
	stories, storiesOK := wholeNumber(values["stories"])
	done, doneOK := wholeNumber(values["stories done"])
	worked, workedOK := wholeNumber(values["worked"])
	waited, waitedOK := wholeNumber(values["waited"])
	started, startedOK := utcSecond(values["started"])
	timedTo, timedToOK := utcSecond(values["timed to"])
	line, timed := values["story times"]
	storyTimes, storyTimesOK := wholeNumbers(line)
	if !storiesOK || !doneOK || !workedOK || !waitedOK || !startedOK || !timedToOK ||
		timed && !storyTimesOK || stories < 1 || done > stories {
		return nil
	}
	return &Progress{
		Stories: stories, StoriesDone: done, LastStep: values["last step"],
		Started: started, TimedTo: timedTo, Worked: worked, Waited: waited,
		StoryTimes: storyTimes,
	}
}

// wholeNumber reads a number of 0 or more, and says whether value is one.
func wholeNumber(value string) (int, bool) {
	n, err := strconv.Atoi(value)
	return n, err == nil && n >= 0
}

// wholeNumbers reads numbers of 0 or more with one space between two, and says
// whether value is such a list. The list is nil when it is not.
func wholeNumbers(value string) ([]int, bool) {
	var numbers []int
	for field := range strings.SplitSeq(value, " ") {
		n, ok := wholeNumber(field)
		if !ok {
			return nil, false
		}
		numbers = append(numbers, n)
	}
	return numbers, true
}

// utcSecond reads a time in the secondUTC form, and says whether value is one.
// time.Parse alone also takes a fraction of a second.
func utcSecond(value string) (time.Time, bool) {
	t, err := time.Parse(secondUTC, value)
	return t, err == nil && t.Format(secondUTC) == value
}
