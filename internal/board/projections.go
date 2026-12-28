package board

import (
	"encoding/json"
	"maps"
	"slices"

	"docket/internal/log"
	"docket/internal/logline"
	"docket/internal/thread"
)

// projections is what the state files hold of what board keeps itself; a thing
// with a package of its own keeps that there. Each here is a type of its own
// whose methods see no other, so that it changes by a line alone; but the sessions
// and the landings, two parts of one file, ask each other what New hands them.
// Every field of the others is exported, as encoding/json leaves out any other in
// silence; what those two keep is copied to and from a sessionsFile.
type projections struct {
	sessions
	landings

	answers   answers
	units     units
	scheduler scheduler
}

func newProjections() projections {
	return projections{
		sessions: newSessions(),
		landings: newLandings(),
		answers:  answers{MessagesChanged: map[string]int{}},
		units:    units{Statuses: map[string]map[string]json.RawMessage{}},
	}
}

// Statuses returns the data of the last status line of each unit.
func (s *State) Statuses() []json.RawMessage {
	var statuses []json.RawMessage
	for _, of := range s.units.Statuses {
		statuses = append(statuses, slices.Collect(maps.Values(of))...)
	}
	return statuses
}

// answers are the answers and the messages no session has picked up.
type answers struct {
	// Last is the number of the last batch id given.
	Last int
	// Waiting are the batches, oldest first.
	Waiting []batch
	// MessagesChanged holds the seq of the last line of the current log file that
	// added, claimed or dropped a message of each session.
	MessagesChanged map[string]int
}

// batch is what a claim gives out. Kind and Change, the change id it was sent
// with, are set for a message only.
type batch struct {
	ID, Session, Text string
	Kind, Change      string
}

func (a *answers) planLogStarted(l log.Line) (func(), error) {
	last, err := logline.LastGiven(l, "b", func(d log.Started) string { return d.Batch })
	if err != nil {
		return nil, err
	}
	return func() { a.Last = last }, nil
}

func (a *answers) planSent(l log.Line) (func(), error) {
	d, err := logline.ReadSent(l)
	if err != nil {
		return nil, err
	}
	return func() {
		a.Waiting = append(a.Waiting, batch{ID: d.Batch, Session: d.Session, Text: thread.TextOf(d.Answers)})
		a.Last++
	}, nil
}

func (a *answers) planClaimed(l log.Line) (func(), error) {
	var d logline.Claimed
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	i := slices.IndexFunc(a.Waiting, func(b batch) bool { return b.ID == d.Batch })
	if i < 0 {
		return nil, log.Refuse(log.NotFound, "unknown batch %s", d.Batch)
	}
	return func() {
		if claimed := a.Waiting[i]; claimed.Kind == logline.MessageKind {
			a.MessagesChanged[claimed.Session] = l.Seq
		}
		a.Waiting = slices.Delete(a.Waiting, i, i+1)
	}, nil
}

// units are the units of work docket has found.
type units struct {
	// Statuses holds the data of the last status line of each, by project and then
	// unit.
	Statuses map[string]map[string]json.RawMessage
}

func (u *units) planStatus(l log.Line) (func(), error) {
	var d logline.UnitLeft
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	data, err := logline.Canonical(l.Data)
	if err != nil {
		return nil, err
	}
	return func() {
		of := u.Statuses[d.Project]
		if of == nil {
			of = map[string]json.RawMessage{}
			u.Statuses[d.Project] = of
		}
		of[d.Unit] = data
	}, nil
}

func (u *units) planLeft(l log.Line) (func(), error) {
	var d logline.UnitLeft
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	return func() {
		delete(u.Statuses[d.Project], d.Unit)
		if len(u.Statuses[d.Project]) == 0 {
			delete(u.Statuses, d.Project)
		}
	}, nil
}

// leaving returns the line of each unit that found does not report.
func (u *units) leaving(found func(project, unit string) bool) []log.Entry {
	var lines []log.Entry
	for _, project := range slices.Sorted(maps.Keys(u.Statuses)) {
		for _, unit := range slices.Sorted(maps.Keys(u.Statuses[project])) {
			if !found(project, unit) {
				lines = append(lines, log.Entry{Action: logline.ActionUnitLeft, Data: logline.UnitLeft{Project: project, Unit: unit}})
			}
		}
	}
	return lines
}
