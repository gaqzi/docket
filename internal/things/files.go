package things

import (
	"errors"

	"docket/internal/log/projection"
)

// Set returns the Set of the Things' projections, for what reads and saves their
// state files and what asks whether a line would be refused. A line is applied by
// Things.Apply alone.
func (t *Things) Set() *projection.Set { return t.told }

// CheckSame fails unless other holds the same as t, the cards included, and has
// come to the same seq. The error names the state files that differ and no value,
// as one is the key that signs notifications.
func (t *Things) CheckSame(other *Things) error {
	if err := t.told.CheckSame(other.told); err != nil {
		return err
	}
	if t.Seq() != other.Seq() {
		return errors.New("the state files would lose or change something no state file holds")
	}
	return nil
}
