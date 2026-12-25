package board

import (
	"strconv"
	"strings"

	"docket/internal/log"
)

// planLogStarted is planAction for a log.started line, which sets the numbers
// the next ids go on from and keeps the project folders it lists.
func (s *State) planLogStarted(l log.Line) (func(), error) {
	var d log.Started
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	var card, batch, report int
	for _, last := range []struct {
		prefix, id string
		number     *int
	}{{"c", d.Card, &card}, {"b", d.Batch, &batch}, {"r", d.Report, &report}} {
		if last.id == "" {
			continue
		}
		number, ok := idNumber(last.prefix, last.id)
		if !ok {
			return nil, refuse(Invalid, "data of %s has %q for a %s id", l.Action, last.id, last.prefix)
		}
		*last.number = number
	}
	return func() {
		s.lastCard, s.lastBatch, s.lastReport = card, batch, report
		s.listedProjects = d.Projects
	}, nil
}

// notHeld is the refusal for a card the board does not hold: one whose number
// was given before is gone, any other is unknown.
func (s *State) notHeld(id string) error {
	if number, ok := idNumber("c", id); ok && number <= s.lastCard {
		return refuse(Conflict, "thread %s was already sent or withdrawn", id)
	}
	return refuse(NotFound, "unknown thread %s", id)
}

// idNumber returns the number of an id with the prefix, as 12 of "c12", and
// whether id is one.
func idNumber(prefix, id string) (int, bool) {
	digits, found := strings.CutPrefix(id, prefix)
	number, err := strconv.Atoi(digits)
	return number, found && err == nil && number > 0 && digits == strconv.Itoa(number)
}
