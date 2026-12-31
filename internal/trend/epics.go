// Which epics were built as one: their cost is seen apart from the stories',
// as no child of theirs has one of its own.

package trend

import (
	"cmp"
	"slices"
	"time"
)

// BuiltEpic is an epic that was built as one.
type BuiltEpic struct {
	ID             string `json:"id"`
	Title          string `json:"title"`
	WorkingMinutes int    `json:"workingMinutes"`
	// Tokens are those of all kinds, of all roles, main included.
	Tokens int64 `json:"tokens"`
}

// builtAsOne are the epics of the project of the folder that have a cost, none
// of whose children has one, and that closed on one of the days, as those of
// zone; the last closed first and then by id.
func (t *Trends) builtAsOne(folder string, days []string, zone *time.Location) []BuiltEpic {
	p := t.file.Projects[folder]
	if p == nil {
		return nil
	}
	parents := map[string]bool{}
	for _, b := range p.Beads {
		if b.Spent != nil && b.Parent != nil {
			parents[b.Parent.ID] = true
		}
	}
	var found []beadCost
	for _, b := range p.Beads {
		if b.Spent != nil && b.Type == "epic" && !parents[b.ID] && slices.Contains(days, b.ClosedAt.In(zone).Format(time.DateOnly)) {
			found = append(found, b)
		}
	}
	slices.SortFunc(found, func(a, b beadCost) int {
		return cmp.Or(b.ClosedAt.Compare(a.ClosedAt), cmp.Compare(a.ID, b.ID))
	})
	var epics []BuiltEpic
	for _, b := range found {
		all, _ := tokensRun(b.Roles, func(string) bool { return true })
		epics = append(epics, BuiltEpic{ID: b.ID, Title: b.Title, WorkingMinutes: b.WorkingMinutes, Tokens: all.total()})
	}
	return epics
}
