package board

import (
	"docket/internal/log"
	"docket/internal/logline"
)

// planner checks a line against what its subscriber holds, changing nothing, and
// returns the change the line makes there, nil when the line does not concern it.
type planner func(l log.Line) (func(), error)

// subscriber takes the lines of some actions, in log order. One with a name is a
// projection: the state file of that name holds what holds points to, and its
// planners read nothing but the line and that, so that the same lines always give
// the same file. The one with no name is the cards of the current log file, which
// need no state file.
type subscriber struct {
	name string
	// format is the format its state file is written in; those before it are read too.
	format int
	holds  any
	takes  map[string]planner
	// every takes the lines of each action not in takes; it may be nil.
	every planner
	// seq is that of the last line it took.
	seq int
}

// subscribe returns who takes which lines. It is the one place that says so.
func (s *State) subscribe() []*subscriber {
	return []*subscriber{
		{takes: map[string]planner{
			log.ActionOpened:     s.planOpened,
			logline.ActionPosted: s.planPosted, logline.ActionAnswered: s.planAnswered, logline.ActionLater: s.planLater, logline.ActionUndone: s.planUndone,
			logline.ActionSent: s.planSent, logline.ActionWithdrawn: s.planWithdrawn, logline.ActionRemoved: s.planCardsRemoved,
			logline.ActionFileOpened: planNothing, logline.ActionPrioritized: planNothing,
			logline.ActionSchedulerStarted: s.planRunMarked,
		}},
		{name: "reports", format: 3, holds: &s.reports, takes: map[string]planner{
			log.ActionOpened: planNothing, log.ActionStarted: s.reports.planLogStarted,
			logline.ActionReportFiled: s.reports.planFiled, logline.ActionReviewed: s.reports.planReviewed,
			logline.ActionReportClosed: s.reports.planClosed, logline.ActionReportRecovered: s.reports.planRecovered,
			logline.ActionReportsRecovered: s.reports.planAllRecovered,
		}},
		{name: "answers", format: 3, holds: &s.answers, takes: map[string]planner{
			log.ActionOpened: s.answers.planOpened, log.ActionStarted: s.answers.planLogStarted,
			logline.ActionSent: s.answers.planSent, logline.ActionMessaged: s.answers.planMessaged, logline.ActionClaimed: s.answers.planClaimed,
			logline.ActionRemoved: s.answers.planRemoved,
		}},
		{name: "sessions", format: 4, holds: &s.sessions, takes: map[string]planner{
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
		{name: "units", format: 2, holds: &s.units, takes: map[string]planner{
			log.ActionOpened: planNothing, logline.ActionStatus: s.units.planStatus, logline.ActionUnitLeft: s.units.planLeft,
		}},
		{name: "notifications", format: 2, holds: &s.notifications, takes: map[string]planner{
			log.ActionOpened:   planNothing,
			logline.ActionKeys: s.notifications.planKeys, logline.ActionNotifyOn: s.notifications.planOn,
			logline.ActionNotifyOff: s.notifications.planOff, logline.ActionForgotten: s.notifications.planOff,
		}},
		{name: "resends", format: 2, holds: &s.resends, takes: map[string]planner{log.ActionOpened: s.resends.planOpened}, every: s.resends.planMarked},
		// Its first format is 2, as Load does not use one of firstFormat as it stands.
		{name: SchedulerFile, format: 2, holds: &s.scheduler, takes: map[string]planner{
			log.ActionOpened: planNothing, logline.ActionStatus: s.scheduler.planStatus,
			logline.ActionStarted: s.scheduler.planSuccessor, logline.ActionLinked: s.scheduler.planLinked,
			logline.ActionSchedulerSwitched: s.scheduler.planSwitched, logline.ActionSchedulerStarted: s.scheduler.planStarted,
			logline.ActionSchedulerEnded: s.scheduler.planEnded, logline.ActionSchedulerLeft: s.scheduler.planLeft,
			logline.ActionSchedulerPasted: s.scheduler.planPasted, logline.ActionSchedulerNudged: s.scheduler.planNudged,
			logline.ActionPosted: s.scheduler.planPosted,
		}},
		{name: FeedFile, format: 2, holds: &s.feed, takes: map[string]planner{
			log.ActionOpened: planNothing, logline.ActionFeedPosted: s.feed.planPosted, logline.ActionFeedRead: s.feed.planRead,
		}},
	}
}

// planNothing takes a line that changes nothing its subscriber holds.
func planNothing(l log.Line) (func(), error) {
	var d map[string]any
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	return func() {}, nil
}

// Check reports the log.RefusalError Apply would give the line, changing
// nothing.
func (s *State) Check(l log.Line) error {
	_, err := s.plan(l)
	return err
}

// Apply publishes the line to each subscriber that has not taken it yet, or
// returns an error and changes nothing. A refusal is a *log.RefusalError.
func (s *State) Apply(l log.Line) error {
	// As the time reads back from a file, without the clock's own reading.
	l.At = l.At.UTC().Round(0)
	// As the session reads back from a file, one U+FFFD for each invalid byte.
	l.Session = string([]rune(l.Session))
	changes, err := s.plan(l)
	if err != nil {
		return err
	}
	s.seq = l.Seq
	for _, change := range changes {
		change()
	}
	s.texts.Forget()
	s.lineIDs[l.Seq] = lineID(l)
	return nil
}

// plan checks the line and returns what it changes. A line not logged yet, whose
// seq is 0, is new to every subscriber.
func (s *State) plan(l log.Line) ([]func(), error) {
	if _, err := logline.ReadMark(l); err != nil {
		return nil, err
	}
	l, err := s.withAnswers(l)
	if err != nil {
		return nil, err
	}
	var changes []func()
	known := false
	for _, sub := range s.subscribers {
		planned, takes := sub.takes[l.Action]
		known = known || takes
		if !takes {
			planned = sub.every
		}
		if planned == nil || l.Seq != 0 && l.Seq <= sub.seq {
			continue
		}
		change, err := planned(l)
		if err != nil {
			return nil, err
		}
		if change != nil {
			changes = append(changes, func() { sub.seq = l.Seq; change() })
		}
	}
	if !known {
		return nil, log.Refuse(log.Invalid, "unknown action %q", l.Action)
	}
	return changes, nil
}
