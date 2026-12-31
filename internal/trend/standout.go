// Which stories stand out: those that took far more than usual. It changes when
// the owner's sense of "far more" does.

package trend

import (
	"cmp"
	"slices"
)

// standsOutOver is how many times the usual one a story takes more than to
// stand out.
const standsOutOver = 2

// Standout is a story that stands out.
type Standout struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// By is the metric it stands out most by, and Times how many times the
	// usual one it took of that.
	By    string  `json:"by"`
	Times float64 `json:"times"`
	// Numbers has one for each metric a story can stand out by that it has and
	// that was compared, in the order of the metrics.
	Numbers []Number `json:"numbers"`
	// Roles are those of its agents, the most tokens first.
	Roles []DiscussedRole `json:"roles,omitzero"`
}

// Number is what a story took of one metric, beside what was usual.
type Number struct {
	Name string `json:"name"`
	// Unit is "minutes" or "tokens".
	Unit  string  `json:"unit"`
	Value float64 `json:"value"`
	// Usual is the median of the group before.
	Usual float64 `json:"usual"`
	// Over is set when the story stands out by this metric.
	Over bool `json:"over,omitzero"`
}

// standOuts are the stories of the last group of a metric that took over
// standsOutOver times what was usual before, each once, the most times over
// first and then the later closed first. stories are oldest first and v is the
// verdict on them, nil for none.
func standOuts(v *Verdict, stories []storyKept) []Standout {
	if v == nil {
		return nil
	}
	// most holds, by id, how many times the usual one a story took, of the
	// metric it did so most of, which by names.
	most, by := map[string]float64{}, map[string]string{}
	// over holds the metrics each story stands out by.
	over := map[string][]string{}
	for i, m := range metrics {
		compared := v.Lines[i].Compared
		// Nothing is some times over 0.
		if !m.standsOut || compared == nil || compared.Was == 0 {
			continue
		}
		have, values := having(m, stories)
		last, _ := groupsOf(len(have))
		for j := len(have) - last; j < len(have); j++ {
			id, times := have[j].ID, values[j]/compared.Was
			if times <= standsOutOver {
				continue
			}
			over[id] = append(over[id], m.name)
			if times > most[id] {
				most[id], by[id] = times, m.name
			}
		}
	}
	var found []Standout
	for _, s := range slices.Backward(stories) {
		if times, stands := most[s.ID]; stands {
			found = append(found, Standout{ID: s.ID, Title: s.Title, By: by[s.ID], Times: times,
				Numbers: numbersOf(v, *s.Spent, over[s.ID]), Roles: discussedOf(s.ID, *s.Spent).Roles})
		}
	}
	slices.SortStableFunc(found, func(a, b Standout) int { return cmp.Compare(b.Times, a.Times) })
	return found
}

// numbersOf are the story's numbers beside the usual ones of the verdict; over
// names the metrics it stands out by.
func numbersOf(v *Verdict, s Spent, over []string) []Number {
	var numbers []Number
	for i, m := range metrics {
		compared := v.Lines[i].Compared
		if !m.standsOut || compared == nil {
			continue
		}
		if value, has := m.of(s); has {
			numbers = append(numbers, Number{Name: m.name, Unit: m.unit, Value: value, Usual: compared.Was, Over: slices.Contains(over, m.name)})
		}
	}
	return numbers
}
