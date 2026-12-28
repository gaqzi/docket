package board

import (
	"docket/internal/log"
	"docket/internal/log/projection"
	"docket/internal/logline"
)

// subscribe returns who takes which lines. It is the one place that says so.
func (s *State) subscribe() []projection.Projection {
	return []projection.Projection{
		{Holds: &s.current, Takes: map[string]projection.Plan{
			log.ActionOpened:     s.planOpened,
			logline.ActionPosted: s.planPosted, logline.ActionAnswered: s.planAnswered, logline.ActionLater: s.planLater, logline.ActionUndone: s.planUndone,
			logline.ActionSent: s.planSent, logline.ActionWithdrawn: s.planWithdrawn, logline.ActionRemoved: s.planCardsRemoved,
			logline.ActionFileOpened: projection.Nothing, logline.ActionPrioritized: projection.Nothing,
			logline.ActionSchedulerStarted: s.planRunMarked,
		}},
		{Name: "reports", Format: 3, Holds: &s.reports, Takes: map[string]projection.Plan{
			log.ActionOpened: projection.Nothing, log.ActionStarted: s.reports.planLogStarted,
			logline.ActionReportFiled: s.reports.planFiled, logline.ActionReviewed: s.reports.planReviewed,
			logline.ActionReportClosed: s.reports.planClosed, logline.ActionReportRecovered: s.reports.planRecovered,
			logline.ActionReportsRecovered: s.reports.planAllRecovered,
		}},
		{Name: "answers", Format: 3, Holds: &s.answers, Takes: map[string]projection.Plan{
			log.ActionOpened: s.answers.planOpened, log.ActionStarted: s.answers.planLogStarted,
			logline.ActionSent: s.answers.planSent, logline.ActionMessaged: s.answers.planMessaged, logline.ActionClaimed: s.answers.planClaimed,
			logline.ActionRemoved: s.answers.planRemoved,
		}},
		{Name: "sessions", Format: 4, Holds: &s.sessions, Takes: map[string]projection.Plan{
			log.ActionOpened: s.sessions.planOpened, log.ActionStarted: s.planLogStarted,
			logline.ActionClaimed: s.planClaimed,
			logline.ActionPosted:  s.sessions.planPosted, logline.ActionSent: s.sessions.planSent, logline.ActionWithdrawn: s.sessions.planWithdrawn,
			logline.ActionRemoved: s.planRemoved, logline.ActionSessionLeft: s.planSessionLeft,
			logline.ActionSessionState: s.planSessionState, logline.ActionDocketOff: s.planDocketOff, logline.ActionSessionNamed: s.planNamed,
			logline.ActionRenamed: s.planRenamed, logline.ActionRenameSettled: s.planRenameSettled,
			logline.ActionProjectKnown: s.planProjectKnown, logline.ActionFeedPosted: s.planFeedPosted,
			logline.ActionStarted: s.planStarted, logline.ActionLinked: s.planLinked, logline.ActionClosed: s.planClosed, logline.ActionEnded: s.planEnded,
			logline.ActionLandRequested: s.planLand, logline.ActionLandTyped: s.planLand, logline.ActionLandFailed: s.planLand, logline.ActionLandCalledOff: s.planLand,
			logline.ActionHandOffComplete: s.planLand, logline.ActionHandOffPasted: s.planLand, logline.ActionHandOffAskedAgain: s.planLand, logline.ActionHandOffAskFailed: s.planLand,
			logline.ActionRestartOpening: s.planLand, logline.ActionRestartFailed: s.planLand, logline.ActionReplaced: s.planLand, logline.ActionCloseFailed: s.planLand, logline.ActionCloseLeft: s.planLand,
		}},
		{Name: "units", Format: 2, Holds: &s.units, Takes: map[string]projection.Plan{
			log.ActionOpened: projection.Nothing, logline.ActionStatus: s.units.planStatus, logline.ActionUnitLeft: s.units.planLeft,
		}},
		{Name: "notifications", Format: 2, Holds: &s.notifications, Takes: map[string]projection.Plan{
			log.ActionOpened:   projection.Nothing,
			logline.ActionKeys: s.notifications.planKeys, logline.ActionNotifyOn: s.notifications.planOn,
			logline.ActionNotifyOff: s.notifications.planOff, logline.ActionForgotten: s.notifications.planOff,
		}},
		{Name: "resends", Format: 2, Holds: &s.resends, Takes: map[string]projection.Plan{log.ActionOpened: s.resends.planOpened}, Every: s.resends.planMarked},
		// Its first format is 2, as Load does not use one of format 1 as it stands.
		{Name: SchedulerFile, Format: 2, Holds: &s.scheduler, Takes: map[string]projection.Plan{
			log.ActionOpened: projection.Nothing, logline.ActionStatus: s.scheduler.planStatus,
			logline.ActionStarted: s.scheduler.planSuccessor, logline.ActionLinked: s.scheduler.planLinked,
			logline.ActionSchedulerSwitched: s.scheduler.planSwitched, logline.ActionSchedulerStarted: s.scheduler.planStarted,
			logline.ActionSchedulerEnded: s.scheduler.planEnded, logline.ActionSchedulerLeft: s.scheduler.planLeft,
			logline.ActionSchedulerPasted: s.scheduler.planPasted, logline.ActionSchedulerNudged: s.scheduler.planNudged,
			logline.ActionPosted: s.scheduler.planPosted,
		}, Added: true, Whole: s.scheduler.whole},
		{Name: FeedFile, Format: 2, Holds: &s.feed, Takes: map[string]projection.Plan{
			log.ActionOpened: projection.Nothing, logline.ActionFeedPosted: s.feed.planPosted, logline.ActionFeedRead: s.feed.planRead,
		}, Added: true},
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
