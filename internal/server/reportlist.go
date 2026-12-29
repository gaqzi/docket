package server

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"docket/internal/backlog"
	"docket/internal/bd"
	"docket/internal/errout"
	"docket/internal/logline"
	"docket/internal/project"
)

// maxUnreadReasonBytes is how much of a reason a report's bead could not be
// read is kept and written.
const maxUnreadReasonBytes = 500

// reportSnapshot holds the bead of each report in one, as last seen under s.mu,
// so that the backlog reads them without it. It is safe for concurrent use.
type reportSnapshot struct {
	mu    sync.Mutex
	beads map[string]string
}

func (p *reportSnapshot) set(beads map[string]string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.beads = maps.Clone(beads)
}

func (p *reportSnapshot) get() map[string]string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return maps.Clone(p.beads)
}

// newIndex indexes the sections of a read of the backlog, finding an id only in
// those of their projects that prefixes gives one. looking says that a project
// may still get its prefix.
func newIndex(sections []backlog.Section, prefixes map[string]string, looking bool) backlog.Index {
	read := map[string]string{}
	for _, section := range sections {
		if prefix := prefixes[section.Project]; prefix != "" {
			read[section.Project] = prefix
		}
	}
	sorted := project.SortedPrefixes(read)
	owner := func(id string) (string, bool) {
		prefix, ok := project.PrefixOf(id, sorted)
		if !ok {
			return "", false
		}
		return project.ForPrefix(prefix, "", read)
	}
	return backlog.NewIndex(sections, owner, looking)
}

// readReportBeads returns how far each of the beads is, in their order, asking
// bd show concurrently for those no list holds.
func (s *server) readReportBeads(ctx context.Context, index backlog.Index, ids []string) []backlog.Found {
	out := make([]backlog.Found, len(ids))
	var wg sync.WaitGroup
	for i, id := range ids {
		found, project := index.Find(id)
		out[i] = found
		if project != "" {
			wg.Go(func() { out[i] = s.showReportBead(ctx, project, id) })
		}
	}
	wg.Wait()
	return out
}

// showReportBead reads the bead with bd show in the project. A bead bd once said
// is not found is not asked for again.
func (s *server) showReportBead(ctx context.Context, project, id string) backlog.Found {
	if _, gone := s.goneBeads.Load(id); gone {
		return backlog.Found{ID: id, Error: backlog.NotFound}
	}
	out, err := s.runBacklogBd(ctx, project, "show", "--json", "--", id)
	if failed, ok := errors.AsType[*bd.Error](err); ok && strings.Contains(failed.Stderr, "not found") {
		s.goneBeads.Store(id, true)
		return backlog.Found{ID: id, Error: backlog.NotFound}
	}
	if err == nil {
		var shown backlog.Found
		if shown, err = backlog.ReadFound(id, out); err == nil {
			return shown
		}
	}
	// A run that was ended says nothing of bd or its bead.
	if ctx.Err() == nil && !errors.Is(err, errStopping) && !errors.Is(err, context.Canceled) {
		s.reportUnreadBead(project, id, err)
	}
	return backlog.Found{ID: id, Error: backlog.Unread}
}

// reportUnreadBead writes to stderr why the bead of a report could not be read,
// once for each bead and reason, and no more of a bead than s.unreadBeads keeps.
func (s *server) reportUnreadBead(project, id string, err error) {
	reason := unreadReason(err)
	if s.unreadBeads.Add(id, reason) {
		errout.Printf(s.backgroundStderr, "cannot read report bead %s in %s: %s\n", errout.OneLine(id), errout.OneLine(project), errout.OneLine(reason))
	}
}

// unreadReason is bd's first useful stderr line, or the error's text when bd
// wrote none, cut to at most maxUnreadReasonBytes without splitting a character.
func unreadReason(err error) string {
	reason := strings.TrimSpace(err.Error())
	if failed, ok := errors.AsType[*bd.Error](err); ok {
		reason = cmp.Or(failed.Line(), reason)
	}
	if len(reason) <= maxUnreadReasonBytes {
		return reason
	}
	end := maxUnreadReasonBytes
	for end > 0 && !utf8.RuneStart(reason[end]) {
		end--
	}
	return reason[:end]
}

// closeReports logs, in the background, each report whose bead is closed.
func (s *server) closeReports(ctx context.Context, closed map[string]bool) {
	if len(closed) == 0 {
		return
	}
	s.background.start(ctx, func(context.Context) {
		if err := s.logClosedReports(closed); err != nil && !errors.Is(err, errStopping) {
			errout.Printf(s.backgroundStderr, "cannot log that the bead of a report is closed: %v\n", err)
		}
	})
}

// logClosedReports logs a report.closed line for each report still in one of the
// closed beads.
func (s *server) logClosedReports(closed map[string]bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	beaded := s.board.Report.InBeads()
	for _, report := range slices.Sorted(maps.Keys(beaded)) {
		if !closed[beaded[report]] {
			continue
		}
		if _, err := s.record("", logline.ActionReportClosed, logline.ReportClosed{ID: report, Bead: beaded[report]}); err != nil {
			return fmt.Errorf("report %s, bead %s: %w", report, beaded[report], err)
		}
	}
	return nil
}
