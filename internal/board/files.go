package board

import (
	"errors"

	"docket/internal/log/projection"
)

// Set returns the Set of the state's projections, for what reads and saves their
// state files. A line is applied by State.Apply alone.
func (s *State) Set() *projection.Set { return s.told }

// Load returns the state the texts of the state files hold, to which the lines
// after them are to be applied. It returns nil when one of them cannot be used.
// What is taken for that, and when it fails, is told at projection.Set.Load.
func Load(texts map[string][]byte, from, last int) (state *State, damaged []string, err error) {
	s := New()
	usable, damaged, err := s.told.Load(texts, from, last)
	if !usable {
		return nil, damaged, err
	}
	return s, nil, nil
}

// CheckSame fails unless other holds the same as s, the cards included, and has
// come to the same seq. The error names the state files that differ and no value,
// as one is the key that signs notifications.
func (s *State) CheckSame(other *State) error {
	if err := s.told.CheckSame(other.told); err != nil {
		return err
	}
	if s.Seq() != other.Seq() {
		return errors.New("the state files would lose or change something no state file holds")
	}
	return nil
}
