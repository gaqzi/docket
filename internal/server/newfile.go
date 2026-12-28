package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"docket/internal/board"
	"docket/internal/errout"
	"docket/internal/log"
	"docket/internal/logline"
	"docket/internal/review"
	"docket/internal/sessionfile"
)

// reviewedName is the file in a report's folder that says it is reviewed.
const reviewedName = "reviewed"

// maxReviewedBytes is the most of a reviewed file that is read, its newline
// included. review.Check takes a "dropped: why" of any length, but `script/reports
// done` gets it as one command line argument, which Linux limits to 128 KiB with
// 4 KiB pages, so no outcome it records there comes near.
const maxReviewedBytes = 1 << 20

// saveState writes each state file that a line changed since it was last written.
// One that cannot be written is told of on stderr and tried again after the next
// line; a start takes the lines it misses from the log. The caller holds s.mu.
func (s *server) saveState() {
	if s.stateFiles == nil {
		return
	}
	if err := s.writeState(); err != nil {
		errout.Printf(s.stderr, "docket could not write its state files: %v\n", err)
	}
}

func (s *server) writeState() error {
	var failed []error
	for _, file := range s.board.StateFiles() {
		if seq, written := s.saved[file.Name]; written && seq == file.Seq {
			continue
		}
		text, err := file.Text()
		if err == nil {
			err = s.stateFiles.Write(file.Name, text)
		}
		if err != nil {
			failed = append(failed, err)
			continue
		}
		s.saved[file.Name] = file.Seq
	}
	return errors.Join(failed...)
}

// startNewFileIfDue starts a new log file when one is due: the day of the
// file's first line is over and the board is empty. A failure is written to
// stderr and the log goes on in the current file. last is the line just written.
// The caller holds s.mu.
func (s *server) startNewFileIfDue(last log.Line) {
	if s.stateFiles == nil {
		return
	}
	now := s.clock.Now()
	first, ok := s.log.First()
	if !ok || !log.DayPassed(first.At, now, s.zone) || !s.board.IsEmpty() {
		return
	}
	if err := s.startNewFile(now); err != nil {
		errout.Printf(s.stderr, "docket could not start a new log file: %v\n", err)
		return
	}
	if err := s.takeOutWhatIsOver(last, now); err != nil {
		errout.Printf(s.stderr, "docket could not log what is over: %v\n", err)
	}
	// A page that has seen none of the new file is sent the whole board.
	s.startSeq = uint64(s.board.Seq())
	if err := s.deleteOld(); err != nil {
		errout.Printf(s.stderr, "docket could not delete old log files: %v\n", err)
	}
}

// startNewFile closes the log's file and goes on in a new one, dated now. On
// failure docket goes on in the current file, and nothing is left of the state
// files it kept for the new one. The caller holds s.mu.
func (s *server) startNewFile(now time.Time) error {
	closed, err := s.log.ClosedName(s.zone)
	if err != nil {
		return err
	}
	// Every one, as somebody may have deleted or changed what was written.
	clear(s.saved)
	if err := s.writeState(); err != nil {
		return err
	}
	next, err := s.log.Next(now, closed)
	if err != nil {
		return err
	}
	restarted, err := s.replaceFile(next)
	if err != nil {
		return errors.Join(err, s.stateFiles.DropStart(next.Line.Seq))
	}
	s.board = restarted
	s.lastSeq.Store(int64(s.board.Seq()))
	s.saveState()
	return nil
}

// replaceFile keeps a copy of the state files for next and puts next in the log
// file's place, only once a start on that copy gives what a start on the current
// file gives. It returns the board such a start gives. The caller holds s.mu.
func (s *server) replaceFile(next log.Next) (*board.State, error) {
	if err := s.stateFiles.KeepStart(next.Line.Seq); err != nil {
		return nil, err
	}
	restarted, err := s.tryRestart(next.Line)
	if err != nil {
		return nil, err
	}
	if err := s.log.Start(next); err != nil {
		return nil, err
	}
	return restarted, nil
}

// tryRestart returns the board that a start gives on a new file that holds the
// line opened. It fails unless that is what the state files kept from the start of
// the current file and all its lines give. The caller holds s.mu.
func (s *server) tryRestart(opened log.Line) (*board.State, error) {
	copied, err := s.stateFiles.ReadStart(opened.Seq)
	if err != nil {
		return nil, err
	}
	restarted, damaged, err := board.Load(copied, 0, opened.Seq-1)
	if err != nil {
		return nil, err
	}
	if restarted == nil {
		return nil, fmt.Errorf("the state files, read back, are not whole: %s", strings.Join(damaged, ", "))
	}
	replayed, err := s.rebuild()
	if err != nil {
		return nil, err
	}
	for _, state := range []*board.State{restarted, replayed} {
		if err := state.Apply(opened); err != nil {
			return nil, fmt.Errorf("cannot apply line %d of the new file: %w", opened.Seq, err)
		}
	}
	if err := replayed.CheckSame(restarted); err != nil {
		return nil, err
	}
	return restarted, nil
}

// takeOutWhatIsOver logs, as a new file dated now starts, what takes out of the
// state files what is over with. The caller holds s.mu.
func (s *server) takeOutWhatIsOver(last log.Line, now time.Time) error {
	// Only a look: no status is logged, so the next board request still scans.
	if !s.scanned && s.sessionsDir != "" {
		_, unreadable := s.scanUnits()
		s.reportUnreadable(unreadable)
	}
	if err := s.logReviewed(); err != nil {
		return err
	}
	for _, over := range s.board.Leaving(s.outsideLog(last, now)) {
		if _, err := s.record(over.Session, over.Action, over.Data); err != nil {
			return err
		}
		if over.Action == logline.ActionSessionLeft {
			delete(s.landings, over.Session)
		}
	}
	s.logged = statusesOf(s.board)
	return nil
}

// logReviewed logs, with its outcome, each open report whose folder says it is
// reviewed. The caller holds s.mu.
func (s *server) logReviewed() error {
	for _, report := range s.board.OpenReports() {
		bead, reviewed := s.reviewOf(report)
		if !reviewed {
			continue
		}
		if _, err := s.record("", logline.ActionReviewed, logline.Reviewed{ID: report, Format: logline.FormatOutcome, Bead: bead}); err != nil {
			return err
		}
	}
	return nil
}

// deleteOld deletes the log files that are no longer kept, and the state files from
// their start. The caller holds s.mu.
func (s *server) deleteOld() error {
	kept, err := s.log.DeleteOld(s.removeLog, s.board.OpenReportSeqs())
	if kept == nil {
		return err
	}
	return errors.Join(err, s.stateFiles.DropStarts(kept))
}

// outsideLog returns what Leaving asks of the server, which may be called only
// while the caller holds s.mu. The session whose line was just written runs,
// unless that line is its end.
func (s *server) outsideLog(last log.Line, now time.Time) board.Outside {
	held, told, unreadable := sessionfile.Held(s.sessionsDir)
	s.reportUnreadable(unreadable)
	if last.Action != logline.ActionEnded {
		held[last.Session] = true
	}
	found := map[[2]string]bool{}
	var projects []string
	for _, u := range s.units {
		found[[2]string{u.ProjectPath, u.Unit}] = true
		if s.trusted[u.ProjectPath] {
			projects = append(projects, u.ProjectPath)
		}
	}
	return board.Outside{
		Runs:     func(session string) (bool, bool) { return held[session], told },
		Landing:  func(session string) bool { return s.landings[session] },
		Found:    func(project, unit string) bool { return found[[2]string{project, unit}] },
		Projects: projects,
		Now:      now,
	}
}

// reviewOf returns what readReview does of an open report, and false, without
// reading, when the reviewed file is an attachment of it. The caller holds s.mu.
func (s *server) reviewOf(report string) (bead string, reviewed bool) {
	data, ok := s.board.Report(report)
	var filed logline.Filed
	if !ok || json.Unmarshal(data, &filed) != nil || slices.Contains(filed.Attachments, reviewedName) {
		return "", false
	}
	return readReview(s.reportsDir, report)
}

// readReview returns what review.Parse does of the reviewed file in the report's
// folder. A file that cannot be read, or is longer than maxReviewedBytes, counts
// as not reviewed.
func readReview(reportsDir, report string) (bead string, reviewed bool) {
	file, err := os.Open(filepath.Join(reportsDir, report, reviewedName))
	if err != nil {
		return "", false
	}
	// Only read, so a failed close loses nothing.
	defer func() { _ = file.Close() }()
	content, err := io.ReadAll(io.LimitReader(file, maxReviewedBytes+1))
	if err != nil || len(content) > maxReviewedBytes {
		return "", false
	}
	return review.Parse(string(content))
}
