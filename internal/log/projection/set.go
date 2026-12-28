package projection

import (
	"slices"

	"docket/internal/log"
)

// Set tells each of its projections the lines it asked for, and holds the seq
// each has come to. It is not safe for concurrent use.
type Set struct {
	// before may refuse a line or fill it in, ahead of every plan.
	before func(log.Line) (log.Line, error)
	told   []*told
	seq    int
}

// told is a projection with the seq of the last line that changed it.
type told struct {
	Projection

	seq int
}

// New returns a Set of the projections, told in the order given. before gets
// each line ahead of the plans: it returns the line they are to get, or a
// refusal.
func New(before func(log.Line) (log.Line, error), projections ...Projection) *Set {
	s := &Set{before: before}
	for _, p := range projections {
		s.told = append(s.told, &told{Projection: p})
	}
	return s
}

// Check reports the error Apply would give the line, changing nothing. Unlike
// Apply it hands on the line's time and session as they are.
func (s *Set) Check(l log.Line) error {
	_, err := s.plan(l)
	return err
}

// Apply tells the line to each projection that has not taken it yet, or returns
// an error and changes nothing: that of before, else that of the first plan in
// the order of the list to refuse, else a *log.RefusalError for a kind nobody
// takes. Seq is the line's when the first change runs.
func (s *Set) Apply(l log.Line) error {
	// As the time reads back from a file, without the clock's own reading.
	l.At = l.At.UTC().Round(0)
	// As the session reads back from a file, one U+FFFD for each invalid byte.
	l.Session = string([]rune(l.Session))
	changes, err := s.plan(l)
	if err != nil {
		return err
	}
	s.seq = l.Seq
	for _, change := range changes {
		change()
	}
	return nil
}

// plan checks the line and returns what it changes. A line not logged yet, whose
// seq is 0, is new to every projection.
func (s *Set) plan(l log.Line) ([]func(), error) {
	l, err := s.before(l)
	if err != nil {
		return nil, err
	}
	var changes []func()
	known := false
	for _, t := range s.told {
		planned, takes := t.Takes[l.Action]
		known = known || takes
		if !takes {
			planned = t.Every
		}
		if planned == nil || l.Seq != 0 && l.Seq <= t.seq {
			continue
		}
		change, err := planned(l)
		if err != nil {
			return nil, err
		}
		if change != nil {
			changes = append(changes, func() { t.seq = l.Seq; change() })
		}
	}
	if !known {
		return nil, log.Refuse(log.Invalid, "unknown action %q", l.Action)
	}
	return changes, nil
}

// Seq returns the seq of the last line applied, 0 before any.
func (s *Set) Seq() int {
	return s.seq
}

// Projections returns the projections in the order they are told. The slice is
// the caller's; what each Holds points to is shared with the Set.
func (s *Set) Projections() []Projection {
	projections := make([]Projection, len(s.told))
	for i, t := range s.told {
		projections[i] = t.Projection
	}
	return projections
}

// SeqOf returns the seq of the last line that changed the projection of the
// name, 0 before any and for a name the Set does not hold.
func (s *Set) SeqOf(name string) int {
	if i := s.index(name); i >= 0 {
		return s.told[i].seq
	}
	return 0
}

// SetSeqOf says that the projection of the name has taken the lines up to seq,
// as one read from its file has. It does nothing for a name the Set does not
// hold.
func (s *Set) SetSeqOf(name string, seq int) {
	if i := s.index(name); i >= 0 {
		s.told[i].seq = seq
	}
}

// index returns where the first projection of the name is told, -1 for none.
func (s *Set) index(name string) int {
	return slices.IndexFunc(s.told, func(t *told) bool { return t.Name == name })
}
