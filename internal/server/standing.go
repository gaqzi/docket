// What the standing of a bead takes of what docket holds under s.mu, kept aside
// for the backlog: the scheduler's runs.

package server

import (
	"sync"

	"docket/internal/backlog"
	"docket/internal/backlog/scheduler"
)

// standingFacts is what docket holds of the work on the beads, at one instant.
// Nothing of it is changed once it is made.
type standingFacts struct {
	known scheduler.Known
}

// fill sets on each section what the backlog is to know of its beads.
func (f standingFacts) fill(sections []backlog.Section, tries scheduler.Tries) {
	f.known.Fill(sections, tries)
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
// after what changes it: a line. The caller holds s.mu.
func (s *server) keepStandingFacts() {
	s.standings.set(standingFacts{known: s.board.Scheduler.Known()})
}
