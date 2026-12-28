package server

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"docket/internal/bd"
	"docket/internal/board"
	"docket/internal/errout"
	"docket/internal/log"
	"docket/internal/logline"
)

// What the list says of a bead it cannot show the state of.
const (
	unknownProject = "docket does not know its project"
	beadNotFound   = "not found"
	beadUnread     = "bd could not say how far it is"
)

// What of the reasons a report's bead could not be read is kept and written.
const (
	maxUnreadReasonBytes = 500
	maxUnreadReasons     = 5
)

// reportFolder matches the name of a report's folder.
var reportFolder = regexp.MustCompile(`^r[1-9][0-9]*$`)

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

// distinctBeads returns each bead of the reports once, sorted.
func distinctBeads(byReport map[string]string) []string {
	return slices.Compact(slices.Sorted(maps.Values(byReport)))
}

// reportBead is how far the bead of a report is. Title and Status are blank when
// Error says why they are not known, and all three while docket is still looking
// for the bead's project.
type reportBead struct {
	ID     string `json:"id"`
	Title  string `json:"title,omitempty"`
	Status string `json:"status,omitempty"`
	Error  string `json:"error,omitempty"`
}

// beadIndex is what one read of the backlog knows of where beads are. looking
// says that a project may still get its prefix.
type beadIndex struct {
	prefixes map[string]string
	listed   map[string]map[string]listedBead
	looking  bool
}

// newBeadIndex indexes the sections of a read by project. scanned says that the
// projects of the first units scan were known to it.
func newBeadIndex(sections []backlogProject, lookups lookupState, scanned bool) beadIndex {
	index := beadIndex{
		prefixes: map[string]string{},
		listed:   map[string]map[string]listedBead{},
		looking:  !scanned || len(lookups.running) > 0,
	}
	for _, section := range sections {
		if prefix := lookups.prefixes[section.Project]; prefix != "" {
			index.prefixes[section.Project] = prefix
			index.listed[section.Project] = section.listed
		}
	}
	return index
}

// find returns what the read says of the bead. When that takes a bd show, ask is
// the project to run it in, and blank otherwise.
func (x beadIndex) find(id string) (found reportBead, ask string) {
	found = reportBead{ID: id}
	prefix, ok := prefixOfID(id, sortedPrefixes(x.prefixes))
	if !ok {
		if !x.looking {
			found.Error = unknownProject
		}
		return found, ""
	}
	project, _ := projectForPrefix(prefix, "", x.prefixes)
	listed := x.listed[project]
	if listed == nil {
		found.Error = beadUnread
		return found, ""
	}
	if b, held := listed[id]; held {
		found.Title, found.Status = b.Title, b.Status
		return found, ""
	}
	return found, project
}

// readReportBeads returns how far each of the beads is, in their order, asking
// bd show concurrently for those no list holds.
func (s *server) readReportBeads(ctx context.Context, index beadIndex, ids []string) []reportBead {
	out := make([]reportBead, len(ids))
	var wg sync.WaitGroup
	for i, id := range ids {
		found, project := index.find(id)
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
func (s *server) showReportBead(ctx context.Context, project, id string) reportBead {
	if _, gone := s.goneBeads.Load(id); gone {
		return reportBead{ID: id, Error: beadNotFound}
	}
	out, err := s.runBacklogBd(ctx, project, "show", "--json", "--", id)
	if failed, ok := errors.AsType[*bd.Error](err); ok && strings.Contains(failed.Stderr, "not found") {
		s.goneBeads.Store(id, true)
		return reportBead{ID: id, Error: beadNotFound}
	}
	if err == nil {
		var shown reportBead
		if shown, err = shownReportBead(id, out); err == nil {
			return shown
		}
	}
	// A run that was ended says nothing of bd or its bead.
	if ctx.Err() == nil && !errors.Is(err, errStopping) && !errors.Is(err, context.Canceled) {
		s.reportUnreadBead(project, id, err)
	}
	return reportBead{ID: id, Error: beadUnread}
}

// reportUnreadBead writes to stderr why the bead of a report could not be read,
// once for each bead and reason, and no more than maxUnreadReasons of a bead.
// The older reports are looked up through it too, so it writes while docket is
// stopping.
func (s *server) reportUnreadBead(project, id string, err error) {
	reason := unreadReason(err)
	if s.unreadBeads.add(id, reason) {
		errout.Printf(s.backgroundStderr, "cannot read report bead %s in %s: %s\n", escapeControl(id), escapeControl(project), escapeControl(reason))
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

// unreadReasons holds, by bead, the reasons already written to stderr. Its zero
// value holds none, and it is safe for concurrent use.
type unreadReasons struct {
	mu     sync.Mutex
	byBead map[string][]string
}

// add keeps the reason of the bead and reports true, unless it is held already
// or the bead has maxUnreadReasons.
func (u *unreadReasons) add(id, reason string) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	held := u.byBead[id]
	if len(held) >= maxUnreadReasons || slices.Contains(held, reason) {
		return false
	}
	if u.byBead == nil {
		u.byBead = map[string][]string{}
	}
	u.byBead[id] = append(held, reason)
	return true
}

// shownReportBead parses bd show's output for the bead. bd show answers a
// shortened id with the bead it matches, so only an entry of the id itself counts.
func shownReportBead(id string, out []byte) (reportBead, error) {
	var beads []bead
	if err := json.Unmarshal(out, &beads); err != nil {
		return reportBead{}, fmt.Errorf("cannot parse what bd show answered for %s: %w", id, err)
	}
	i := slices.IndexFunc(beads, func(b bead) bool { return b.ID == id })
	if i < 0 {
		return reportBead{ID: id, Error: beadNotFound}, nil
	}
	return reportBead{ID: id, Title: beads[i].Title, Status: beads[i].Status}, nil
}

// closedBeads returns the ids of the beads that bd says are closed.
func closedBeads(beads []reportBead) map[string]bool {
	closed := map[string]bool{}
	for _, b := range beads {
		if b.Status == "closed" {
			closed[b.ID] = true
		}
	}
	return closed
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
	beaded := s.board.BeadedReports()
	for _, report := range slices.Sorted(maps.Keys(beaded)) {
		if !closed[beaded[report]] {
			continue
		}
		if _, err := s.record("", logline.ActionReportClosed, board.ReportClosed{ID: report, Bead: beaded[report]}); err != nil {
			return fmt.Errorf("report %s, bead %s: %w", report, beaded[report], err)
		}
	}
	return nil
}

// recoverReportsOnce goes through the older reports in the background, unless a
// call before it began to. A pass that finds no folder naming a bead leaves them
// to a later call.
func (s *server) recoverReportsOnce(ctx context.Context, index beadIndex) {
	if !s.recovering.CompareAndSwap(false, true) {
		return
	}
	s.background.start(ctx, func(ctx context.Context) {
		err := s.recoverReports(ctx, index)
		if err != nil && ctx.Err() == nil && !errors.Is(err, errStopping) {
			errout.Printf(s.backgroundStderr, "cannot go through the older reports: %v\n", err)
		}
	})
}

// recoverReports puts each report reviewed before docket kept reports in beads
// in its bead, unless that bead is closed. All it looks up it reads before it
// logs the lines, the last of which says that it is done.
func (s *server) recoverReports(ctx context.Context, index beadIndex) error {
	lines, held, done := s.recoveryState()
	if done {
		return nil
	}
	older, anyBead, err := s.olderReports(held)
	if err != nil {
		return err
	}
	if !anyBead {
		s.recovering.Store(false)
		return nil
	}
	filed, err := s.filedLines(lines, slices.Collect(maps.Keys(older)))
	if err != nil {
		return err
	}
	states := s.readReportBeads(ctx, index, distinctBeads(older))
	// A run that ctx ended says nothing of its bead.
	if ctx.Err() != nil {
		return ctx.Err()
	}
	recovered, err := recoveredReports(older, filed, closedBeads(states))
	if err != nil {
		return err
	}
	return s.logRecovered(recovered)
}

// recoveryState returns the lines of the current log file, the reports the board
// holds and whether the older reports have been gone through.
func (s *server) recoveryState() (lines []log.Line, held map[string]bool, done bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	held = map[string]bool{}
	for _, report := range s.board.ListedReports() {
		held[report.ID] = true
	}
	return s.log.Lines(), held, s.board.ReportsRecovered()
}

// olderReports returns the bead of each report not held whose folder names one,
// and whether the folder of any report reviewed names a bead.
func (s *server) olderReports(held map[string]bool) (older map[string]string, anyBead bool, err error) {
	entries, err := os.ReadDir(s.reportsDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("cannot list the report folders: %w", err)
	}
	older = map[string]string{}
	for _, entry := range entries {
		id := entry.Name()
		if !reportFolder.MatchString(id) {
			continue
		}
		bead, _ := readReview(s.reportsDir, id)
		if bead == "" {
			continue
		}
		anyBead = true
		if !held[id] {
			older[id] = bead
		}
	}
	return older, anyBead, nil
}

// filedLines returns, by report, the line that filed each of the reports, from
// the current lines and then the closed files, newest first, read without s.mu.
// A report in no file kept has none.
func (s *server) filedLines(current []log.Line, reports []string) (map[string]log.Line, error) {
	wanted := map[string]bool{}
	for _, report := range reports {
		wanted[report] = true
	}
	filed := map[string]log.Line{}
	if err := addFiledLines(filed, current, wanted); err != nil {
		return nil, err
	}
	paths, err := s.log.ClosedFiles()
	if err != nil {
		return nil, fmt.Errorf("cannot list the closed log files: %w", err)
	}
	for _, path := range slices.Backward(paths) {
		if len(filed) == len(wanted) {
			break
		}
		if err := addFiledFile(filed, path, wanted); err != nil {
			return nil, err
		}
	}
	return filed, nil
}

// addFiledFile is addFiledLines of the closed file at path. A file deleted since
// it was listed is passed over.
func addFiledFile(filed map[string]log.Line, path string, wanted map[string]bool) error {
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("cannot read the closed log file %s: %w", filepath.Base(path), err)
	}
	lines, err := decodeLines(raw)
	if err == nil {
		err = addFiledLines(filed, lines, wanted)
	}
	if err != nil {
		return fmt.Errorf("cannot read the closed log file %s: %w", filepath.Base(path), err)
	}
	return nil
}

// addFiledLines adds to filed each line that filed one of the wanted reports.
func addFiledLines(filed map[string]log.Line, lines []log.Line, wanted map[string]bool) error {
	for _, line := range lines {
		if line.Action != logline.ActionReportFiled {
			continue
		}
		var d board.Filed
		if err := json.Unmarshal(line.Data, &d); err != nil {
			return fmt.Errorf("line %d: %w", line.Seq, err)
		}
		if wanted[d.ID] {
			filed[d.ID] = line
		}
	}
	return nil
}

// recoveredReports returns what to log of the older reports, by id, leaving out
// those in a closed bead and those whose reviewed file is an attachment.
func recoveredReports(older map[string]string, filed map[string]log.Line, closed map[string]bool) ([]board.ReportRecovered, error) {
	var out []board.ReportRecovered
	for _, id := range slices.Sorted(maps.Keys(older)) {
		if closed[older[id]] {
			continue
		}
		recovered := board.ReportRecovered{ID: id, Bead: older[id]}
		if line, found := filed[id]; found {
			var d board.Filed
			if err := json.Unmarshal(line.Data, &d); err != nil {
				return nil, fmt.Errorf("the line of report %s: %w", id, err)
			}
			if slices.Contains(d.Attachments, reviewedName) {
				continue
			}
			recovered.At, recovered.Text, recovered.Files = &line.At, d.Text, d.Attachments
		}
		out = append(out, recovered)
	}
	return out, nil
}

// logRecovered logs a line for each recovered report the board does not hold by
// now, and then that all have been gone through.
func (s *server) logRecovered(recovered []board.ReportRecovered) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, report := range recovered {
		if s.board.HoldsReport(report.ID) {
			continue
		}
		if _, err := s.record("", logline.ActionReportRecovered, report); err != nil {
			return fmt.Errorf("report %s, bead %s: %w", report.ID, report.Bead, err)
		}
	}
	if _, err := s.record("", logline.ActionReportsRecovered, struct{}{}); err != nil {
		return fmt.Errorf("that all are gone through: %w", err)
	}
	return nil
}
