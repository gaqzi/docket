// Package trend is what docket keeps of how the work goes over time: what each
// closed bead took, and which closed beads are due to be counted, what each
// session and agent took, and what a session on no bead was for. Reading what
// they took and did is not of it. What is kept of
// a bead holds only what was counted by the rule of logline.CostRule.
//
// What the Trends section shows is of it too: the metrics it follows, and the
// days, stories and spreads of one project for the day asked.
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

// Trends is what the closed beads of each project took, and what its sessions
// and agents did. It changes by a line alone, told to its Projection or its
// TranscriptsProjection, and is not safe for concurrent use.
type Trends struct {
	file        file
	transcripts transcriptsFile
}

// New returns Trends that hold nothing.
func New() *Trends {
	return &Trends{file: file{Projects: map[string]*projectCosts{}},
		transcripts: transcriptsFile{Projects: map[string]*projectTranscripts{}}}
}

// Projection returns what the Trends take of the log, and their state file.
// Lines of an older docket, without the rule, change nothing.
func (t *Trends) Projection() projection.Projection {
	return projection.Projection{Name: "costs", Format: 3, Holds: &t.file, Takes: map[string]projection.Plan{
		log.ActionOpened: projection.Nothing, logline.ActionBeadCost: t.file.planCost,
	}, Added: true}
}

// Closing is a bead and when it was closed; At is zero for one not closed.
type Closing struct {
	ID string
	At time.Time
}

// Due returns the ids of the beads of the project, among closed, that are to be
// counted at now: those closed at least an hour before and not counted at that
// closing. They are ordered by closing, then id; nil when there is none.
func (t *Trends) Due(project string, closed []Closing, now time.Time) []string {
	counted := t.file.Projects[project]
	var due []Closing
	for _, c := range closed {
		if !c.At.IsZero() && !c.At.After(now.Add(-settle)) && !counted.has(c) {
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

// file is what the state file of the costs holds.
type file struct {
	// Projects is by the project's folder.
	Projects map[string]*projectCosts `json:"Projects"`
}

type projectCosts struct {
	// Beads holds what is known of each bead counted, by id.
	Beads map[string]beadCost `json:"Beads"`
}

// beadCost is what is held of a bead: what it took, or that it has no
// transcript.
type beadCost struct {
	// Spent is nil for a bead with none.
	*Spent

	ID       string    `json:"id"`
	ClosedAt time.Time `json:"closedAt"`
	None     bool      `json:"none,omitzero"`
}

// Spent is what a bead took. It is exported so that the state file can be read
// into the beadCost that embeds it.
type Spent struct {
	Title           string     `json:"title"`
	Type            string     `json:"type"`
	DeliveryMinutes *int       `json:"deliveryMinutes"`
	WorkingMinutes  int        `json:"workingMinutes"`
	Parent          *parent    `json:"parent,omitempty"`
	Roles           []roleCost `json:"roles"`
}

type parent struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type roleCost struct {
	tokens

	Role           string `json:"role"`
	Runs           int    `json:"runs"`
	WorkingMinutes int    `json:"workingMinutes"`
}

// tokens are what was taken of each kind, by all the models together.
type tokens struct {
	NewInput     int64 `json:"newInput"`
	WrittenInput int64 `json:"writtenInput"`
	CachedInput  int64 `json:"cachedInput"`
	Output       int64 `json:"output"`
}

// has reports whether the bead is counted at that closing. A nil p has none.
func (p *projectCosts) has(c Closing) bool {
	return p != nil && p.Beads[c.ID].ClosedAt.Equal(c.At)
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
	if d.Rule != logline.CostRule {
		return nil, nil
	}
	return func() { f.keep(d) }, nil
}

// keep puts what the line says in place of what was held of its bead, but for
// a bead with a cost that has no transcript any more: its cost stays.
func (f *file) keep(d logline.BeadCost) {
	p := f.Projects[d.Project]
	if p == nil {
		p = &projectCosts{Beads: map[string]beadCost{}}
		f.Projects[d.Project] = p
	}
	held := beadCost{ID: d.Bead, ClosedAt: d.ClosedAt, None: d.None}
	switch {
	case !d.None:
		held.Spent = spentOf(d)
	case p.Beads[d.Bead].Spent != nil:
		held.None, held.Spent = false, p.Beads[d.Bead].Spent
	}
	p.Beads[d.Bead] = held
}

// spentOf is what is held of the cost the line's data tells.
func spentOf(d logline.BeadCost) *Spent {
	roles := make([]roleCost, len(d.Roles))
	for i, r := range d.Roles {
		roles[i] = roleCost{tokens: tokensOf(r.Models), Role: r.Role, Runs: r.Runs, WorkingMinutes: r.WorkingMinutes}
	}
	return &Spent{Title: d.Title, Type: d.Type, DeliveryMinutes: d.DeliveryMinutes, WorkingMinutes: d.WorkingMinutes,
		Parent: (*parent)(d.Parent), Roles: roles}
}

// tokensOf adds up the tokens of the models.
func tokensOf(models map[string]logline.ModelTokens) tokens {
	var sum tokens
	for _, m := range models {
		sum.NewInput += m.FreshInputTokens - m.WrittenInputTokens
		sum.WrittenInput += m.WrittenInputTokens
		sum.CachedInput += m.CachedInputTokens
		sum.Output += m.OutputTokens
	}
	return sum
}
