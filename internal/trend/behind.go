// What a change may come from: the work that was compared, so that a worse way
// of working can be told from other work.

package trend

import (
	"cmp"
	"slices"
)

// Behind is what may be behind the verdict.
type Behind struct {
	// Last is the work of the last group and Before that of the group before.
	Last   Work `json:"last"`
	Before Work `json:"before"`
	// Epic is the parent many of the last group have, nil for none.
	Epic *Epic `json:"epic,omitzero"`
	// Rose are the roles whose tokens a story rose most, the most first; none
	// unless the metric of the agents is worse.
	Rose []Rise `json:"rose,omitzero"`
}

// Work is how many stories of each kind a group has.
type Work struct {
	Features int `json:"features"`
	Bugs     int `json:"bugs"`
	Tasks    int `json:"tasks"`
}

// behindOf is what may be behind the verdict on the stories, oldest first; nil
// with no verdict or nothing compared.
func behindOf(v *Verdict, stories []storyKept) *Behind {
	if v == nil || v.Last == 0 {
		return nil
	}
	split := len(stories) - v.Last
	last := stories[split:]
	return &Behind{Last: workOf(last), Before: workOf(stories[split-v.Before : split]), Epic: epicOf(last), Rose: rose(v, stories)}
}

// workOf counts the stories by kind.
func workOf(stories []storyKept) Work {
	var w Work
	for _, s := range stories {
		switch s.Type {
		case "feature", "story":
			w.Features++
		case "bug":
			w.Bugs++
		default:
			w.Tasks++
		}
	}
	return w
}

// Epic is the parent that many stories of a group have.
type Epic struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// Stories is how many of the group have it.
	Stories int `json:"stories"`
}

// epicOf is the parent the most of the stories have, when that is a third of
// them or more, and of two with as many the one whose story closed last; nil
// for none. stories are oldest first.
func epicOf(stories []storyKept) *Epic {
	have := map[string]int{}
	for _, s := range stories {
		if s.Parent != nil {
			have[s.Parent.ID]++
		}
	}
	var most *Epic
	for _, s := range slices.Backward(stories) {
		if s.Parent == nil {
			continue
		}
		n := have[s.Parent.ID]
		if n*3 >= len(stories) && (most == nil || n > most.Stories) {
			most = &Epic{ID: s.Parent.ID, Title: s.Parent.Title, Stories: n}
		}
	}
	return most
}

// namedRoles is the most roles named as having risen.
const namedRoles = 3

// Rise is what a role took a story in the two groups, as means.
type Rise struct {
	Role string  `json:"role"`
	Was  float64 `json:"was"`
	Mean float64 `json:"mean"`
}

// rose are the roles whose tokens a story rose most between the groups that the
// agents' metric was compared by, the most first and then by name; none unless
// that metric is worse. stories are oldest first and v is the verdict on them.
func rose(v *Verdict, stories []storyKept) []Rise {
	i := slices.IndexFunc(metrics, func(m metric) bool { return m.byRoles })
	compared := v.Lines[i].Compared
	if compared == nil || compared.Mark != worse {
		return nil
	}
	have, _ := having(metrics[i], stories)
	last, before := groupsOf(len(have))
	split := len(have) - last
	was, now := roleMeans(have[split-before:split]), roleMeans(have[split:])
	var rises []Rise
	for role, mean := range now {
		if mean > was[role] {
			rises = append(rises, Rise{Role: role, Was: was[role], Mean: mean})
		}
	}
	slices.SortFunc(rises, func(a, b Rise) int {
		return cmp.Or(cmp.Compare(b.Mean-b.Was, a.Mean-a.Was), cmp.Compare(a.Role, b.Role))
	})
	return rises[:min(namedRoles, len(rises))]
}

// roleMeans is the tokens of each agents' role, by name, divided by the number
// of the stories.
func roleMeans(stories []storyKept) map[string]float64 {
	means := map[string]float64{}
	for _, s := range stories {
		for _, r := range s.Roles {
			if r.Role != mainRole {
				means[roleName(r.Role)] += float64(r.total())
			}
		}
	}
	// Summed before divided, so that whole means come out whole.
	for role := range means {
		means[role] /= float64(len(stories))
	}
	return means
}
