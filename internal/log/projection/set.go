package projection

import (
	"slices"

	"docket/internal/log"
)

// Set tells each of its projections the lines it asked for, and holds the seq
// each has come to and the state files they are kept in. It is not safe for
// concurrent use.
type Set struct {
	// before may refuse a line or fill it in, ahead of every plan.
	before func(log.Line) (log.Line, error)
	told   []*told
	// files holds each state file once, in the order of the list. A projection in
	// none is here too, as the one part of a file with no name.
	files []*stateFile
	seq   int
}

// told is a projection with its file and the seq of the last line that changed it.
type told struct {
	Projection

	file *stateFile
	seq  int
}

// stateFile is a File with the projections that hold its parts.
type stateFile struct {
	File

	parts []*told
}

// seq returns how far the file has come: the highest seq of its parts.
func (f *stateFile) seq() int {
	seq := 0
	for _, t := range f.parts {
		seq = max(seq, t.seq)
	}
	return seq
}

// New returns a Set of the projections, told in the order given. before gets
// each line ahead of the plans: it returns the line they are to get, or a
// refusal. It panics when a part breaks the rules of Projection.In.
func New(before func(log.Line) (log.Line, error), projections ...Projection) *Set {
	s := &Set{before: before}
	for _, p := range projections {
		s.add(p)
	}
	return s
}

// add puts the projection last, in the file of the one before when both are
// parts of it. It panics on a part that breaks the rules of Projection.In.
func (s *Set) add(p Projection) {
	if p.In != nil {
		s.mustStandByItsFile(p)
		mustLeaveEmpty(p)
	}
	switch {
	case p.In == nil:
		s.files = append(s.files, &stateFile{File: ownFile(p)})
	case len(s.told) == 0 || s.told[len(s.told)-1].In != p.In:
		s.files = append(s.files, &stateFile{File: *p.In})
	}
	t := &told{Projection: p, file: s.files[len(s.files)-1]}
	t.file.parts = append(t.file.parts, t)
	s.told = append(s.told, t)
}

// mustStandByItsFile panics when the part's file has parts already and the last
// of them is not the last projection of the set.
func (s *Set) mustStandByItsFile(p Projection) {
	for _, t := range s.told {
		if t.In == p.In && s.told[len(s.told)-1].In != p.In {
			panic("invariant: the parts of a file stand next to each other in the list")
		}
	}
}

// mustLeaveEmpty panics when the part sets a field it has to leave empty.
func mustLeaveEmpty(p Projection) {
	switch {
	case p.Name != "":
		panic("invariant: a part of a file leaves Name empty")
	case p.Format != 0:
		panic("invariant: a part of a file leaves Format empty")
	case p.Added:
		panic("invariant: a part of a file leaves Added empty")
	case p.Older != nil:
		panic("invariant: a part of a file leaves Older empty")
	case p.Whole != nil:
		panic("invariant: a part of a file leaves Whole empty")
	case p.Holds != nil:
		panic("invariant: a part of a file leaves Holds empty")
	}
}

// ownFile is the file of a projection that is a part of none: it is read into
// and written from what the projection Holds.
func ownFile(p Projection) File {
	holds := func() any { return p.Holds }
	return File{Name: p.Name, Format: p.Format, Added: p.Added, Older: p.Older, Whole: p.Whole, Empty: holds, Join: holds, Deal: func(any) {}}
}

// Check reports the error Apply would give the line, changing nothing. Unlike
// Apply it hands on the line's time and session as they are.
func (s *Set) Check(l log.Line) error {
	_, err := s.plan(l)
	return err
}

// Apply tells the line to each projection whose file has not taken it yet, or
// returns an error and changes nothing: that of before, else that of the first
// plan in the order of the list to refuse, else a *log.RefusalError for a kind
// nobody takes. Seq is the line's when the first change runs.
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
		if planned == nil || l.Seq != 0 && l.Seq <= t.file.seq() {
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

// Open reports whether any projection still needs the current log file.
func (s *Set) Open() bool {
	return slices.ContainsFunc(s.told, func(t *told) bool { return t.Open != nil && t.Open() })
}

// Seq returns the seq of the last line applied, 0 before any.
func (s *Set) Seq() int {
	return s.seq
}

// added returns the names of the state files that a docket from before them left
// out beside the others.
func (s *Set) added() []string {
	var names []string
	for _, f := range s.files {
		if f.Added && f.Name != "" {
			names = append(names, f.Name)
		}
	}
	return names
}
