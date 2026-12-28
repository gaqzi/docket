package projection

import "docket/internal/log"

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

// added returns the names of the state files that a docket from before them left
// out beside the others.
func (s *Set) added() []string {
	var names []string
	for _, t := range s.told {
		if t.Added && t.Name != "" {
			names = append(names, t.Name)
		}
	}
	return names
}
