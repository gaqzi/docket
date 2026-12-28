package board

import (
	"errors"
	"reflect"

	"docket/internal/log/projection"
)

// StateFiles returns each state file as the last line left it. Its text is to be
// taken before the next line.
func (s *State) StateFiles() []projection.File { return s.told.Files() }

// ProjectionSet returns the Set of the state's projections, for what saves their
// state files. A line is applied by State.Apply alone.
func (s *State) ProjectionSet() *projection.Set { return s.told }

// AddedFiles are the state files the first docket did not write. A docket from
// before one of them leaves it out beside the others.
var AddedFiles = []string{SchedulerFile, FeedFile}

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

// CheckSame fails unless other holds the same as s, the cards included. The error
// names the state files that differ and no value, as one is the key that signs
// notifications.
func (s *State) CheckSame(other *State) error {
	if err := s.told.CheckSame(other.told); err != nil {
		return err
	}
	// What follows from the rest, or how far each projection has come, may differ.
	want := *s
	want.told, want.texts = other.told, other.texts
	want.messageDocs, want.entryDocs = other.messageDocs, other.entryDocs
	if !reflect.DeepEqual(&want, other) || s.Seq() != other.Seq() {
		return errors.New("the state files would lose or change something no state file holds")
	}
	return nil
}
