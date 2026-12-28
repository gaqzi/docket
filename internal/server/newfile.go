package server

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"

	"docket/internal/board"
	"docket/internal/errout"
	"docket/internal/log"
	"docket/internal/logline"
	"docket/internal/report"
	"docket/internal/sessionfile"
)

// reviewedName is the file in a report's folder that says it is reviewed.
const reviewedName = "reviewed"

// maxReviewedBytes is the most of a reviewed file that is read, its newline
// included. report.CheckOutcome takes a "dropped: why" of any length, but `script/reports
// done` gets it as one command line argument, which Linux limits to 128 KiB with
// 4 KiB pages, so no outcome it records there comes near.
const maxReviewedBytes = 1 << 20

// saveState writes each state file that a line changed since it was last written.
// One that cannot be written is told of on stderr and tried again after the next
// line; a start takes the lines it misses from the log. The caller holds s.mu.
func (s *server) saveState() {
	if err := s.saver.Save(s.board.Set()); err != nil {
		errout.Printf(s.stderr, "docket could not write its state files: %v\n", err)
	}
}

// startNewFileIfDue starts a new log file when one is due, as Files.Due tells. A
// failure is written to stderr and the log goes on in the current file. last is
// the line just written. The caller holds s.mu.
func (s *server) startNewFileIfDue(last log.Line) {
	now := s.clock.Now()
	if !s.newFiles.Due(s.board, now) {
		return
	}
	restarted, err := s.newFiles.StartNew(s.board, now)
	if err != nil {
		errout.Printf(s.stderr, "docket could not start a new log file: %v\n", err)
		return
	}
	s.board = restarted
	s.lastSeq.Store(int64(s.board.Seq()))
	s.saveState()
	if err := s.takeOutWhatIsOver(last, now); err != nil {
		errout.Printf(s.stderr, "docket could not log what is over: %v\n", err)
	}
	// A page that has seen none of the new file is sent the whole board.
	s.startSeq = uint64(s.board.Seq())
	if err := s.deleteOld(); err != nil {
		errout.Printf(s.stderr, "docket could not delete old log files: %v\n", err)
	}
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

// readReview returns what report.ParseOutcome does of the reviewed file in the
// report's folder. A file that cannot be read, or is longer than
// maxReviewedBytes, counts as not reviewed.
func readReview(reportsDir, id string) (bead string, reviewed bool) {
	file, err := os.Open(filepath.Join(reportsDir, id, reviewedName))
	if err != nil {
		return "", false
	}
	// Only read, so a failed close loses nothing.
	defer func() { _ = file.Close() }()
	content, err := io.ReadAll(io.LimitReader(file, maxReviewedBytes+1))
	if err != nil || len(content) > maxReviewedBytes {
		return "", false
	}
	return report.ParseOutcome(string(content))
}
