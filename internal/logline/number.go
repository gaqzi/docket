package logline

import (
	"strconv"
	"strings"

	"docket/internal/log"
)

// Number returns the number of an id with the prefix, as 12 of "c12", and
// whether id is one.
func Number(prefix, id string) (int, bool) {
	digits, found := strings.CutPrefix(id, prefix)
	number, err := strconv.Atoi(digits)
	return number, found && err == nil && number > 0 && digits == strconv.Itoa(number)
}

// LastGiven takes a log.started line, which holds the last id given in the files
// before it, and returns the number of the one that pick returns, 0 when the
// line names none.
func LastGiven(l log.Line, prefix string, pick func(log.Started) string) (int, error) {
	var d log.Started
	if err := Read(l, &d); err != nil {
		return 0, err
	}
	id := pick(d)
	if id == "" {
		return 0, nil
	}
	number, ok := Number(prefix, id)
	if !ok {
		return 0, log.Refuse(log.Invalid, "data of %s has %q for a %s id", l.Action, id, prefix)
	}
	return number, nil
}
