package board

import (
	"docket/internal/log"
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
			log.ActionOpened: s.planOpened,
			ActionPosted:     s.planPosted, ActionAnswered: s.planAnswered, ActionLater: s.planLater, ActionUndone: s.planUndone,
			ActionSent: s.planSent, ActionWithdrawn: s.planWithdrawn, ActionRemoved: s.planCardsRemoved,
			ActionFileOpened: planNothing, ActionPrioritized: planNothing,
			ActionSchedulerStarted: s.planRunMarked,
		}},
		{name: "reports", format: 3, holds: &s.reports, takes: map[string]planner{
			log.ActionOpened: planNothing, log.ActionStarted: s.reports.planLogStarted,
			ActionReportFiled: s.reports.planFiled, ActionReviewed: s.reports.planReviewed,
			ActionReportClosed: s.reports.planClosed, ActionReportRecovered: s.reports.planRecovered,
			ActionReportsRecovered: s.reports.planAllRecovered,
		}},
		{name: "answers", format: 3, holds: &s.answers, takes: map[string]planner{
			log.ActionOpened: s.answers.planOpened, log.ActionStarted: s.answers.planLogStarted,
			ActionSent: s.answers.planSent, ActionMessaged: s.answers.planMessaged, ActionClaimed: s.answers.planClaimed,
			ActionRemoved: s.answers.planRemoved,
		}},
		{name: "sessions", format: 4, holds: &s.sessions, takes: map[string]planner{
			log.ActionOpened: s.sessions.planOpened, log.ActionStarted: s.planLogStarted,
			ActionClaimed: s.planClaimed,
			ActionPosted:  s.sessions.planPosted, ActionSent: s.sessions.planSent, ActionWithdrawn: s.sessions.planWithdrawn,
			ActionRemoved: s.planRemoved, ActionSessionLeft: s.planSessionLeft,
			ActionSessionState: s.planSessionState, ActionDocketOff: s.planDocketOff, ActionSessionNamed: s.planNamed,
			ActionRenamed: s.planRenamed, ActionRenameSettled: s.planRenameSettled,
			ActionProjectKnown: s.planProjectKnown, ActionFeedPosted: s.planFeedPosted,
			ActionStarted: s.planStarted, ActionLinked: s.planLinked, ActionClosed: s.planClosed, ActionEnded: s.planEnded,
			ActionLandRequested: s.planLand, ActionLandTyped: s.planLand, ActionLandFailed: s.planLand, ActionLandCalledOff: s.planLand,
			ActionHandOffComplete: s.planLand, ActionHandOffPasted: s.planLand, ActionHandOffAskedAgain: s.planLand, ActionHandOffAskFailed: s.planLand,
			ActionRestartOpening: s.planLand, ActionRestartFailed: s.planLand, ActionReplaced: s.planLand, ActionCloseFailed: s.planLand, ActionCloseLeft: s.planLand,
		}},
		{name: "units", format: 2, holds: &s.units, takes: map[string]planner{
			log.ActionOpened: planNothing, ActionStatus: s.units.planStatus, ActionUnitLeft: s.units.planLeft,
		}},
		{name: "notifications", format: 2, holds: &s.notifications, takes: map[string]planner{
			log.ActionOpened: planNothing,
			ActionKeys:       s.notifications.planKeys, ActionNotifyOn: s.notifications.planOn,
			ActionNotifyOff: s.notifications.planOff, ActionForgotten: s.notifications.planOff,
		}},
		{name: "resends", format: 2, holds: &s.resends, takes: map[string]planner{log.ActionOpened: s.resends.planOpened}, every: s.resends.planMarked},
		// Its first format is 2, as Load does not use one of firstFormat as it stands.
		{name: SchedulerFile, format: 2, holds: &s.scheduler, takes: map[string]planner{
			log.ActionOpened: planNothing, ActionStatus: s.scheduler.planStatus,
			ActionStarted: s.scheduler.planSuccessor, ActionLinked: s.scheduler.planLinked,
			ActionSchedulerSwitched: s.scheduler.planSwitched, ActionSchedulerStarted: s.scheduler.planStarted,
			ActionSchedulerEnded: s.scheduler.planEnded, ActionSchedulerLeft: s.scheduler.planLeft,
			ActionSchedulerPasted: s.scheduler.planPasted, ActionSchedulerNudged: s.scheduler.planNudged,
			ActionPosted: s.scheduler.planPosted,
		}},
		{name: FeedFile, format: 2, holds: &s.feed, takes: map[string]planner{
			log.ActionOpened: planNothing, ActionFeedPosted: s.feed.planPosted, ActionFeedRead: s.feed.planRead,
		}},
	}
}

// planNothing takes a line that changes nothing its subscriber holds.
func planNothing(l log.Line) (func(), error) {
	var d map[string]any
	if err := decode(l, &d); err != nil {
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
	if _, err := markOf(l); err != nil {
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
