// What the standing of a bead takes of what docket holds under s.mu, kept aside
// for the backlog: the scheduler's runs and their flags, what the sessions last
// said, their threads and the units.

package server

import (
	"slices"
	"sync"

	"docket/internal/backlog"
	"docket/internal/backlog/scheduler"
	"docket/internal/logline"
	"docket/internal/sessionfile"
)

// standingFacts is what docket holds of the work on the beads, at one instant.
// Nothing of it is changed once it is made.
type standingFacts struct {
	known scheduler.Known
	// said holds, by session id, what each session last said.
	said map[string]backlog.Said
	// units holds, by project and then bead, each unit that has not landed, and
	// unitsUnread says that no scan has read them yet.
	units       map[string]map[string]backlog.Unit
	unitsUnread bool
}

// fill sets on each section what the backlog is to know of its beads.
func (f standingFacts) fill(sections []backlog.Section, tries scheduler.Tries) {
	f.known.Fill(sections, tries)
	for i, section := range sections {
		sections[i].Said, sections[i].Units, sections[i].UnitsUnread = f.said, f.units[section.Project], f.unitsUnread
	}
}

// standingSnapshot holds the standingFacts as last kept, so that the backlog
// reads them without s.mu. It is safe for concurrent use.
type standingSnapshot struct {
	mu    sync.Mutex
	facts standingFacts
}

func (p *standingSnapshot) set(facts standingFacts) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.facts = facts
}

func (p *standingSnapshot) get() standingFacts {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.facts
}

// keepStandingFacts keeps what docket holds now for the backlog. It is called
// after whatever changes it: a line, a units scan and a look of the scheduler's
// round, which raises flags without a line. The caller holds s.mu.
func (s *server) keepStandingFacts() {
	s.standings.set(standingFacts{known: s.round.Known(s.roundHeld()), said: s.sessionsSay(), units: s.unlandedUnits(), unitsUnread: !s.unitsRead})
}

// sessionsSay returns, by id, what each session last said, with whether it has
// an outstanding thread. The caller holds s.mu.
func (s *server) sessionsSay() map[string]backlog.Said {
	said := map[string]backlog.Said{}
	for id, held := range s.board.Session.States {
		said[id] = backlog.Said{Waiting: s.board.Session.IsWaiting(id), Idle: held.State.Status == logline.StatusIdle,
			OpenThread: s.board.Thread.HasOutstanding(id)}
	}
	return said
}

// unlandedUnits returns, by project and then bead, what the last scan found of
// each unit that has not landed. The caller holds s.mu.
func (s *server) unlandedUnits() map[string]map[string]backlog.Unit {
	units := map[string]map[string]backlog.Unit{}
	for _, u := range s.units {
		if !backlog.Taken([]string{u.Standing}) {
			continue
		}
		if units[u.ProjectPath] == nil {
			units[u.ProjectPath] = map[string]backlog.Unit{}
		}
		on, _ := u.BlockedOn()
		units[u.ProjectPath][u.Unit] = backlog.Unit{Session: u.Session, Failed: u.State == "failed", AwaitsOwner: on == "human",
			Running: slices.ContainsFunc(s.running, func(r sessionfile.Running) bool {
				return r.Session == u.Session || slices.Contains(r.Formerly, u.Session)
			})}
	}
	return units
}
