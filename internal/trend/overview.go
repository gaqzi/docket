// What the Trends section shows of the stories kept, as of a time: one project,
// its days up to the one asked, its stories on them and how each of those days
// spread.

package trend

import (
	"cmp"
	"maps"
	"path/filepath"
	"slices"
	"time"
)

// shownDays is the most days shown.
const shownDays = 14

// Overview is what the Trends section shows.
type Overview struct {
	ShownDay

	// Project is the name of the project shown, the last part of Folder; blank
	// when no project has a story.
	Project string `json:"project,omitzero"`
	Folder  string `json:"folder,omitzero"`
	// Projects are the names of the projects with a story, of any day, each
	// once, in order.
	Projects []string `json:"projects"`
	// Verdict is whether its work got worse, by all its stories up to the end of
	// the day shown; nil when it has none.
	Verdict *Verdict `json:"verdict,omitzero"`
	// Discuss is what a session that discusses it is told of, nil with no
	// story.
	Discuss *Discussion `json:"discuss,omitzero"`
	// StandOut are the stories that took far more than usual, the one that
	// stands out most first.
	StandOut []Standout `json:"standOut,omitzero"`
	// StandOutFactor is how many times the usual one a story takes more than to
	// stand out.
	StandOutFactor float64 `json:"standOutFactor"`
	// Days are the days of the charts, oldest first and last the day shown, each
	// as 2006-01-02; none before the first story.
	Days []string `json:"days"`
	// Metrics are all that Trends follows, in order.
	Metrics []Series `json:"metrics"`
	// Stories are the project's stories of those days, in the order they closed
	// and then by id.
	Stories []Story `json:"stories"`
	// Behind is what may be behind the verdict, nil when nothing is compared.
	Behind *Behind `json:"behind,omitzero"`
	// BuiltAsOne are the epics built as one that closed on the days shown, the
	// last closed first. No metric takes them in.
	BuiltAsOne []BuiltEpic `json:"builtAsOne,omitzero"`
	// OthersWorse are the names of the other projects that got worse by the end
	// of the day shown, in order.
	OthersWorse []string `json:"othersWorse,omitzero"`
}

// Series is one metric over the days shown.
type Series struct {
	Name string `json:"name"`
	// Unit is "minutes" or "tokens".
	Unit string `json:"unit"`
	// Days has the spread of each day shown, nil for a day with no value.
	Days []*Spread `json:"days"`
}

// Spread is how the values of one day's stories lie.
type Spread struct {
	// Typical is the median.
	Typical float64 `json:"typical"`
	// Middle is the middle half, and Most all but the top and bottom tenth; both
	// nil for a day with one value.
	Middle *Range `json:"middle,omitzero"`
	Most   *Range `json:"most,omitzero"`
}

// Range is from one value to another.
type Range struct {
	From float64 `json:"from"`
	To   float64 `json:"to"`
}

// Story is a bead with a logged cost whose type is neither epic nor decision.
type Story struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// Day and Time are when it closed, as 2006-01-02 and 15:04.
	Day  string `json:"day"`
	Time string `json:"time"`
	// Values has its value of each metric, nil where it has none.
	Values []*float64 `json:"values"`
}

// storyKept is a story of the kept costs.
type storyKept struct {
	beadCost

	folder string
}

// Overview returns what is shown at now of the project of the name for the day
// asked, with the days those of zone: its stories closed up to the end of that
// day. With no name it is the project whose story closed last by then, and of
// two of one name too.
func (t *Trends) Overview(name, day string, now time.Time, zone *time.Location) (Overview, error) {
	shownDay, err := dayAsked(day, now.In(zone))
	if err != nil {
		return Overview{}, err
	}
	last := shownDay.Format(time.DateOnly)
	// Oldest first, so that the last is the one that closed last.
	var earlier []storyKept
	var names []string
	all := t.stories()
	for _, s := range all {
		names = append(names, filepath.Base(s.folder))
		if s.ClosedAt.In(zone).Format(time.DateOnly) <= last {
			earlier = append(earlier, s)
		}
	}
	slices.Sort(names)
	shown := Overview{Project: name, Projects: slices.Compact(names), StandOutFactor: standsOutOver}
	for _, s := range slices.Backward(earlier) {
		if name == "" || filepath.Base(s.folder) == name {
			shown.Project, shown.Folder = filepath.Base(s.folder), s.folder
			break
		}
	}
	var first time.Time
	if i := slices.IndexFunc(all, func(s storyKept) bool { return s.folder == shown.Folder }); i >= 0 {
		first = all[i].ClosedAt.In(zone)
	}
	shown.ShownDay = shownDayOf(shownDay, now.In(zone), first)
	// Before the others are left out of earlier.
	shown.OthersWorse = othersWorse(shown.Project, earlier)
	earlier = slices.DeleteFunc(earlier, func(s storyKept) bool { return s.folder != shown.Folder })
	shown.Verdict = verdictOf(earlier)
	shown.Discuss = discussionOf(shown.Verdict, earlier)
	shown.StandOut = standOuts(shown.Verdict, earlier)
	shown.Behind = behindOf(shown.Verdict, earlier)
	if len(earlier) > 0 {
		shown.Days = daysUpTo(shownDay, earlier[0].ClosedAt.In(zone))
	}
	shown.BuiltAsOne = t.builtAsOne(shown.Folder, shown.Days, zone)
	for _, s := range earlier {
		closed := s.ClosedAt.In(zone)
		if day := closed.Format(time.DateOnly); day >= shown.Days[0] {
			shown.Stories = append(shown.Stories, Story{ID: s.ID, Title: s.Title, Day: day, Time: closed.Format("15:04"),
				Values: valuesOf(*s.Spent)})
		}
	}
	for i, m := range metrics {
		shown.Metrics = append(shown.Metrics, seriesOf(m, i, shown.Days, shown.Stories))
	}
	return shown, nil
}

// stories are the stories of all projects, by closing, then id, then folder.
func (t *Trends) stories() []storyKept {
	var all []storyKept
	for _, folder := range slices.Sorted(maps.Keys(t.file.Projects)) {
		for _, b := range t.file.Projects[folder].Beads {
			if b.Spent != nil && b.Type != "epic" && b.Type != "decision" {
				all = append(all, storyKept{beadCost: b, folder: folder})
			}
		}
	}
	slices.SortFunc(all, func(a, b storyKept) int {
		return cmp.Or(a.ClosedAt.Compare(b.ClosedAt), cmp.Compare(a.ID, b.ID), cmp.Compare(a.folder, b.folder))
	})
	return all
}

// daysUpTo are the days from that of first up to last, a calendar day, at most
// shownDays.
func daysUpTo(last, first time.Time) []string {
	from := noonOf(first)
	if oldest := last.AddDate(0, 0, 1-shownDays); from.Before(oldest) {
		from = oldest
	}
	var days []string
	for day := from; !day.After(last); day = day.AddDate(0, 0, 1) {
		days = append(days, day.Format(time.DateOnly))
	}
	return days
}

func valuesOf(s Spent) []*float64 {
	values := make([]*float64, len(metrics))
	for i, m := range metrics {
		if v, has := m.of(s); has {
			values[i] = &v
		}
	}
	return values
}

// seriesOf is the spreads of the metric, the i-th, over the days.
func seriesOf(m metric, i int, days []string, stories []Story) Series {
	of := map[string][]float64{}
	for _, s := range stories {
		if v := s.Values[i]; v != nil {
			of[s.Day] = append(of[s.Day], *v)
		}
	}
	series := Series{Name: m.name, Unit: m.unit}
	for _, day := range days {
		series.Days = append(series.Days, spreadOf(of[day]))
	}
	return series
}

// spreadOf is how the values lie, nil for none.
func spreadOf(values []float64) *Spread {
	if len(values) == 0 {
		return nil
	}
	slices.Sort(values)
	spread := &Spread{Typical: quantile(values, 0.5)}
	if len(values) > 1 {
		spread.Middle = &Range{From: quantile(values, 0.25), To: quantile(values, 0.75)}
		spread.Most = &Range{From: quantile(values, 0.1), To: quantile(values, 0.9)}
	}
	return spread
}

// quantile reads the value that the share of the sorted values lie below, by
// linear interpolation between the two nearest.
func quantile(sorted []float64, share float64) float64 {
	at := share * float64(len(sorted)-1)
	below := int(at)
	if below == len(sorted)-1 {
		return sorted[below]
	}
	return sorted[below] + (at-float64(below))*(sorted[below+1]-sorted[below])
}
