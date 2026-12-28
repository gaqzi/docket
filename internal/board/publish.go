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
		Join: func() any { return joinSessions(&s.sessions, &s.landings, &s.keptThreads) },
		Deal: func(read any) { dealSessions(read, &s.sessions, &s.landings, &s.keptThreads) }}
	return []projection.Projection{
		{Holds: &s.currentCards, Takes: map[string]projection.Plan{
			log.ActionOpened:     s.current.planOpened,
			logline.ActionPosted: s.planPosted, logline.ActionAnswered: s.planAnswered, logline.ActionLater: s.planLater, logline.ActionUndone: s.planUndone,
			logline.ActionSent: s.planSent, logline.ActionWithdrawn: s.planWithdrawn, logline.ActionRemoved: s.planCardsRemoved,
			logline.ActionFileOpened: projection.Nothing, logline.ActionPrioritized: projection.Nothing,
		}, Open: func() bool { return !s.IsEmpty() }},
		{Holds: &s.marks, Takes: map[string]projection.Plan{
			log.ActionOpened: s.marks.planOpened, logline.ActionSchedulerStarted: s.planRunMarked,
		}},
		s.Report.Projection(),
		{Name: "answers", Format: 3, Holds: &s.answers, Takes: map[string]projection.Plan{
			log.ActionOpened: s.answers.planOpened, log.ActionStarted: s.answers.planLogStarted,
			logline.ActionSent: s.answers.planSent, logline.ActionMessaged: s.answers.planMessaged, logline.ActionClaimed: s.answers.planClaimed,
			logline.ActionRemoved: s.answers.planRemoved,
		}},
		{In: sessionsFile, Takes: map[string]projection.Plan{
			log.ActionOpened: s.sessions.planOpened, log.ActionStarted: s.sessions.planLogStarted,
			logline.ActionClaimed: s.planClaimed,
			logline.ActionPosted:  s.sessions.planPosted, logline.ActionSent: s.sessions.planSent, logline.ActionWithdrawn: s.sessions.planWithdrawn,
			logline.ActionRemoved: s.sessions.planRemoved, logline.ActionSessionLeft: s.planSessionLeft,
			logline.ActionSessionState: s.sessions.planSessionState, logline.ActionDocketOff: s.planDocketOff, logline.ActionSessionNamed: s.planNamed,
			logline.ActionRenamed: s.planRenamed, logline.ActionRenameSettled: s.planRenameSettled,
			logline.ActionProjectKnown: s.planProjectKnown, logline.ActionFeedPosted: s.planFeedPosted,
			logline.ActionStarted: s.sessions.planStarted, logline.ActionLinked: s.planLinked, logline.ActionClosed: s.sessions.planClosed, logline.ActionEnded: s.sessions.planEnded,
			logline.ActionLandRequested: s.planLandRequested, logline.ActionReplaced: s.planReplaced,
		}},
		{In: sessionsFile, Takes: map[string]projection.Plan{
			logline.ActionPosted: s.landings.planPosted, logline.ActionSessionState: s.landings.planSessionState,
			logline.ActionStarted: s.landings.planStarted, logline.ActionClosed: s.landings.planClosed, logline.ActionEnded: s.landings.planEnded,
			logline.ActionRemoved: s.landings.planRemoved, logline.ActionSessionLeft: s.landings.planLeft,
			logline.ActionLandRequested: s.planLand, logline.ActionLandTyped: s.planLand, logline.ActionLandFailed: s.planLand, logline.ActionLandCalledOff: s.planLand,
			logline.ActionHandOffComplete: s.planLand, logline.ActionHandOffPasted: s.planLand, logline.ActionHandOffAskedAgain: s.planLand, logline.ActionHandOffAskFailed: s.planLand,
			logline.ActionRestartOpening: s.planLand, logline.ActionRestartFailed: s.planLand, logline.ActionReplaced: s.planLand, logline.ActionCloseFailed: s.planLand, logline.ActionCloseLeft: s.planLand,
		}},
		{In: sessionsFile, Takes: map[string]projection.Plan{
			log.ActionStarted:    s.keptThreads.planLogStarted,
			logline.ActionPosted: s.keptThreads.planPosted, logline.ActionSent: s.keptThreads.planSent, logline.ActionWithdrawn: s.keptThreads.planWithdrawn,
			logline.ActionRemoved: s.keptThreads.planRemoved, logline.ActionSessionLeft: s.keptThreads.planLeft,
		}},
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
	s.texts.Forget()
	s.lineIDs[l.Seq] = lineID(l)
	return nil
}

// checkAndFillIn refuses a line whose mark cannot be read, and returns the line
// as the projections are to get it, with its answers.
func (s *State) checkAndFillIn(l log.Line) (log.Line, error) {
	if _, err := logline.ReadMark(l); err != nil {
		return log.Line{}, err
	}
	return s.withAnswers(l)
}
