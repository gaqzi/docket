package server

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"time"

	"docket/internal/errout"
	"docket/internal/log"
	"docket/internal/log/projection"
	"docket/internal/logline"
	"docket/internal/report"
	"docket/internal/sessionfile"
	"docket/internal/things"
)

// newKeeper returns what tells the lines to the board that s holds, saves its
// state files and starts a new log file when one is due, in zone. It is used
// under s.mu.
func (s *server) newKeeper(zone *time.Location) *projection.Keeper[*things.Things] {
	return &projection.Keeper[*things.Things]{
		Kept: s.board,
		Files: &projection.Files[*things.Things]{
			Log: s.log, State: s.stateFiles, Saver: projection.NewSaver(s.stateFiles), Zone: zone, Fresh: things.New,
		},
		Now:     s.clock.Now,
		Applied: s.useBoard,
		Unsaved: func(err error) {
			errout.Printf(s.stderr, "docket could not write its state files: %v\n", err)
		},
		NotStarted: func(err error) {
			errout.Printf(s.stderr, "docket could not start a new log file: %v\n", err)
		},
		Started: s.goOnInNewFile,
	}
}

// useBoard makes kept the board, once a line is told to it or a new log file has
// put it in the old one's place. The caller holds s.mu.
func (s *server) useBoard(kept *things.Things) {
	s.board = kept
	s.lastSeq.Store(int64(kept.Seq()))
	s.beaded.set(kept.Report.InBeads())
}

// goOnInNewFile does what follows the start of a new log file dated now. last is
// the line that ended the old one. The caller holds s.mu.
func (s *server) goOnInNewFile(last log.Line, now time.Time) {
	if err := s.takeOutWhatIsOver(last, now); err != nil {
		errout.Printf(s.stderr, "docket could not log what is over: %v\n", err)
	}
	// A page that has seen none of the new file is sent the whole board.
	s.startSeq = uint64(s.board.Seq())
	// Flushes the new file's name, which no line after it may have done yet.
	if err := s.log.Mend(); err != nil {
		errout.Printf(s.stderr, "docket could not flush the new log file: %v\n", err)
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
			delete(s.runningLandings, over.Session)
		}
	}
	s.logged = s.board.Work.Standings()
	return nil
}

// logReviewed logs, with its outcome, each open report whose folder says it is
// reviewed. The caller holds s.mu.
func (s *server) logReviewed() error {
	for _, report := range s.board.Report.Open() {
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

// outsideLog returns what Leaving asks of the server, which may be called only
// while the caller holds s.mu. The session whose line was just written runs,
// unless that line is its end.
func (s *server) outsideLog(last log.Line, now time.Time) things.Outside {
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
	return things.Outside{
		Runs:     func(session string) (bool, bool) { return held[session], told },
		Landing:  func(session string) bool { return s.runningLandings[session] },
		Found:    func(project, unit string) bool { return found[[2]string{project, unit}] },
		Projects: projects,
		Now:      now,
	}
}

// reviewOf returns what readReview does of an open report, and false, without
// reading, when the reviewed file is an attachment of it. The caller holds s.mu.
func (s *server) reviewOf(id string) (bead string, reviewed bool) {
	data, ok := s.board.Report.Filed(id)
	var filed logline.Filed
	if !ok || json.Unmarshal(data, &filed) != nil || report.HidesReview(filed.Attachments) {
		return "", false
	}
	return readReview(s.reportsDir, id)
}

// readReview returns what report.ParseOutcome does of the reviewed file in the
// report's folder. A file that cannot be read, or is longer than
// report.MaxReviewed, counts as not reviewed.
func readReview(reportsDir, id string) (bead string, reviewed bool) {
	file, err := os.Open(filepath.Join(reportsDir, id, report.ReviewedFile))
	if err != nil {
		return "", false
	}
	// Only read, so a failed close loses nothing.
	defer func() { _ = file.Close() }()
	content, err := io.ReadAll(io.LimitReader(file, report.MaxReviewed+1))
	if err != nil || len(content) > report.MaxReviewed {
		return "", false
	}
	return report.ParseOutcome(string(content))
}
