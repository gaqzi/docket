package things

import (
	"errors"

	"docket/internal/log/projection"
)

// Set returns the Set of the state's projections, for what reads and saves their
// state files and what asks whether a line would be refused. A line is applied by
// State.Apply alone.
func (s *State) Set() *projection.Set { return s.told }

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
