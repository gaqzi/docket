// Whether the work got worse: a project's last stories against those before,
// by each metric and, for tokens, by each kind. It changes when the owner's
// sense of worse does.

package trend

import "slices"

const (
	// lastStories and storiesBefore are how many stories are compared with how
	// many before them, and fullStories how many that takes.
	lastStories   = 30
	storiesBefore = 90
	fullStories   = lastStories + storiesBefore
	// neededStories is the fewest stories that are compared.
	neededStories = 30
	// worseOver is the share over the typical one before that is worse.
	worseOver = 0.5
	// betterUnderOneIn is better: less than before by more than one part in it.
	betterUnderOneIn = 3
)

// The headings and the marks of a metric.
const (
	gotWorse = "Got worse"
	nominal  = "All systems nominal"
	tooEarly = "Too early to tell"

	worse     = "worse"
	better    = "better"
	notJudged = "not judged"
)

// Verdict is whether the work of a project got worse.
type Verdict struct {
	Heading string `json:"heading"`
	// Stories is how many the project has, Needed how many it takes to compare
	// and Full how many to compare all of lastStories with storiesBefore.
	Stories int `json:"stories"`
	Needed  int `json:"needed"`
	Full    int `json:"full"`
	// Last of the project's stories are compared with the Before before them,
	// both 0 with fewer than Needed.
	Last   int `json:"last,omitzero"`
	Before int `json:"before,omitzero"`
	// Lines has one for each metric, in order.
	Lines []Line `json:"lines"`
}

// Line is what one metric did.
type Line struct {
	Name string `json:"name"`
	Unit string `json:"unit"`
	// Have is how many of the project's stories have the metric.
	Have int `json:"have"`
	// Compared is nil when fewer than Needed have it.
	Compared *Comparison `json:"compared,omitzero"`
}

// Comparison is the typical story of the last group against that of the group
// before.
type Comparison struct {
	Typical float64 `json:"typical"`
	Was     float64 `json:"was"`
	// Change is in percent of Was, nil when that is 0.
	Change *float64 `json:"change,omitzero"`
	// Mark is "worse", "better", "not judged" or "".
	Mark string `json:"mark,omitzero"`
	// Kinds are the kinds of a metric of tokens.
	Kinds []Kind `json:"kinds,omitzero"`
}

// Kind is one kind of tokens in the two groups.
type Kind struct {
	Name    string  `json:"name"`
	Typical float64 `json:"typical"`
	Was     float64 `json:"was"`
	Worse   bool    `json:"worse,omitzero"`
}

// verdictOf is the verdict on the stories, oldest first, nil for none.
func verdictOf(stories []storyKept) *Verdict {
	if len(stories) == 0 {
		return nil
	}
	v := &Verdict{Heading: tooEarly, Stories: len(stories), Needed: neededStories, Full: fullStories}
	v.Last, v.Before = groupsOf(len(stories))
	for _, m := range metrics {
		line := lineFor(m, stories)
		if c := line.Compared; c != nil && c.Mark != notJudged {
			if c.Mark == worse {
				v.Heading = gotWorse
			} else if v.Heading == tooEarly {
				v.Heading = nominal
			}
		}
		v.Lines = append(v.Lines, line)
	}
	return v
}

// groupsOf is how many of n stories are the last, and how many the ones before
// them; both 0 when n is too few.
func groupsOf(n int) (last, before int) {
	if n < neededStories {
		return 0, 0
	}
	last = min(lastStories, n*lastStories/fullStories)
	return last, last * storiesBefore / lastStories
}

// having are the stories that have the metric, with the value each has, as they
// are ordered.
func having(m metric, stories []storyKept) ([]storyKept, []float64) {
	var have []storyKept
	var values []float64
	for _, s := range stories {
		if v, has := m.of(*s.Spent); has {
			have = append(have, s)
			values = append(values, v)
		}
	}
	return have, values
}

// lineFor compares the metric among the stories that have it.
func lineFor(m metric, stories []storyKept) Line {
	have, values := having(m, stories)
	line := Line{Name: m.name, Unit: m.unit, Have: len(values)}
	last, before := groupsOf(len(values))
	if last == 0 {
		return line
	}
	from, split := len(values)-last-before, len(values)-last
	c := &Comparison{Typical: median(values[split:]), Was: median(values[from:split])}
	if c.Was != 0 {
		change := (c.Typical - c.Was) / c.Was * 100
		c.Change = &change
	}
	switch {
	case m.unjudged || c.Was == 0:
		c.Mark = notJudged
	case isWorse(c.Typical, c.Was):
		c.Mark = worse
	case (c.Was-c.Typical)*betterUnderOneIn > c.Was:
		c.Mark = better
	}
	if m.kinds != nil {
		c.Kinds = kindsOf(m, have[split:], have[from:split])
	}
	line.Compared = c
	return line
}

// isWorse reports whether the typical one rose by more than worseOver; never
// from 0.
func isWorse(typical, was float64) bool {
	return was != 0 && typical-was > was*worseOver
}

// kindsOf compares each kind of the metric's tokens between the two groups.
func kindsOf(m metric, last, before []storyKept) []Kind {
	typical := func(group []storyKept, kind int) float64 {
		values := make([]float64, len(group))
		for i, s := range group {
			values[i] = m.kinds(*s.Spent)[kind]
		}
		return median(values)
	}
	kinds := make([]Kind, len(kindNames))
	for i, name := range kindNames {
		k := Kind{Name: name, Typical: typical(last, i), Was: typical(before, i)}
		k.Worse = isWorse(k.Typical, k.Was)
		kinds[i] = k
	}
	return kinds
}

// median is that of the values, which are left as they are.
func median(values []float64) float64 {
	sorted := slices.Sorted(slices.Values(values))
	return quantile(sorted, 0.5)
}
