// Package costlog is a round of logging what closed beads took: the order of its
// steps, with git, bd, the transcripts and docket's log handed in.
package costlog

import (
	"context"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"docket/internal/cost"
	"docket/internal/errout"
)

// Transcripts are a project's transcripts; cost.Transcripts is one.
type Transcripts interface {
	// Line reads what the bead took, as cost.Transcripts.Line does.
	Line(id string, changedAfter time.Time) (cost.Line, bool, []cost.Skipped, error)
}

// Round logs what each closed bead that is due took, in each project docket
// knows. Every field is set.
type Round struct {
	// Ended reports whether the round is to take no further step.
	Ended func(ctx context.Context) bool
	// Projects returns the folders of the projects docket knows.
	Projects func(ctx context.Context) []string
	// GitCommonDir returns what git prints of the common git folder of the
	// repository holding dir.
	GitCommonDir func(ctx context.Context, dir string) (string, error)
	// NotRepository reports whether an error of GitCommonDir says that the
	// folder is in no repository.
	NotRepository func(error) bool
	// Beads returns every bead of the project at root; none, without an error,
	// when it has no beads database.
	Beads func(ctx context.Context, root string) ([]cost.Bead, error)
	// Due returns the ids of the beads whose cost is to be logged now, in the
	// order to log them.
	Due func(root string, beads []cost.Bead) []string
	// Find attributes the transcripts of the project at root.
	Find func(root string, beads []cost.Bead) (Transcripts, error)
	// Record logs what a bead of the project at root took.
	Record func(ctx context.Context, root string, line cost.Line) error
	// Stderr is told why something was left out.
	Stderr io.Writer
}

// Run takes one round.
func (r Round) Run(ctx context.Context) {
	if r.Ended(ctx) {
		return
	}
	for _, root := range r.mainCheckouts(ctx, r.Projects(ctx)) {
		if r.Ended(ctx) {
			return
		}
		r.logProject(ctx, root)
	}
}

// mainCheckouts returns the main checkout of each of the projects, sorted and
// without repeats. A project whose main checkout cannot be told is left out.
func (r Round) mainCheckouts(ctx context.Context, projects []string) []string {
	var roots []string
	for _, dir := range projects {
		root, err := r.mainCheckout(ctx, dir)
		if err != nil {
			r.report(ctx, "cannot find the main checkout of %s: %s\n", errout.OneLine(dir), errout.OneLine(err.Error()))
			continue
		}
		roots = append(roots, root)
	}
	slices.Sort(roots)
	return slices.Compact(roots)
}

// mainCheckout is the main checkout of the git repository holding dir, or dir
// when it is in none.
func (r Round) mainCheckout(ctx context.Context, dir string) (string, error) {
	common, err := r.GitCommonDir(ctx, dir)
	if err != nil && r.NotRepository(err) {
		return dir, nil
	}
	if err != nil {
		return "", err
	}
	return filepath.Dir(strings.TrimSuffix(common, "\n")), nil
}

// report writes why the round left something out, unless the round has ended,
// which is why then.
func (r Round) report(ctx context.Context, format string, values ...any) {
	if r.Ended(ctx) {
		return
	}
	errout.Printf(r.Stderr, format, values...)
}

// logProject logs what each due bead of the project at root took, in the order
// they are due, and stops at the first that cannot be read or logged.
func (r Round) logProject(ctx context.Context, root string) {
	beads, err := r.Beads(ctx, root)
	if err != nil {
		r.report(ctx, "cannot read the beads of %s for their cost: %s\n", errout.OneLine(root), errout.OneLine(err.Error()))
		return
	}
	due := r.Due(root, beads)
	if len(due) == 0 || r.Ended(ctx) {
		return
	}
	found, err := r.Find(root, beads)
	if err != nil {
		r.report(ctx, "cannot find the transcripts of %s: %s\n", errout.OneLine(root), errout.OneLine(err.Error()))
		return
	}
	for _, id := range due {
		if r.Ended(ctx) {
			return
		}
		if err := r.logBead(ctx, found, root, id); err != nil {
			r.report(ctx, "cannot log the cost of bead %s of %s: %s\n", errout.OneLine(id), errout.OneLine(root), errout.OneLine(err.Error()))
			return
		}
	}
}

// logBead reads what the bead took and logs it. A bead with no transcript is
// logged nothing of.
func (r Round) logBead(ctx context.Context, found Transcripts, root, id string) error {
	line, ok, skipped, err := found.Line(id, time.Time{})
	if err != nil {
		return err
	}
	for _, f := range skipped {
		r.report(ctx, "passed over %d rows that are not JSON in %s\n", f.Rows, errout.OneLine(f.File))
	}
	if !ok {
		return nil
	}
	return r.Record(ctx, root, line)
}
