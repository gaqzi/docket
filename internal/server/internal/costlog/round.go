// Package costlog is a round of logging what closed beads, sessions and agents
// took: the order of its steps, with git, bd, the transcripts and docket's log handed in.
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

// Counted is a bead a round has read the transcripts of.
type Counted struct {
	Bead cost.Bead
	// ParentTitle is the title of the bead's parent, "" when it has none.
	ParentTitle string
	// Line is what the bead took, nil when it has no transcript.
	Line *cost.Line
}

// Round logs what each closed bead that is due took, and what each session and
// agent took that changed, in each project docket knows. Every field is set.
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
	// ProjectsDir returns why no transcripts of any project can be read, nil
	// when they can.
	ProjectsDir func() error
	// Folder returns why the project at root has no folder of transcripts, nil
	// when it has one.
	Folder func(root string) error
	// Find attributes the transcripts of the project at root.
	Find func(root string, beads []cost.Bead) (Transcripts, error)
	// Record logs what a bead of the project at root took, or that it has no
	// transcript.
	Record func(ctx context.Context, root string, counted Counted) error
	// Changed reads the transcripts of the project at root that are due, as
	// cost.Changed does.
	Changed func(ctx context.Context, root string, beads []cost.Bead) (cost.Changes, error)
	// Keep logs what the transcripts of the project at root did, all at once.
	Keep func(ctx context.Context, root string, transcripts []cost.Transcript) error
	// Stderr is told why something was left out.
	Stderr io.Writer
}

// Run takes one round. When no transcripts at all can be read it says so and
// looks at no project.
func (r Round) Run(ctx context.Context) {
	if r.Ended(ctx) {
		return
	}
	if err := r.ProjectsDir(); err != nil {
		r.report(ctx, "cannot read any transcripts: %s\n", errout.OneLine(err.Error()))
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

// logProject logs what the beads of the project at root took, and then its
// transcripts. It logs neither for a project without a folder of them: where
// docket looks may be wrong, and a bead logged with none is not looked for
// again. It says so only while a bead is due, as a project may never have had a
// session.
func (r Round) logProject(ctx context.Context, root string) {
	beads, err := r.Beads(ctx, root)
	if err != nil {
		r.report(ctx, "cannot read the beads of %s for their cost: %s\n", errout.OneLine(root), errout.OneLine(err.Error()))
		return
	}
	if err := r.Folder(root); err != nil {
		if len(r.Due(root, beads)) > 0 {
			r.report(ctx, "cannot find the transcripts of %s: %s\n", errout.OneLine(root), errout.OneLine(err.Error()))
		}
		return
	}
	r.logBeads(ctx, root, beads)
	r.logTranscripts(ctx, root, beads)
}

// logBeads logs what each due bead of the project at root took, in the order
// they are due. A bead whose transcripts cannot be read is left out; the first
// that cannot be logged ends it.
func (r Round) logBeads(ctx context.Context, root string, beads []cost.Bead) {
	due := r.Due(root, beads)
	if len(due) == 0 || r.Ended(ctx) {
		return
	}
	found, err := r.Find(root, beads)
	if err != nil {
		r.report(ctx, "cannot find the transcripts of %s: %s\n", errout.OneLine(root), errout.OneLine(err.Error()))
		return
	}
	byID := map[string]cost.Bead{}
	for _, bead := range beads {
		byID[bead.ID] = bead
	}
	for _, id := range due {
		if r.Ended(ctx) {
			return
		}
		line, ok, skipped, err := found.Line(id, time.Time{})
		if err != nil {
			r.reportBead(ctx, root, id, err)
			continue
		}
		r.reportSkipped(ctx, skipped)
		bead := byID[id]
		counted := Counted{Bead: bead, ParentTitle: byID[bead.Parent].Title}
		if ok {
			counted.Line = &line
		}
		if err := r.Record(ctx, root, counted); err != nil {
			r.reportBead(ctx, root, id, err)
			return
		}
	}
}

// logTranscripts logs what the transcripts of the project at root did that are
// due, unless the round ends while they are read.
func (r Round) logTranscripts(ctx context.Context, root string, beads []cost.Bead) {
	if r.Ended(ctx) {
		return
	}
	changes, err := r.Changed(ctx, root, beads)
	if err != nil {
		r.report(ctx, "cannot find the transcripts of %s: %s\n", errout.OneLine(root), errout.OneLine(err.Error()))
		return
	}
	for _, unread := range changes.Unread {
		r.report(ctx, "cannot log a transcript of %s: %s\n", errout.OneLine(root), errout.OneLine(unread.Error()))
	}
	r.reportSkipped(ctx, changes.Skipped)
	for _, f := range changes.Untimed {
		r.report(ctx, "passed over %d turns without a time in %s\n", f.Rows, errout.OneLine(f.File))
	}
	if len(changes.Transcripts) == 0 || r.Ended(ctx) {
		return
	}
	if err := r.Keep(ctx, root, changes.Transcripts); err != nil {
		r.report(ctx, "cannot log the transcripts of %s: %s\n", errout.OneLine(root), errout.OneLine(err.Error()))
	}
}

// reportSkipped writes how many rows of which files were passed over.
func (r Round) reportSkipped(ctx context.Context, skipped []cost.Skipped) {
	for _, f := range skipped {
		r.report(ctx, "passed over %d rows that are not JSON in %s\n", f.Rows, errout.OneLine(f.File))
	}
}

// reportBead writes why the bead was not logged.
func (r Round) reportBead(ctx context.Context, root, id string, err error) {
	r.report(ctx, "cannot log the cost of bead %s of %s: %s\n", errout.OneLine(id), errout.OneLine(root), errout.OneLine(err.Error()))
}
