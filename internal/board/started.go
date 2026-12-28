package board

import (
	"docket/internal/log"
	"docket/internal/logline"
)

// planLogStarted takes a log.started line, which holds the last card id given and
// the project folders docket knew.
func (s *sessions) planLogStarted(l log.Line) (func(), error) {
	last, err := logline.LastGiven(l, "c", func(d log.Started) string { return d.Card })
	if err != nil {
		return nil, err
	}
	var d log.Started
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	return func() {
		s.LastCard = last
		for _, dir := range d.Projects {
			s.addFolder(dir)
		}
	}, nil
}

// notHeld is the refusal for a card the board does not hold: one whose number
// was given before is gone, any other is unknown.
func (s *State) notHeld(id string) error {
	if number, ok := logline.Number("c", id); ok && number <= s.LastCard {
		return log.Refuse(log.Conflict, "thread %s was already sent or withdrawn", id)
	}
	return log.Refuse(log.NotFound, "unknown thread %s", id)
}

// Given reports whether id is a card id that has been given, whether or not the
// state holds the card.
func (s *State) Given(id string) bool {
	number, ok := logline.Number("c", id)
	return ok && number <= s.LastCard
}
