// The stories a session that discusses Trends is told of, and what of each.

package trend

import (
	"cmp"
	"slices"
	"strings"
)

// discussed is the most stories told of.
const discussed = 10

// Discussion is what a session that discusses Trends is told of beside the
// verdict.
type Discussion struct {
	// Latest says that too few stories were compared to tell, so that Stories
	// are the latest, the last closed first. Else they are those of the last
	// group whose agents took most tokens, the most first.
	Latest bool `json:"latest,omitzero"`
	// Of is how many the last group has, 0 with Latest.
	Of      int         `json:"of,omitzero"`
	Stories []Discussed `json:"stories"`
}

// Discussed is what one story to discuss took.
type Discussed struct {
	ID             string `json:"id"`
	Title          string `json:"title"`
	WorkingMinutes int    `json:"workingMinutes"`
	// AgentsTokens and MainTokens are those of all kinds, 0 for none.
	AgentsTokens int64 `json:"agentsTokens,omitzero"`
	MainTokens   int64 `json:"mainTokens,omitzero"`
	// Roles are those of its agents, the most tokens first.
	Roles []DiscussedRole `json:"roles,omitzero"`
}

// DiscussedRole is what the agents of one role took of a story.
type DiscussedRole struct {
	// Role is named without what stands before its ":".
	Role   string `json:"role"`
	Runs   int    `json:"runs"`
	Tokens int64  `json:"tokens"`
}

// discussionOf is what to discuss of the verdict on the stories, oldest first,
// nil with no verdict.
func discussionOf(v *Verdict, stories []storyKept) *Discussion {
	if v == nil {
		return nil
	}
	latest := v.Heading == tooEarly
	group := stories
	if !latest {
		group = stories[len(stories)-v.Last:]
	}
	var listed []Discussed
	for _, s := range slices.Backward(group) {
		listed = append(listed, discussedOf(s.ID, *s.Spent))
	}
	d := &Discussion{Latest: latest}
	if !latest {
		d.Of = v.Last
		slices.SortStableFunc(listed, func(a, b Discussed) int { return cmp.Compare(b.AgentsTokens, a.AgentsTokens) })
	}
	d.Stories = listed[:min(discussed, len(listed))]
	return d
}

func discussedOf(id string, s Spent) Discussed {
	d := Discussed{ID: id, Title: s.Title, WorkingMinutes: s.WorkingMinutes}
	for _, r := range s.Roles {
		total := r.total()
		if r.Role == mainRole {
			d.MainTokens += total
			continue
		}
		d.AgentsTokens += total
		d.Roles = append(d.Roles, DiscussedRole{Role: roleName(r.Role), Runs: r.Runs, Tokens: total})
	}
	slices.SortFunc(d.Roles, func(a, b DiscussedRole) int {
		return cmp.Or(cmp.Compare(b.Tokens, a.Tokens), cmp.Compare(a.Role, b.Role))
	})
	return d
}

// roleName is the role without what stands before its ":".
func roleName(role string) string { return role[strings.LastIndex(role, ":")+1:] }
