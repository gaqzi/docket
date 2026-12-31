// Whether a project's work got worse: which stories are compared, what each
// metric and each kind of token is said to have done, and the heading.

package trend_test

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/trend"
)

// taken is what one story of a test took. A role with no tokens at all has no
// run. delivery under 0 is a story never started.
type taken struct {
	minutes, delivery int
	agents, main      kinds
}

// kinds are tokens of each kind.
type kinds struct{ new, written, read, output int }

// usual is what a story of the background took.
var usual = taken{minutes: 40, delivery: 60, agents: kinds{read: 8_000_000}, main: kinds{read: 6_000_000}}

// but is usual, as changed.
func but(change func(*taken)) taken {
	s := usual
	change(&s)
	return s
}

// some is n stories that took the same.
type some struct {
	n    int
	each taken
}

// closedInTurn are the bead.cost lines of the shop's stories, closed an hour
// apart in the order given, all before today.
func closedInTurn(groups ...some) []string { return closedIn("/work/shop", groups...) }

// closedIn is closedInTurn for the project of the folder.
func closedIn(folder string, groups ...some) []string {
	var lines []string
	at := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	for _, g := range groups {
		for range g.n {
			at = at.Add(time.Hour)
			rest := `,"workingMinutes":` + strconv.Itoa(g.each.minutes) + `,"roles":[` + rolesOf(g.each) + `]`
			if g.each.delivery >= 0 {
				rest += `,"deliveryMinutes":` + strconv.Itoa(g.each.delivery)
			}
			lines = append(lines, spent(folder, fmt.Sprintf("al-%03d", len(lines)), at.Format(time.RFC3339), rest))
		}
	}
	return lines
}

func rolesOf(s taken) string {
	roles := ""
	for _, r := range []struct {
		kinds

		name string
	}{{s.agents, "green"}, {s.main, "main"}} {
		if r.kinds == (kinds{}) {
			continue
		}
		if roles != "" {
			roles += ","
		}
		roles += fmt.Sprintf(`{"role":%q,"runs":1,"workingMinutes":1,"purposes":[],"models":{"opus":{"freshInputTokens":%d,`+
			`"writtenInputTokens":%d,"cachedInputTokens":%d,"outputTokens":%d}}}`, r.name, r.new+r.written, r.written, r.read, r.output)
	}
	return roles
}

// said is the heading, then each metric's line and the lines of its kinds.
func said(t *testing.T, v *trend.Verdict) []string {
	t.Helper()
	require.NotNil(t, v, "expected a verdict")
	lines := []string{v.Heading}
	for _, l := range v.Lines {
		if l.Compared == nil {
			lines = append(lines, fmt.Sprintf("%s: %d have it", l.Name, l.Have))
			continue
		}
		c := l.Compared
		lines = append(lines, fmt.Sprintf("%s: %.0f was %.0f %s", l.Name, c.Typical, c.Was, c.Mark))
		for _, k := range c.Kinds {
			worse := ""
			if k.Worse {
				worse = " worse"
			}
			lines = append(lines, fmt.Sprintf("  %s %.0f to %.0f%s", k.Name, k.Was, k.Typical, worse))
		}
	}
	return lines
}

func TestTrends_Overview_compares_the_last_stories_with_those_before(t *testing.T) {
	got := overview(t, "", time.UTC, closedInTurn(
		some{90, usual},
		some{30, but(func(s *taken) { s.agents.read = 13_000_000 })})...)

	require.JSONEq(t, `{"heading":"Got worse","stories":120,"needed":30,"full":120,"last":30,"before":90,"lines":[
		{"name":"Working time","unit":"minutes","have":120,"compared":{"typical":40,"was":40,"change":0}},
		{"name":"Agents' tokens","unit":"tokens","have":120,"compared":{"typical":13000000,"was":8000000,"change":62.5,"mark":"worse","kinds":[
			{"name":"new input","typical":0,"was":0},{"name":"written to the cache","typical":0,"was":0},
			{"name":"read from it","typical":13000000,"was":8000000,"worse":true},{"name":"output","typical":0,"was":0}]}},
		{"name":"Main session's tokens","unit":"tokens","have":120,"compared":{"typical":6000000,"was":6000000,"change":0,"kinds":[
			{"name":"new input","typical":0,"was":0},{"name":"written to the cache","typical":0,"was":0},
			{"name":"read from it","typical":6000000,"was":6000000},{"name":"output","typical":0,"was":0}]}},
		{"name":"Delivery time","unit":"minutes","have":120,"compared":{"typical":60,"was":60,"change":0,"mark":"not judged"}}]}`,
		encoded(t, got.Verdict), "expected the verdict")
}

// lineOf is the heading and the line of the metric, with those of its kinds.
func lineOf(t *testing.T, v *trend.Verdict, metric string) []string {
	t.Helper()
	all := said(t, v)
	for i, line := range all[1:] {
		if !strings.HasPrefix(line, metric+":") {
			continue
		}
		end := i + 2
		for end < len(all) && strings.HasPrefix(all[end], "  ") {
			end++
		}
		return append([]string{all[0]}, all[i+1:end]...)
	}
	return nil
}

func TestTrends_Overview_judges_each_metric(t *testing.T) {
	tests := []struct {
		name   string
		lines  []string
		metric string
		want   []string
	}{
		{
			name:   "exactly half above is not worse, neither for the metric nor its kind",
			lines:  closedInTurn(some{90, usual}, some{30, but(func(s *taken) { s.agents.read = 12_000_000 })}),
			metric: "Agents' tokens",
			want: []string{"All systems nominal", "Agents' tokens: 12000000 was 8000000 ",
				"  new input 0 to 0", "  written to the cache 0 to 0", "  read from it 8000000 to 12000000", "  output 0 to 0"},
		},
		{
			name:   "a kind that had nothing before is not worse, whatever it has now",
			lines:  closedInTurn(some{90, usual}, some{30, but(func(s *taken) { s.agents.new = 1000 })}),
			metric: "Agents' tokens",
			want: []string{"All systems nominal", "Agents' tokens: 8001000 was 8000000 ",
				"  new input 0 to 1000", "  written to the cache 0 to 0", "  read from it 8000000 to 8000000", "  output 0 to 0"},
		},
		{
			name:   "exactly a third below is not better",
			lines:  closedInTurn(some{90, but(func(s *taken) { s.minutes = 30 })}, some{30, but(func(s *taken) { s.minutes = 20 })}),
			metric: "Working time",
			want:   []string{"All systems nominal", "Working time: 20 was 30 "},
		},
		{
			name:   "more than a third below is better",
			lines:  closedInTurn(some{90, but(func(s *taken) { s.minutes = 30 })}, some{30, but(func(s *taken) { s.minutes = 19 })}),
			metric: "Working time",
			want:   []string{"All systems nominal", "Working time: 19 was 30 better"},
		},
		{
			name:   "delivery time is never judged",
			lines:  closedInTurn(some{90, usual}, some{30, but(func(s *taken) { s.delivery = 600 })}),
			metric: "Delivery time",
			want:   []string{"All systems nominal", "Delivery time: 600 was 60 not judged"},
		},
		{
			name: "a kind that grew within a steady total is worse and the heading is not",
			lines: closedInTurn(
				some{90, but(func(s *taken) { s.agents = kinds{written: 500_000, read: 7_500_000} })},
				some{30, but(func(s *taken) { s.agents = kinds{written: 1_000_000, read: 7_000_000} })}),
			metric: "Agents' tokens",
			want: []string{"All systems nominal", "Agents' tokens: 8000000 was 8000000 ",
				"  new input 0 to 0", "  written to the cache 500000 to 1000000 worse", "  read from it 7500000 to 7000000", "  output 0 to 0"},
		},
		{
			name:   "a median before of 0 is not judged",
			lines:  closedInTurn(some{90, but(func(s *taken) { s.minutes = 0 })}, some{30, usual}),
			metric: "Working time",
			want:   []string{"All systems nominal", "Working time: 40 was 0 not judged"},
		},
		{
			name: "a metric too few stories have is not compared, and the others are",
			lines: closedInTurn(some{118, but(func(s *taken) { s.main = kinds{} })},
				some{2, usual}),
			metric: "Main session's tokens",
			want:   []string{"All systems nominal", "Main session's tokens: 2 have it"},
		},
		{
			name: "the groups of a metric are of the stories that have it",
			lines: closedInTurn(some{30, usual}, some{40, but(func(s *taken) { s.delivery = -1 })},
				some{8, but(func(s *taken) { s.delivery = 90 })}),
			metric: "Delivery time",
			want:   []string{"All systems nominal", "Delivery time: 90 was 60 not judged"},
		},
		{
			name: "of 30 the last 7 with the 21 before, the two oldest left out",
			lines: closedInTurn(some{12, but(func(s *taken) { s.minutes = 100 })},
				some{11, but(func(s *taken) { s.minutes = 10 })}, some{7, but(func(s *taken) { s.minutes = 10 })}),
			metric: "Working time",
			want:   []string{"All systems nominal", "Working time: 10 was 10 "},
		},
		{
			name:   "under 30 it is too early to tell",
			lines:  closedInTurn(some{29, usual}),
			metric: "Working time",
			want:   []string{"Too early to tell", "Working time: 29 have it"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := overview(t, "", time.UTC, tt.lines...)

			require.Equal(t, tt.want, lineOf(t, got.Verdict, tt.metric), "expected the heading and the line")
		})
	}
}

func TestTrends_Overview_says_how_many_stories_are_compared(t *testing.T) {
	tests := []struct {
		name  string
		lines []string
		want  []int
	}{
		{name: "of 97 the last 24 with the 72 before", lines: closedInTurn(some{97, usual}), want: []int{97, 24, 72}},
		{name: "of more than 120 the last 30 with the 90 before", lines: closedInTurn(some{130, usual}), want: []int{130, 30, 90}},
		{name: "of 29 none", lines: closedInTurn(some{29, usual}), want: []int{29, 0, 0}},
		{
			name:  "of those closed by yesterday alone",
			lines: append(closedInTurn(some{29, usual}), worked("al-900", "2026-03-03T08:00:00Z", 1)),
			want:  []int{29, 0, 0},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := overview(t, "", time.UTC, tt.lines...)

			require.NotNil(t, got.Verdict, "expected a verdict")
			require.Equal(t, tt.want, []int{got.Verdict.Stories, got.Verdict.Last, got.Verdict.Before}, "expected the numbers")
		})
	}
}

func TestTrends_Overview_says_worse_from_just_over_half_above(t *testing.T) {
	got := overview(t, "", time.UTC, closedInTurn(
		some{90, usual},
		some{30, but(func(s *taken) { s.agents.read = 12_000_002 })})...)

	require.Equal(t, []string{"Got worse", "Agents' tokens: 12000002 was 8000000 worse",
		"  new input 0 to 0", "  written to the cache 0 to 0", "  read from it 8000000 to 12000002 worse", "  output 0 to 0"},
		lineOf(t, got.Verdict, "Agents' tokens"), "expected it to be worse")
}
