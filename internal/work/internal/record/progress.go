package record

import (
	"cmp"
	"slices"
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

// requiredProgressKeys are the keys a progress group has to have, in the
// contract's order; optionalProgressKeys are the others of the group.
var (
	requiredProgressKeys = []string{"stories", "stories done", "started", "timed to", "worked", "waited"}
	optionalProgressKeys = []string{"last step", "story times"}
)

// progressOf reads the progress group from a record's values by key; written
// holds the line each value stands on. It returns a nil group for one that lacks
// a line other than "last step" and "story times", or has a value that breaks
// the contract, and returns the lines of such values in file order.
func progressOf(values map[string]string, written map[string]Line) (*Progress, []Line) {
	stories, storiesOK := wholeNumber(values["stories"])
	storiesOK = storiesOK && stories >= 1
	done, doneOK := wholeNumber(values["stories done"])
	doneOK = doneOK && (!storiesOK || done <= stories)
	worked, workedOK := wholeNumber(values["worked"])
	waited, waitedOK := wholeNumber(values["waited"])
	started, startedOK := utcSecond(values["started"])
	timedTo, timedToOK := utcSecond(values["timed to"])
	times, timed := values["story times"]
	storyTimes, storyTimesOK := wholeNumbers(times)
	readable := map[string]bool{
		"stories": storiesOK, "stories done": doneOK, "worked": workedOK, "waited": waitedOK,
		"started": startedOK, "timed to": timedToOK, "story times": !timed || storyTimesOK,
	}
	complete := true
	var unreadable []Line
	for key, ok := range readable {
		if ok {
			continue
		}
		complete = false
		if line, present := written[key]; present {
			unreadable = append(unreadable, line)
		}
	}
	if !complete {
		slices.SortFunc(unreadable, func(a, b Line) int { return cmp.Compare(a.Number, b.Number) })
		return nil, unreadable
	}
	return &Progress{
		Stories: stories, StoriesDone: done, LastStep: values["last step"],
		Started: started, TimedTo: timedTo, Worked: worked, Waited: waited,
		StoryTimes: storyTimes,
	}, nil
}

// missingProgress returns the required keys of the progress group that stand on
// no line of written, in the contract's order. It returns nil for a whole group,
// and for a record with no line of the group.
func missingProgress(written map[string]Line) []string {
	present := func(key string) bool {
		_, ok := written[key]
		return ok
	}
	if !slices.ContainsFunc(slices.Concat(requiredProgressKeys, optionalProgressKeys), present) {
		return nil
	}
	var missing []string
	for _, key := range requiredProgressKeys {
		if !present(key) {
			missing = append(missing, key)
		}
	}
	return missing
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
