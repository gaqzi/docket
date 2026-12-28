package board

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
		Join: func() any { return joinSessions(s.Session, &s.landings, s.Thread) },
		Deal: func(read any) { dealSessions(read, s.Session, &s.landings, s.Thread) }}
	ofLogFile, keptThreads := s.Thread.Projections(sessionsFile)
	return []projection.Projection{
		ofLogFile,
		{Holds: &s.marks, Takes: map[string]projection.Plan{
			log.ActionOpened: s.planOpened, logline.ActionSchedulerStarted: s.planRunMarked,
			// Nothing of either is held anywhere.
			logline.ActionFileOpened: projection.Nothing, logline.ActionPrioritized: projection.Nothing,
		}},
		s.Report.Projection(),
		s.Prompts.Projection(),
		s.Session.Projection(sessionsFile),
		{In: sessionsFile, Takes: map[string]projection.Plan{
			logline.ActionPosted: s.planPosted, logline.ActionSessionState: s.planWritten,
			logline.ActionStarted: s.planStarted, logline.ActionClosed: s.planClosed, logline.ActionEnded: s.planEnded,
			logline.ActionRemoved: s.planRemoved, logline.ActionSessionLeft: s.planLeft,
			logline.ActionLandRequested: s.planLand, logline.ActionLandTyped: s.planLand, logline.ActionLandFailed: s.planLand, logline.ActionLandCalledOff: s.planLand,
			logline.ActionHandOffComplete: s.planLand, logline.ActionHandOffPasted: s.planLand, logline.ActionHandOffAskedAgain: s.planLand, logline.ActionHandOffAskFailed: s.planLand,
			logline.ActionRestartOpening: s.planLand, logline.ActionRestartFailed: s.planLand, logline.ActionReplaced: s.planLand, logline.ActionCloseFailed: s.planLand, logline.ActionCloseLeft: s.planLand,
		}},
		keptThreads,
		s.Work.Projection(),
		s.Notification.Projection(),
		s.Change.Projection(),
		// Its first format is 2, as projection.Set.Load does not use one of format 1 as it stands.
		{Name: SchedulerFile, Format: 2, Holds: &s.scheduler, Takes: map[string]projection.Plan{
			log.ActionOpened: projection.Nothing, logline.ActionStatus: s.scheduler.planStatus,
			logline.ActionStarted: s.scheduler.planSuccessor, logline.ActionLinked: s.scheduler.planLinked,
			logline.ActionSchedulerSwitched: s.scheduler.planSwitched, logline.ActionSchedulerStarted: s.scheduler.planStarted,
			logline.ActionSchedulerEnded: s.scheduler.planEnded, logline.ActionSchedulerLeft: s.scheduler.planLeft,
			logline.ActionSchedulerPasted: s.scheduler.planPasted, logline.ActionSchedulerNudged: s.scheduler.planNudged,
			logline.ActionPosted: s.scheduler.planPosted,
		}, Added: true, Whole: s.scheduler.whole},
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
