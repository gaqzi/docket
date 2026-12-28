package board

import (
	"fmt"

	"docket/internal/log"
	"docket/internal/logline"
)

// planLogStarted takes a log.started line, which holds the last card id given.
func (k *keptThreads) planLogStarted(l log.Line) (func(), error) {
	last, err := logline.LastGiven(l, "c", func(d log.Started) string { return d.Card })
	if err != nil {
		return nil, err
	}
	return func() { k.LastCard = last }, nil
}

// planLogStarted takes a log.started line, which holds the project folders docket
// knew.
func (s *sessions) planLogStarted(l log.Line) (func(), error) {
	var d log.Started
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	return func() {
		for _, dir := range d.Projects {
			s.addFolder(dir)
		}
	}, nil
}

// NextCardIDs returns the ids the next n cards get.
func (k *keptThreads) NextCardIDs(n int) []string {
	ids := make([]string, n)
	for i := range ids {
		ids[i] = fmt.Sprintf("c%d", k.LastCard+i+1)
	}
	return ids
}

// notHeld is the refusal for a card the board does not hold: one whose number
// was given before is gone, any other is unknown.
func (c *current) notHeld(id string) error {
	if c.given(id) {
		return log.Refuse(log.Conflict, "thread %s was already sent or withdrawn", id)
	}
	return log.Refuse(log.NotFound, "unknown thread %s", id)
}

// Given reports whether id is a card id that has been given, whether or not the
// state holds the card.
func (k *keptThreads) Given(id string) bool {
	number, ok := logline.Number("c", id)
	return ok && number <= k.LastCard
}
