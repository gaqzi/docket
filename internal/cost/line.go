// What the runs of a bead add up to.

package cost

import (
	"cmp"
	"slices"
	"time"
)

// longestPause is the longest gap between two rows that is still work.
const longestPause = 5 * time.Minute

// Line reads the transcripts of the bead id, or of no bead when id is empty,
// that were changed after changedAfter. found is false when there is none, as
// for a bead that is not closed or not among those given to Find. skipped names
// the transcripts read that have rows that are not JSON. It fails, naming the
// file, when a transcript cannot be read, or Find could not read its meta file
// or found it not to be JSON; a transcript gone since Find cannot be read.
func (t *Transcripts) Line(id string, changedAfter time.Time) (line Line, found bool, skipped []Skipped, err error) {
	bead := t.beads[id]
	if id != "" && bead.Closed.IsZero() {
		return Line{}, false, nil, nil
	}
	var runs []run
	for _, one := range t.byBead[id] {
		read, ok, err := readRun(one, changedAfter)
		if err != nil {
			return Line{}, false, nil, err
		}
		if !ok {
			continue
		}
		runs = append(runs, read)
		if read.skipped > 0 {
			skipped = append(skipped, Skipped{File: read.path, Rows: read.skipped})
		}
	}
	if len(runs) == 0 {
		return Line{}, false, nil, nil
	}
	return lineOf(bead, runs), true, skipped, nil
}

// lineOf is the line of a bead, or of no bead for the zero Bead.
func lineOf(bead Bead, runs []run) Line {
	// The roles and their purposes are listed as their first runs started.
	for _, r := range runs {
		slices.SortFunc(r.times, time.Time.Compare)
	}
	slices.SortFunc(runs, func(a, b run) int {
		return cmp.Or(slices.CompareFunc(a.times[:min(len(a.times), 1)], b.times[:min(len(b.times), 1)], time.Time.Compare),
			cmp.Compare(a.path, b.path))
	})
	var times []time.Time
	var roles []string
	byRole := map[string][]run{}
	models := map[string]Tokens{}
	for _, r := range runs {
		times = append(times, r.times...)
		if _, seen := byRole[r.role]; !seen {
			roles = append(roles, r.role)
		}
		byRole[r.role] = append(byRole[r.role], r)
		addTokens(models, r.messages)
	}
	slices.SortFunc(times, time.Time.Compare)
	line := Line{Bead: bead.ID, WorkingMinutes: minutes(working(times)), Models: models}
	for _, role := range roles {
		line.Roles = append(line.Roles, roleOf(role, byRole[role]))
	}
	if bead.ID == "" {
		return line
	}
	line.Title, line.Type, line.ClosedAt = &bead.Title, &bead.Type, &bead.Closed
	if !bead.Started.IsZero() {
		line.DeliveryMinutes = new(minutes(bead.Closed.Sub(bead.Started)))
	}
	return line
}

// roleOf adds up the runs of one role, whose times are in order.
func roleOf(name string, runs []run) Role {
	role := Role{Role: name, Runs: len(runs), Purposes: []string{}, Models: map[string]Tokens{}}
	var worked time.Duration
	for _, r := range runs {
		worked += working(r.times)
		if r.purpose != "" && !slices.Contains(role.Purposes, r.purpose) {
			role.Purposes = append(role.Purposes, r.purpose)
		}
		addTokens(role.Models, r.messages)
	}
	role.WorkingMinutes = minutes(worked)
	return role
}

// addTokens adds what the messages took to each model's tokens, leaving out a
// message that took nothing.
func addTokens(models map[string]Tokens, messages map[string]usage) {
	for _, m := range messages {
		if m.tokens == (Tokens{}) {
			continue
		}
		models[m.model] = models[m.model].plus(m.tokens)
	}
}

// plus is both taken together.
func (t Tokens) plus(more Tokens) Tokens {
	t.OutputTokens += more.OutputTokens
	t.FreshInputTokens += more.FreshInputTokens
	t.CachedInputTokens += more.CachedInputTokens
	t.WrittenInputTokens += more.WrittenInputTokens
	return t
}

// working is the sum of the gaps of at most longestPause between times in order.
func working(times []time.Time) time.Duration {
	var sum time.Duration
	for i := 1; i < len(times); i++ {
		if gap := times[i].Sub(times[i-1]); gap <= longestPause {
			sum += gap
		}
	}
	return sum
}

// minutes rounds a span to whole minutes.
func minutes(span time.Duration) int {
	return int(span.Round(time.Minute) / time.Minute)
}
