// Package trend is what docket keeps of how the work goes over time: what each
// closed bead took, and which closed beads are due to be counted. Reading what
// a bead took is not of it.
package trend

import (
	"cmp"
	"slices"
	"time"

	"docket/internal/log"
	"docket/internal/log/projection"
	"docket/internal/logline"
)

// settle is how long after its closing a bead is counted, so that the session
// that landed it has ended its transcript.
const settle = time.Hour

// Trends is what the closed beads of each project took. It changes by a line
// alone, told to its Projection, and is not safe for concurrent use.
type Trends struct {
	file file
}

// New returns Trends that hold no bead.
func New() *Trends {
	return &Trends{file: file{Projects: map[string]*projectCosts{}}}
}

// Projection returns what the Trends take of the log, and their state file.
func (t *Trends) Projection() projection.Projection {
	return projection.Projection{Name: "trends", Format: 2, Holds: &t.file, Takes: map[string]projection.Plan{
		log.ActionOpened: projection.Nothing, logline.ActionBeadCost: t.file.planCost,
	}, Added: true}
}

// Closing is a bead and when it was closed; At is zero for one not closed.
type Closing struct {
	ID string
	At time.Time
}

// Due returns the ids of the beads of the project, among closed, that are to be
// counted at now: those closed at least an hour before, and since the newest
// closing counted or at it and not counted at it. They are ordered by closing,
// then id; nil when there is none.
func (t *Trends) Due(project string, closed []Closing, now time.Time) []string {
	counted := t.file.Projects[project]
	var due []Closing
	for _, c := range closed {
		if !c.At.IsZero() && !c.At.After(now.Add(-settle)) && !counted.covers(c) {
			due = append(due, c)
		}
	}
	slices.SortFunc(due, func(a, b Closing) int {
		return cmp.Or(a.At.Compare(b.At), cmp.Compare(a.ID, b.ID))
	})
	var ids []string
	for _, c := range due {
		ids = append(ids, c.ID)
	}
	return ids
}

// file is what the state file of the trends holds.
type file struct {
	// Projects is by the project's folder.
	Projects map[string]*projectCosts `json:"Projects"`
}

type projectCosts struct {
	// Newest is the latest closing counted.
	Newest time.Time `json:"Newest"`
	// Beads holds the latest cost of each bead, by id.
	Beads map[string]beadCost `json:"Beads"`
}

type beadCost struct {
	ID              string     `json:"id"`
	Title           string     `json:"title"`
	Type            string     `json:"type"`
	ClosedAt        time.Time  `json:"closedAt"`
	DeliveryMinutes *int       `json:"deliveryMinutes"`
	WorkingMinutes  int        `json:"workingMinutes"`
	OutputTokens    int64      `json:"outputTokens"`
	Roles           []roleCost `json:"roles"`
}

type roleCost struct {
	Role           string `json:"role"`
	Runs           int    `json:"runs"`
	WorkingMinutes int    `json:"workingMinutes"`
	OutputTokens   int64  `json:"outputTokens"`
}

// covers reports whether the closing needs no counting: it is older than the
// newest counted, or it is at that time and counted. A nil p covers none.
func (p *projectCosts) covers(c Closing) bool {
	if p == nil {
		return false
	}
	if c.At.Equal(p.Newest) {
		return p.Beads[c.ID].ClosedAt.Equal(c.At)
	}
	return c.At.Before(p.Newest)
}

func (f *file) planCost(l log.Line) (func(), error) {
	var d logline.BeadCost
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	if d.Project == "" || d.Bead == "" || d.ClosedAt.IsZero() {
		return nil, log.Refuse(log.Invalid, "data of %s lacks a project, a bead or a closing: project %q, bead %q, closedAt %s",
			l.Action, d.Project, d.Bead, d.ClosedAt.Format(time.RFC3339))
	}
	return func() { f.keep(d) }, nil
}

// keep puts the cost in place of what was held of its bead.
func (f *file) keep(d logline.BeadCost) {
	p := f.Projects[d.Project]
	if p == nil {
		p = &projectCosts{Beads: map[string]beadCost{}}
		f.Projects[d.Project] = p
	}
	p.Beads[d.Bead] = costOf(d)
	if d.ClosedAt.After(p.Newest) {
		p.Newest = d.ClosedAt
	}
}

// costOf is what is held of the line's data.
func costOf(d logline.BeadCost) beadCost {
	roles := make([]roleCost, len(d.Roles))
	for i, r := range d.Roles {
		roles[i] = roleCost{Role: r.Role, Runs: r.Runs, WorkingMinutes: r.WorkingMinutes, OutputTokens: outputTokens(r.Models)}
	}
	return beadCost{ID: d.Bead, Title: d.Title, Type: d.Type, ClosedAt: d.ClosedAt, DeliveryMinutes: d.DeliveryMinutes,
		WorkingMinutes: d.WorkingMinutes, OutputTokens: outputTokens(d.Models), Roles: roles}
}

// outputTokens is the output tokens of all the models together.
func outputTokens(models map[string]logline.ModelTokens) int64 {
	var sum int64
	for _, m := range models {
		sum += m.OutputTokens
	}
	return sum
}
