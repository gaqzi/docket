package server

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	"docket/internal/board"
	"docket/internal/log"
	"docket/internal/work"
)

// reviewedName is the file in a report's folder that says it is reviewed.
const reviewedName = "reviewed"

// startNewFileIfDue starts a new log file when one is due: the day of the
// file's first line is over and the board is empty. A failure is written to
// stderr and the log goes on in the current file. The caller holds s.mu.
func (s *server) startNewFileIfDue() {
	if s.zone == nil {
		return
	}
	now := s.clock.Now()
	first, ok := s.log.First()
	if !ok || !log.DayPassed(first.At, now, s.zone) || !s.board.IsEmpty() {
		return
	}
	if err := s.startNewFile(now); err != nil {
		_, _ = fmt.Fprintf(s.stderr, "docket could not start a new log file: %v\n", err) //nolint:errcheck // there is nobody left to tell (agreed write-failure-dropped)
	}
}

// startNewFile closes the log's file and goes on in a new one, dated now. It
// replaces the file only once a restart on the new one has been tried, and on
// failure changes neither the file nor the board. Once the new file is in place
// it deletes the old closed files; a failure to do so is only written to stderr.
// The caller holds s.mu.
func (s *server) startNewFile(now time.Time) error {
	// Only a look: no status is logged, so the next board request still scans.
	if !s.scanned && s.sessionsDir != "" {
		s.scanUnits()
	}
	closed, err := s.log.ClosedName(s.zone)
	if err != nil {
		return err
	}
	applied, _ := s.log.Named()
	started, err := board.NextFile(board.Closing{Name: closed, Applied: applied, Lines: s.log.Lines()}, s.outsideLog())
	if err != nil {
		return fmt.Errorf("cannot name the rows still in use: %w", err)
	}
	next, err := s.log.Next(now, started, s.board.NewFileLines())
	if err != nil {
		return err
	}
	restarted, err := board.Restart(next.Apply, next.Repeats, next.Lines)
	if err != nil {
		return fmt.Errorf("a restart on the new file would fail: %w", err)
	}
	if err := s.log.Start(next); err != nil {
		return err
	}
	s.restarted = restarted
	s.forgetUnfoundStatuses()
	s.applyFirstLines(next.Lines)
	if err := s.log.DeleteOld(s.removeLog); err != nil {
		_, _ = fmt.Fprintf(s.stderr, "docket could not delete old log files: %v\n", err) //nolint:errcheck // there is nobody left to tell (agreed write-failure-dropped)
	}
	return nil
}

// applyFirstLines applies to the board the lines a new file started with. They
// are in the file already, so a failure is only written to stderr. The caller
// holds s.mu.
func (s *server) applyFirstLines(lines []log.Line) {
	for _, line := range lines {
		if err := s.replay(line); err != nil {
			_, _ = fmt.Fprintf(s.stderr, "cannot apply seq %d of the new log file: %v\n", line.Seq, err) //nolint:errcheck // there is nobody left to tell (agreed write-failure-dropped)
			continue
		}
		s.lastSeq.Store(int64(line.Seq))
	}
}

// outsideLog returns what naming the rows of a new file asks of the server,
// which may be called only while the caller holds s.mu.
func (s *server) outsideLog() board.Outside {
	running := work.RunningSessions(s.sessionsDir)
	shown := map[[2]string]bool{}
	for _, u := range work.Shown(s.units) {
		shown[[2]string{u.ProjectPath, u.Unit}] = true
	}
	var projects []string
	for _, u := range s.units {
		if s.trusted[u.ProjectPath] {
			projects = append(projects, u.ProjectPath)
		}
	}
	return board.Outside{
		Runs:     func(session string) bool { return running[session] },
		Landing:  func(session string) bool { return s.landings[session] },
		Shown:    func(project, unit string) bool { return shown[[2]string{project, unit}] },
		Reviewed: s.isReviewed,
		Projects: projects,
	}
}

// isReviewed reports whether the report's folder holds the reviewed file, and
// that file is not an attachment of the report. A folder that cannot be looked
// into counts as not reviewed. The caller holds s.mu.
func (s *server) isReviewed(report string) bool {
	if _, err := os.Stat(filepath.Join(s.reportsDir, report, reviewedName)); err != nil {
		return false
	}
	data, ok := s.board.Report(report)
	var filed board.Filed
	return ok && json.Unmarshal(data, &filed) == nil && !slices.Contains(filed.Attachments, reviewedName)
}

// forgetUnfoundStatuses forgets the status logged of each unit that the last
// scan did not find, as the new file does not keep it: it is logged anew if a
// later scan finds the unit. The caller holds s.mu.
func (s *server) forgetUnfoundStatuses() {
	found := map[[2]string]bool{}
	for _, u := range s.units {
		found[[2]string{u.ProjectPath, u.Unit}] = true
	}
	maps.DeleteFunc(s.logged, func(unit [2]string, _ work.Standing) bool { return !found[unit] })
}

// wholeState returns the data to log for the session: a state that only marks a
// message or a prompt a restart would not hold gets it written out. The caller
// holds s.mu.
func (s *server) wholeState(session string, data any) any {
	line, ok := data.(board.SessionStateLine)
	if !ok {
		return data
	}
	held, _ := s.board.SessionState(session)
	after, _ := s.restarted.SessionState(session)
	if line.SameMessage && after.LastMessage != held.LastMessage {
		line.LastMessage, line.SameMessage = held.LastMessage, false
	}
	if line.SamePrompt && after.LastPrompt != held.LastPrompt {
		line.LastPrompt, line.SamePrompt = held.LastPrompt, false
	}
	return line
}
