package board

import (
	"fmt"

	"docket/internal/board/internal/cardtext"
	"docket/internal/log"
	"docket/internal/richtext"
)

// NewFileLines returns the lines a new file starts with after its first: the
// signing key and each device notifications are on for, in the order they were
// turned on. They carry no change id and no session. It returns nil when there
// is neither.
func (s *State) NewFileLines() []log.Entry {
	var entries []log.Entry
	if s.notifications.Key != "" {
		entries = append(entries, log.Entry{Action: ActionKeys, Data: SigningKey{Private: s.notifications.Key}})
	}
	for _, d := range s.notifications.Devices {
		entries = append(entries, log.Entry{Action: ActionNotifyOn, Data: TurnedOn{Device: d}})
	}
	return entries
}

// Restart returns the state a start on a file builds: the rows of apply applied
// to an empty state, those of repeats remembered, then the lines applied. It
// renders no markdown, so it is for asking and not for showing. It fails on a
// row or line that is refused, naming the file and seq of a row and the seq of
// a line.
func Restart(apply, repeats []log.Row, lines []log.Line) (*State, error) {
	s := New()
	s.texts = cardtext.New(func(string) []richtext.Block { return nil })
	for _, r := range apply {
		if err := s.Apply(r.Line); err != nil {
			return nil, fmt.Errorf("cannot apply seq %d of %q: %w", r.Seq, r.File, err)
		}
	}
	for _, r := range repeats {
		if err := s.Remember(r.Line); err != nil {
			return nil, fmt.Errorf("cannot remember seq %d of %q: %w", r.Seq, r.File, err)
		}
	}
	for _, line := range lines {
		if err := s.Apply(line); err != nil {
			return nil, fmt.Errorf("cannot apply seq %d: %w", line.Seq, err)
		}
	}
	return s, nil
}

// IsEmpty reports whether every card is sent or withdrawn. A parked card and an
// answered one not sent are neither.
func (s *State) IsEmpty() bool {
	for _, e := range s.cards {
		if e.outstanding() {
			return false
		}
	}
	return true
}
