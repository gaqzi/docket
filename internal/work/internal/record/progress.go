package record

import (
	"strconv"
	"time"
)

// Progress is how far a feature has come, as the progress group of its record
// says. Worked and Waited are whole seconds.
type Progress struct {
	Stories     int
	StoriesDone int
	// LastStep is empty when the record has no "last step" line.
	LastStep string
	Started  time.Time
	TimedTo  time.Time
	Worked   int
	Waited   int
}

// secondUTC is the only form of a time in the progress group.
const secondUTC = "2006-01-02T15:04:05Z"

// progressOf reads the progress group from a record's values by key. It
// returns nil for a group that lacks a line other than "last step", or has a
// value that breaks the contract.
func progressOf(values map[string]string) *Progress {
	stories, storiesOK := wholeNumber(values["stories"])
	done, doneOK := wholeNumber(values["stories done"])
	worked, workedOK := wholeNumber(values["worked"])
	waited, waitedOK := wholeNumber(values["waited"])
	started, startedOK := utcSecond(values["started"])
	timedTo, timedToOK := utcSecond(values["timed to"])
	if !storiesOK || !doneOK || !workedOK || !waitedOK || !startedOK || !timedToOK ||
		stories < 1 || done > stories {
		return nil
	}
	return &Progress{
		Stories: stories, StoriesDone: done, LastStep: values["last step"],
		Started: started, TimedTo: timedTo, Worked: worked, Waited: waited,
	}
}

// wholeNumber reads a number of 0 or more, and says whether value is one.
func wholeNumber(value string) (int, bool) {
	n, err := strconv.Atoi(value)
	return n, err == nil && n >= 0
}

// utcSecond reads a time in the secondUTC form, and says whether value is one.
// time.Parse alone also takes a fraction of a second.
func utcSecond(value string) (time.Time, bool) {
	t, err := time.Parse(secondUTC, value)
	return t, err == nil && t.Format(secondUTC) == value
}
