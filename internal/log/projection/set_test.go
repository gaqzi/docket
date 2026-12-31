package projection_test

import (
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"fmt"
	"testing"
	"time"

	"docket/internal/log"
	"docket/internal/log/projection"

	"github.com/stretchr/testify/require"
)

const (
	rung   = "bell.rung"
	struck = "gong.struck"
)

// line is a line of the kind rung; its seq is 5 unless a test says another.
func line() log.Line {
	return log.Line{Seq: 5, At: time.Date(2026, 3, 10, 8, 0, 0, 0, time.UTC), Session: "s1", Action: rung, Data: json.RawMessage(`{}`)}
}

func unchanged(l log.Line) (log.Line, error) { return l, nil }

// tracing is a plan that adds "plan <name>" to the trace when it is asked, and
// "change <name>" when its change runs.
func tracing(trace *[]string, name string) projection.Plan {
	return func(log.Line) (func(), error) {
		*trace = append(*trace, "plan "+name)
		return func() { *trace = append(*trace, "change "+name) }, nil
	}
}

func refusing(refusal error) projection.Plan {
	return func(log.Line) (func(), error) { return nil, refusal }
}

// taking is a projection of the name that takes rung by the plan.
func taking(name string, plan projection.Plan) projection.Projection {
	return projection.Projection{Name: name, Format: 1, Holds: &struct{}{}, Takes: map[string]projection.Plan{rung: plan}}
}

// seqs is what a set says it has taken.
type seqs struct {
	Set, Tides, Moons int
}

func seqsOf(set *projection.Set) seqs {
	of := map[string]int{}
	for _, f := range set.Files() {
		of[f.Name] = f.Seq
	}
	return seqs{Set: set.Seq(), Tides: of["tides"], Moons: of["moons"]}
}

// comeTo loads into the set a made-up state file for each of its projections, so
// that each has come to its seq in to, 0 for one not in it.
func comeTo(t *testing.T, set *projection.Set, to map[string]int) {
	t.Helper()
	texts := map[string][]byte{}
	last := 0
	for _, f := range set.Files() {
		texts[f.Name] = fmt.Appendf(nil, `{"format":1,"seq":%d,"state":{}}`, to[f.Name])
		last = max(last, to[f.Name])
	}

	usable, damaged, err := set.Load(texts, 0, last)

	require.NoError(t, err, "expected Load to read the made-up state files")
	require.True(t, usable, "expected Load to use the made-up state files, damaged: %v", damaged)
}

func TestSet_Projections_are_in_the_order_given(t *testing.T) {
	set := projection.New(unchanged, taking("tides", projection.Nothing), taking("moons", projection.Nothing), taking("comets", projection.Nothing))

	got := set.Files()

	require.Equal(t, []string{"tides", "moons", "comets"}, names(got), "expected the names of Files()")
}

func names(files []projection.Contents) []string {
	var names []string
	for _, f := range files {
		names = append(names, f.Name)
	}
	return names
}

func TestSet_Apply_runs_before_then_every_plan_then_the_changes(t *testing.T) {
	var trace []string
	before := func(l log.Line) (log.Line, error) {
		trace = append(trace, "before")
		return l, nil
	}
	set := projection.New(before, taking("tides", tracing(&trace, "tides")), taking("moons", tracing(&trace, "moons")))

	err := set.Apply(line())

	require.NoError(t, err, "expected Apply to take the line")
	require.Equal(t, []string{"before", "plan tides", "plan moons", "change tides", "change moons"}, trace, "expected the order of Apply")
}

func TestSet_Apply_gives_the_plans_the_line_before_filled_in(t *testing.T) {
	before := func(l log.Line) (log.Line, error) {
		l.Data = json.RawMessage(`{"filled":true}`)
		return l, nil
	}
	var got string
	set := projection.New(before, taking("tides", func(l log.Line) (func(), error) {
		got = string(l.Data)
		return nil, nil
	}))

	err := set.Apply(line())

	require.NoError(t, err, "expected Apply to take the line")
	require.Equal(t, `{"filled":true}`, got, "expected the data the plan got")
}

func TestSet_Apply_asks_no_plan_for_a_line_before_refuses(t *testing.T) {
	var trace []string
	refusal := log.Refuse(log.Conflict, "not this one")
	before := func(log.Line) (log.Line, error) {
		trace = append(trace, "before")
		return log.Line{}, refusal
	}
	set := projection.New(before, taking("tides", tracing(&trace, "tides")))

	err := set.Apply(line())

	require.ErrorIs(t, err, refusal, "expected Apply to give the refusal of before")
	require.Equal(t, []string{"before"}, trace, "expected what Apply ran")
}

func TestSet_a_refused_line_changes_nothing(t *testing.T) {
	first := &log.RefusalError{Kind: log.Conflict, Text: "the moon is new"}
	second := &log.RefusalError{Kind: log.NotFound, Text: "no such comet"}
	refuse := func(log.Line) (log.Line, error) { return log.Line{}, first }
	cases := []struct {
		name   string
		tell   func(*projection.Set, log.Line) error
		before func(log.Line) (log.Line, error)
		moons  projection.Plan
		comets projection.Plan
	}{
		{"Apply of a line before refuses", (*projection.Set).Apply, refuse, projection.Nothing, projection.Nothing},
		{"Check of a line before refuses", (*projection.Set).Check, refuse, projection.Nothing, projection.Nothing},
		{"Apply gives the first refusal in the order of the list", (*projection.Set).Apply, unchanged, refusing(first), refusing(second)},
		{"Check gives the first refusal in the order of the list", (*projection.Set).Check, unchanged, refusing(first), refusing(second)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var trace []string
			set := projection.New(c.before,
				taking("tides", tracing(&trace, "tides")), taking("moons", c.moons), taking("comets", c.comets))

			err := c.tell(set, line())

			require.Equal(t, first, err, "expected the refusal of the line")
			require.NotContains(t, trace, "change tides", "expected no change")
			require.Equal(t, seqs{}, seqsOf(set), "expected no seq to move")
		})
	}
}

func TestSet_Check_of_a_line_it_would_take_changes_nothing(t *testing.T) {
	var trace []string
	set := projection.New(unchanged, taking("tides", tracing(&trace, "tides")))

	err := set.Check(line())

	require.NoError(t, err, "expected Check to accept the line")
	require.Equal(t, []string{"plan tides"}, trace, "expected Check to run no change")
	require.Equal(t, seqs{}, seqsOf(set), "expected no seq to move")
}

func TestSet_an_unknown_kind_is_refused(t *testing.T) {
	unknown := &log.RefusalError{Kind: log.Invalid, Text: `unknown action "gong.struck"`}
	refusal := &log.RefusalError{Kind: log.Conflict, Text: "the moon is new"}
	accepting := func(log.Line) (func(), error) { return func() {}, nil }
	cases := []struct {
		name  string
		tell  func(*projection.Set, log.Line) error
		every projection.Plan
		want  *log.RefusalError
	}{
		{"by Apply when nobody takes it", (*projection.Set).Apply, nil, unknown},
		{"by Check when nobody takes it", (*projection.Set).Check, nil, unknown},
		{"when only an Every takes it", (*projection.Set).Apply, accepting, unknown},
		{"after the plans, so that the refusal of one comes first", (*projection.Set).Apply, refusing(refusal), refusal},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tides := taking("tides", projection.Nothing)
			tides.Every = c.every
			set := projection.New(unchanged, tides)
			l := line()
			l.Action = struck

			err := c.tell(set, l)

			require.Equal(t, c.want, err, "expected the refusal of the line")
			require.Equal(t, seqs{}, seqsOf(set), "expected no seq to move")
		})
	}
}

func TestSet_Apply_tells_Every_the_kinds_Takes_does_not_hold(t *testing.T) {
	cases := []struct {
		name string
		kind string
		want []string
	}{
		{"a kind in Takes goes to its plan alone", rung, []string{"plan taken", "change taken"}},
		{"a kind another takes goes to Every", struck, []string{"plan every", "plan moons", "change every", "change moons"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var trace []string
			tides := taking("tides", tracing(&trace, "taken"))
			tides.Every = tracing(&trace, "every")
			moons := projection.Projection{Name: "moons", Takes: map[string]projection.Plan{struck: tracing(&trace, "moons")}}
			set := projection.New(unchanged, tides, moons)
			l := line()
			l.Action = c.kind

			err := set.Apply(l)

			require.NoError(t, err, "expected Apply to take the line")
			require.Equal(t, c.want, trace, "expected who was told")
		})
	}
}

func TestSet_Apply_tells_a_projection_only_a_line_it_has_not_taken(t *testing.T) {
	told := []string{"plan tides", "change tides"}
	cases := []struct {
		name string
		seq  int
		want []string
		seqs seqs
	}{
		{"a line before its seq is not told, and its kind counts as taken", 3, nil, seqs{Set: 3, Tides: 4}},
		{"the line at its seq is not told, and its kind counts as taken", 4, nil, seqs{Set: 4, Tides: 4}},
		{"the line after its seq is told", 5, told, seqs{Set: 5, Tides: 5}},
		{"a line with seq 0 is new to it", 0, told, seqs{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var trace []string
			set := projection.New(unchanged, taking("tides", tracing(&trace, "tides")))
			comeTo(t, set, map[string]int{"tides": 4})
			l := line()
			l.Seq = c.seq

			err := set.Apply(l)

			require.NoError(t, err, "expected Apply to take the line")
			require.Equal(t, c.want, trace, "expected what the projection was told")
			require.Equal(t, c.seqs, seqsOf(set), "expected the seqs after the line")
		})
	}
}

func TestSet_Apply_tells_the_second_a_line_the_first_has_taken(t *testing.T) {
	var trace []string
	set := projection.New(unchanged, taking("tides", tracing(&trace, "tides")), taking("moons", tracing(&trace, "moons")))
	comeTo(t, set, map[string]int{"tides": 7})

	err := set.Apply(line())

	require.NoError(t, err, "expected Apply to take the line")
	require.Equal(t, []string{"plan moons", "change moons"}, trace, "expected who was told")
	require.Equal(t, seqs{Set: 5, Tides: 7, Moons: 5}, seqsOf(set), "expected the seqs after the line")
}

func TestSet_Apply_has_the_seq_of_the_line_when_the_first_change_runs(t *testing.T) {
	var set *projection.Set
	var got int
	set = projection.New(unchanged, taking("tides", func(log.Line) (func(), error) {
		return func() { got = set.Seq() }, nil
	}))

	err := set.Apply(line())

	require.NoError(t, err, "expected Apply to take the line")
	require.Equal(t, 5, got, "expected Seq() during the change")
}

func TestSet_Apply_moves_the_seq_of_a_projection_only_for_a_change(t *testing.T) {
	noChange := func(log.Line) (func(), error) { return nil, nil }
	cases := []struct {
		name  string
		moons projection.Plan
		want  seqs
	}{
		{"a plan that gives a change moves it", func(log.Line) (func(), error) { return func() {}, nil }, seqs{Set: 5, Tides: 5, Moons: 5}},
		{"a plan that gives none leaves it", noChange, seqs{Set: 5, Tides: 5, Moons: 2}},
		{"Nothing, whose change does nothing, moves it", projection.Nothing, seqs{Set: 5, Tides: 5, Moons: 5}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			set := projection.New(unchanged, taking("tides", projection.Nothing), taking("moons", c.moons))
			comeTo(t, set, map[string]int{"moons": 2})

			err := set.Apply(line())

			require.NoError(t, err, "expected Apply to take the line")
			require.Equal(t, c.want, seqsOf(set), "expected the seqs after the line")
		})
	}
}

func TestSet_hands_on_the_time_and_session_as_a_file_gives_them_back_only_on_Apply(t *testing.T) {
	zone := time.FixedZone("", 2*60*60)
	given := line()
	given.At = time.Date(2026, 3, 10, 8, 0, 0, 0, time.UTC).In(zone)
	given.Session = "a\xff\xfeb"
	read := line()
	read.Session = "a\uFFFD\uFFFDb"
	cases := []struct {
		name string
		tell func(*projection.Set, log.Line) error
		want log.Line
	}{
		{"Apply hands on UTC and one U+FFFD for each invalid byte", (*projection.Set).Apply, read},
		{"Check hands on the line as it is", (*projection.Set).Check, given},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got []log.Line
			before := func(l log.Line) (log.Line, error) {
				got = append(got, l)
				return l, nil
			}
			set := projection.New(before, taking("tides", func(l log.Line) (func(), error) {
				got = append(got, l)
				return nil, nil
			}))

			err := c.tell(set, given)

			require.NoError(t, err, "expected the line to be accepted")
			require.Equal(t, []log.Line{c.want, c.want}, got, "expected the lines before and the plan got")
		})
	}
}

func TestNothing_refuses_data_that_is_not_a_JSON_object(t *testing.T) {
	cases := []struct {
		name string
		data string
	}{
		{"a list", `[1]`},
		{"a text", `"a"`},
		{"broken JSON", `{`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			l := line()
			l.Data = json.RawMessage(c.data)

			_, err := projection.Nothing(l)

			want := &log.RefusalError{Kind: log.Invalid, Text: notAnObject(t, c.data)}
			require.Equal(t, want, err, "expected Nothing to refuse %s", c.data)
		})
	}
}

// notAnObject is the refusal text for a line of the kind rung with the data,
// with the error in the words of the toolchain's JSON package.
func notAnObject(t *testing.T, data string) string {
	t.Helper()
	var object map[string]any
	err := jsonv2.Unmarshal([]byte(data), &object)
	require.Error(t, err, "expected %s not to decode into an object", data)
	return "data of bell.rung is not valid: " + err.Error()
}
