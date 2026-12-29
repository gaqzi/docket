// Package project is about a folder of code that docket knows, and which beads
// are its. What belongs here is which folders are known, trusted, remembered
// after a restart and can be started in, each one's bead prefix and whether
// docket may yet learn it, and which project a bead id belongs to. The beads
// themselves are not of it, nor the units found in a folder, nor running bd:
// what a lookup asks bd with is handed to it, as is what says whether a folder
// holds a record of a unit. Nor does it keep the folders: those of sessions, and
// the trusted ones of units found as a new log file started, are in session,
// that of each unit's last status in work, and the trusted ones in server.
package project

import (
	"context"
	"maps"
	"regexp"
	"sync"
)

// prefixPattern is what a looked-up prefix must match; it cannot be read as a
// flag by bd.
var prefixPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)

// Start runs work off the request, and says whether it did.
type Start func(ctx context.Context, work func(context.Context)) bool

// Ask has bd say the prefix of project, "" for none, or why it could not.
// ended says that docket ended the run or began none: then nothing is known.
type Ask func(ctx context.Context, project string) (prefix, failure string, ended bool)

// Prefixes holds the issue prefix of each project docket has seen. A
// project's prefix is looked up off the request that first showed the project,
// and once more by RetryFailed when that lookup failed. A
// lookup that finds no beads database or no usable prefix has not failed; it
// leaves the project without a prefix, for good, as does one that was ended or
// not started. It counts the lookups running for each
// project. A lookup's result is recorded and the lookup counted out under one
// hold of the lock, so that no caller sees a prefix or a failure whose lookup
// still counts as running. A lookup that gives up has no result and is only
// counted out. It is safe for concurrent use.
//
// Docket ends every bd run it started when it stops, and waits for it (decision
// dk-8g7). Whoever hands in Start and Ask keeps that: Start's work is ended and
// waited for, and Ask joins it to what a stop ends before it starts bd.
type Prefixes struct {
	start Start
	ask   Ask
	turns chan struct{}

	mu       sync.Mutex
	seen     map[string]bool
	running  map[string]int
	retried  map[string]bool
	prefixes map[string]string
	failed   map[string]string
}

// NewPrefixes returns Prefixes that knows no project. It starts its lookups
// with start, and each asks with ask, atOnce of them at once.
func NewPrefixes(start Start, ask Ask, atOnce int) *Prefixes {
	// One place for each lookup allowed to ask at once; one that finds all taken waits for one, or for its end.
	turns := make(chan struct{}, atOnce)
	return &Prefixes{start: start, ask: ask, turns: turns,
		seen: map[string]bool{}, running: map[string]int{}, retried: map[string]bool{}, prefixes: map[string]string{}, failed: map[string]string{}}
}

// Observe starts, in the background, the prefix lookup of each project not
// seen before. The lookups outlive ctx. Blank projects are ignored.
func (p *Prefixes) Observe(ctx context.Context, projects []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, project := range projects {
		if project == "" || p.seen[project] {
			continue
		}
		p.seen[project] = true
		p.startLookup(ctx, project, "")
	}
}

// startLookup gives a lookup of the project to start, for a caller that holds
// p.mu.
func (p *Prefixes) startLookup(ctx context.Context, project, failureSuffix string) {
	if p.start(ctx, func(ctx context.Context) { p.lookUp(ctx, project, failureSuffix) }) {
		// Counted under p.mu, which the lookup takes to count itself out.
		p.running[project]++
	}
}

// RetryFailed starts, in the background, the second prefix lookup of each
// project whose first one failed, and none a second time; the lookups outlive
// ctx. It returns what is then known, both at one moment: no first lookup
// can fail and end in between.
func (p *Prefixes) RetryFailed(ctx context.Context, projects []string) Lookups {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.startRetries(ctx, projects)
	return p.copyState()
}

// startRetries is the retrying of RetryFailed for a caller that holds p.mu.
func (p *Prefixes) startRetries(ctx context.Context, projects []string) {
	for _, project := range projects {
		if p.failed[project] == "" || p.retried[project] {
			continue
		}
		p.retried[project] = true
		p.startLookup(ctx, project, "; restart docket to try again")
	}
}

// lookUp waits for its turn, then asks for the project's prefix and records
// the answer. A failure's reason ends in failureSuffix. It gives up, recording
// nothing, when ctx ends before its turn or the ask was ended. On every path
// it counts the lookup as ended, once: as it records the result, or as it
// gives up.
func (p *Prefixes) lookUp(ctx context.Context, project, failureSuffix string) {
	select {
	case p.turns <- struct{}{}:
	case <-ctx.Done():
		p.endLookup(project)
		return
	}
	// Released once the result is recorded.
	defer func() { <-p.turns }()
	prefix, failure, ended := p.ask(ctx, project)
	switch {
	case ended:
		p.endLookup(project)
	case failure != "":
		p.recordFailure(project, failure+failureSuffix)
	default:
		p.recordPrefix(project, prefix)
	}
}

// recordFailure keeps the reason the project's lookup failed and counts that
// lookup as ended.
func (p *Prefixes) recordFailure(project, reason string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.failed[project] = reason
	p.countEnded(project)
}

// recordPrefix clears the project's failure, keeps the prefix if it is usable
// and counts the project's lookup as ended.
func (p *Prefixes) recordPrefix(project, prefix string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.failed, project)
	if prefixPattern.MatchString(prefix) {
		p.prefixes[project] = prefix
	}
	p.countEnded(project)
}

// Failures returns a copy of the reason of each project whose last prefix
// lookup failed.
func (p *Prefixes) Failures() map[string]string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return maps.Clone(p.failed)
}

// endLookup counts one lookup of the project, which has no result, as ended.
func (p *Prefixes) endLookup(project string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.countEnded(project)
}

// countEnded counts one lookup of the project as ended, for a caller that holds
// p.mu.
func (p *Prefixes) countEnded(project string) {
	p.running[project]--
	if p.running[project] == 0 {
		delete(p.running, project)
	}
}

// Lookups is what Prefixes knows at one moment: the projects it has seen, the
// prefix of each that has one, and the number of lookups running for each that
// has any.
type Lookups struct {
	Seen     map[string]bool
	Prefixes map[string]string
	Running  map[string]int
}

// copyState returns a copy of what is known, for a caller that holds p.mu.
func (p *Prefixes) copyState() Lookups {
	return Lookups{Seen: maps.Clone(p.seen), Prefixes: maps.Clone(p.prefixes), Running: maps.Clone(p.running)}
}

// ByProject returns a copy of the known prefix of each project.
func (p *Prefixes) ByProject() map[string]string {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make(map[string]string, len(p.prefixes))
	maps.Copy(out, p.prefixes)
	return out
}
