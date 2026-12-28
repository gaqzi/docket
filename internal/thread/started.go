package thread

import (
	"fmt"
	"slices"

	"docket/internal/log"
	"docket/internal/logline"
)

// planLogStarted takes a log.started line, which holds the last thread id given.
func (k *keptThreads) planLogStarted(l log.Line) (func(), error) {
	last, err := logline.LastGiven(l, "c", func(d log.Started) string { return d.Thread })
	if err != nil {
		return nil, err
	}
	return func() { k.LastID = last }, nil
}

// NextIDs returns the ids the next n threads get.
func (k *keptThreads) NextIDs(n int) []string {
	ids := make([]string, n)
	for i := range ids {
		ids[i] = fmt.Sprintf("c%d", k.LastID+i+1)
	}
	return ids
}

// Given reports whether id is a thread id that has been given, whether or not the
// state holds the thread.
func (k *keptThreads) Given(id string) bool {
	number, ok := logline.Number("c", id)
	return ok && number <= k.LastID
}

// Number returns the asks of the session's call as they are to be logged, under
// the next thread ids, each follow-up with the quote its line holds. It refuses
// one that follows a thread the session cannot name.
func (t *Threads) Number(session string, asks []logline.Ask) ([]logline.Ask, error) {
	ids := t.NextIDs(len(asks))
	numbered := slices.Clone(asks)
	for i, a := range asks {
		numbered[i].ID = ids[i]
		if a.Follows == "" {
			continue
		}
		quoted, err := t.FinalQuote(session, a.Follows)
		if err != nil {
			return nil, fmt.Errorf("cannot follow thread %s for session %s: %w", a.Follows, session, err)
		}
		numbered[i].Quoted = quoted
	}
	return numbered, nil
}
