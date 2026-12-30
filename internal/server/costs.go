// The cost looks, which log what closed beads took, and what each session and
// agent did: at start and then every hour, in each project docket knows. costlog holds the order of a look's steps.

package server

import (
	"context"
	"errors"
	"strings"
	"time"

	"docket/internal/bd"
	"docket/internal/cost"
	"docket/internal/errout"
	"docket/internal/git"
	"docket/internal/logline"
	"docket/internal/server/internal/costlog"
	"docket/internal/trend"
)

// costLookInterval is how often docket looks for what closed beads took.
const costLookInterval = time.Hour

// LogCosts logs what each closed bead that is due took, and what each session
// and agent did whose transcript changed, in each project docket knows, and
// returns when that is done. One cost look runs at a time. Close and
// ctx end it. A failure is written to the server's stderr, and the next cost
// look tries again. Without WithTranscripts, or after Close, it does nothing.
func (s *Server) LogCosts(ctx context.Context) {
	if s.server.transcripts == "" {
		return
	}
	ctx, done, ok := s.background.join(ctx)
	if !ok {
		return
	}
	defer done()
	s.server.logCosts(ctx)
}

// logCostsHourly takes a cost look at once and then every costLookInterval,
// until ctx ends.
func (s *server) logCostsHourly(ctx context.Context) {
	looks := s.costLooks
	if looks == nil {
		ticker := time.NewTicker(costLookInterval)
		defer ticker.Stop()
		looks = ticker.C
	}
	for {
		s.logCosts(ctx)
		select {
		case <-ctx.Done():
			return
		case <-looks:
		}
	}
}

// logCosts is one cost look. It takes costLookMu, and mu only between the reads.
func (s *server) logCosts(ctx context.Context) {
	s.costLookMu.Lock()
	defer s.costLookMu.Unlock()
	costlog.Round{
		Ended:         s.costLookEnded,
		Projects:      s.projectsForCosts,
		GitCommonDir:  s.gitCommonDir,
		NotRepository: notRepository,
		Beads:         s.listCostBeads,
		Due:           s.dueBeads,
		ProjectsDir:   func() error { return cost.CheckProjectsDir(s.transcripts) },
		Folder:        func(root string) error { return cost.HasFolder(s.transcripts, root) },
		Find: func(root string, beads []cost.Bead) (costlog.Transcripts, error) {
			return cost.Find(s.transcripts, root, beads)
		},
		Record: s.recordCost,
		Changed: func(ctx context.Context, root string, beads []cost.Bead) (cost.Changes, error) {
			return cost.Changed(s.transcripts, root, beads, s.keptTranscripts(root), s.zone,
				func() bool { return s.costLookEnded(ctx) })
		},
		Keep:   s.recordTranscripts,
		Stderr: s.stderr,
	}.Run(ctx)
}

// costLookEnded reports whether a cost look is to take no further step.
func (s *server) costLookEnded(ctx context.Context) bool {
	return ctx.Err() != nil || s.stopping.Load()
}

// projectsForCosts scans for units, so that the first cost look knows their
// projects, and returns the known projects. It takes mu.
func (s *server) projectsForCosts(ctx context.Context) []string {
	known, reports := s.scanForCosts(ctx)
	// Written after the lock is released so a slow stderr cannot hold it.
	for _, report := range reports {
		errout.Printf(s.stderr, "%s", report)
	}
	return known
}

// scanForCosts is projectsForCosts but for writing the stderr lines the scan
// owes, which it returns. It logs no status. It takes mu.
func (s *server) scanForCosts(ctx context.Context) (known, reports []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.sessionsDir != "" {
		_, unreadable := s.scanUnits()
		reports = s.unreadable.lines(unreadable)
	}
	s.refreshProjects(ctx)
	return s.known.get(), reports
}

// gitCommonDir is what git prints of the common git folder of the repository
// holding dir.
func (s *server) gitCommonDir(ctx context.Context, dir string) (string, error) {
	out, err := s.git.Run(ctx, dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
	return string(out), err
}

// notRepository reports whether git failed because the folder is in no
// repository.
func notRepository(err error) bool {
	failed, ok := errors.AsType[*git.Error](err)
	return ok && failed.NotRepository()
}

// listCostBeads returns every bead of the project at root; none when it has no
// beads database.
func (s *server) listCostBeads(ctx context.Context, root string) ([]cost.Bead, error) {
	out, err := s.runBacklogBd(ctx, root, "list", "--all", "--json", "--limit", "0")
	if hasNoBeads(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return cost.ReadBeads(out)
}

// hasNoBeads reports whether bd failed because the folder has no beads.
func hasNoBeads(err error) bool {
	failed, ok := errors.AsType[*bd.Error](err)
	return ok && strings.Contains(failed.Stderr, "no beads database found")
}

// dueBeads is trend.Trends.Due of the beads, now. It takes mu.
func (s *server) dueBeads(root string, beads []cost.Bead) []string {
	closed := make([]trend.Closing, len(beads))
	for i, b := range beads {
		closed[i] = trend.Closing{ID: b.ID, At: b.Closed}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.board.Trend.Due(root, closed, s.clock.Now())
}

// recordCost logs what a closed bead of the project at root took, or that it
// has no transcript, unless the cost look has ended. It takes mu.
func (s *server) recordCost(ctx context.Context, root string, counted costlog.Counted) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.costLookEnded(ctx) {
		return errStopping
	}
	_, err := s.record("", logline.ActionBeadCost, beadCostOf(root, counted))
	return err
}

// beadCostOf is the data of the bead.cost line of a closed bead: a
// logline.BeadNone for one with no transcript, else a logline.BeadCost.
func beadCostOf(project string, counted costlog.Counted) any {
	bead, line := counted.Bead, counted.Line
	if line == nil {
		return logline.BeadNone{Project: project, Bead: bead.ID, Title: bead.Title, Type: bead.Type, ClosedAt: bead.Closed,
			Rule: logline.CostRule, None: true}
	}
	var parent *logline.ParentBead
	if bead.Parent != "" {
		parent = &logline.ParentBead{ID: bead.Parent, Title: counted.ParentTitle}
	}
	roles := make([]logline.RoleCost, len(line.Roles))
	for i, r := range line.Roles {
		roles[i] = logline.RoleCost{Role: r.Role, Runs: r.Runs, WorkingMinutes: r.WorkingMinutes,
			Purposes: r.Purposes, Models: modelTokensOf(r.Models)}
	}
	return logline.BeadCost{Project: project, Bead: line.Bead, Title: *line.Title, Type: *line.Type,
		ClosedAt: *line.ClosedAt, DeliveryMinutes: line.DeliveryMinutes, WorkingMinutes: line.WorkingMinutes,
		Models: modelTokensOf(line.Models), Roles: roles, Rule: logline.CostRule, Parent: parent}
}

// modelTokensOf is the tokens of each model as a line holds them.
func modelTokensOf(models map[string]cost.Tokens) map[string]logline.ModelTokens {
	of := make(map[string]logline.ModelTokens, len(models))
	for model, tokens := range models {
		of[model] = logline.ModelTokens(tokens)
	}
	return of
}

// keptTranscripts is what is kept of each transcript of the project at root. It
// takes mu.
func (s *server) keptTranscripts(root string) map[cost.Ref]cost.Kept {
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := map[cost.Ref]cost.Kept{}
	for _, k := range s.board.Trend.Kept(root) {
		kept[cost.Ref{Session: k.Session, ID: k.ID}] = cost.Kept{Bead: k.Bead, Size: k.Size, Purpose: k.Purpose}
	}
	return kept
}

// recordTranscripts logs what the transcripts of the project at root did, in
// one line, unless the cost look has ended. It takes mu.
func (s *server) recordTranscripts(ctx context.Context, root string, transcripts []cost.Transcript) error {
	line := transcriptsCostOf(root, transcripts)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.costLookEnded(ctx) {
		return errStopping
	}
	_, err := s.record("", logline.ActionTranscriptsCost, line)
	return err
}

// transcriptsCostOf is the data of the transcripts.cost line of a project.
func transcriptsCostOf(project string, transcripts []cost.Transcript) logline.TranscriptsCost {
	line := logline.TranscriptsCost{Project: project, Transcripts: make([]logline.Transcript, len(transcripts))}
	for i, t := range transcripts {
		days := make([]logline.TranscriptDay, len(t.Days))
		for j, d := range t.Days {
			days[j] = logline.TranscriptDay{Day: d.Day, NewInput: d.Tokens.FreshInputTokens - d.Tokens.WrittenInputTokens,
				WrittenInput: d.Tokens.WrittenInputTokens, CachedInput: d.Tokens.CachedInputTokens, Output: d.Tokens.OutputTokens}
		}
		line.Transcripts[i] = logline.Transcript{ID: t.ID, Session: t.Session, Bead: t.Bead, Role: t.Role,
			Description: t.Description, StartedAt: t.StartedAt, EndedAt: t.EndedAt, Turns: t.Turns,
			WorkingMinutes: t.WorkingMinutes, Size: t.Size, Days: days}
		if t.Did != nil {
			line.Transcripts[i].Purpose = trend.PurposeOf(project, trend.Did(*t.Did))
		}
	}
	return line
}
