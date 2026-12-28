package things

import (
	"docket/internal/log"
	"docket/internal/log/projection"
	"docket/internal/logline"
)

// subscribe returns who takes lines, in the order they are told. It is the one
// place that lists them; what each takes is said here, or by the package of the
// thing it belongs to.
func (s *State) subscribe() []projection.Projection {
	sessionsFile := &projection.File{Name: "sessions", Format: 4, Empty: emptySessionsFile,
		Join: func() any { return joinSessions(s.Session, s.Landing, s.Thread) },
		Deal: func(read any) { dealSessions(read, s.Session, s.Landing, s.Thread) }}
	ofLogFile, keptThreads := s.Thread.Projections(sessionsFile)
	return []projection.Projection{
		ofLogFile,
		{Holds: &s.marks, Takes: map[string]projection.Plan{
			log.ActionOpened: s.planOpened,
			// Nothing of either is held anywhere.
			logline.ActionFileOpened: projection.Nothing, logline.ActionPrioritized: projection.Nothing,
		}},
		s.Scheduler.Marks(),
		s.Report.Projection(),
		s.Prompts.Projection(),
		s.Session.Projection(sessionsFile),
		s.Landing.Projection(sessionsFile),
		keptThreads,
		s.Work.Projection(),
		s.Notification.Projection(),
		s.Change.Projection(),
		s.Scheduler.Projection(),
		s.Feed.Projection(),
	}
}

// Check reports the log.RefusalError Apply would give the line, changing
// nothing.
func (s *State) Check(l log.Line) error {
	return s.told.Check(l)
}

// Apply tells the line to each projection that has not taken it yet, or returns
// an error and changes nothing. A refusal is a *log.RefusalError.
func (s *State) Apply(l log.Line) error {
	if err := s.told.Apply(l); err != nil {
		return err
	}
	s.Thread.ForgetRendered()
	s.lineIDs[l.Seq] = lineID(l)
	return nil
}

// checkAndFillIn refuses a line whose mark cannot be read, and returns the line
// as the projections are to get it, with its answers.
func (s *State) checkAndFillIn(l log.Line) (log.Line, error) {
	if _, err := logline.ReadMark(l); err != nil {
		return log.Line{}, err
	}
	return s.Thread.FillIn(l)
}
