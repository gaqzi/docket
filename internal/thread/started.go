package thread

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

// NextCardIDs returns the ids the next n cards get.
func (k *keptThreads) NextCardIDs(n int) []string {
	ids := make([]string, n)
	for i := range ids {
		ids[i] = fmt.Sprintf("c%d", k.LastCard+i+1)
	}
	return ids
}

// Given reports whether id is a card id that has been given, whether or not the
// state holds the card.
func (k *keptThreads) Given(id string) bool {
	number, ok := logline.Number("c", id)
	return ok && number <= k.LastCard
}
