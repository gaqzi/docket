package work_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"testing"
	"time"

	"docket/internal/log"
	"docket/internal/log/projection"
	"docket/internal/logline"
	"docket/internal/work"

	"github.com/stretchr/testify/require"
)

// newUnits returns a Units and the Set that tells it lines.
func newUnits() (*work.Units, *projection.Set) {
	u := work.NewUnits()
	unchanged := func(l log.Line) (log.Line, error) { return l, nil }
	return u, projection.New(unchanged, u.Projection())
}

func unitsLine(seq int, action, data string) log.Line {
	return log.Line{Seq: seq, At: time.Date(2026, 3, 10, 8, 0, 0, 0, time.UTC), Session: "s1", Action: action, Data: jsontext.Value(data)}
}

// told returns a Units that was told a line of the action for each data, in
// order.
func told(t *testing.T, action string, data ...string) (*work.Units, *projection.Set) {
	t.Helper()
	u, set := newUnits()
	for i, d := range data {
		require.NoError(t, set.Apply(unitsLine(i+1, action, d)), "setup: apply %s %s", action, d)
	}
	return u, set
}

func left(project, unit string) log.Entry {
	return log.Entry{Action: logline.ActionUnitLeft, Data: logline.UnitLeft{Project: project, Unit: unit}}
}

func noneFound(string, string) bool { return false }

func TestUnits_Standings_holds_every_field_of_each_unit_by_project_and_unit(t *testing.T) {
	u, _ := told(t, logline.ActionStatus,
		`{"unit":"dk-1","project":"/work/tides","standing":"blocked","state":"waiting","why":"1 question"}`,
		`{"unit":"dk-2","project":"/work/tides","standing":"working"}`,
		`{"unit":"dk-1","project":"/work/moon","standing":"done"}`)

	got := u.Standings()

	require.Equal(t, map[[2]string]work.Standing{
		{"/work/tides", "dk-1"}: {Unit: "dk-1", Project: "/work/tides", Standing: "blocked", State: "waiting", Why: "1 question"},
		{"/work/tides", "dk-2"}: {Unit: "dk-2", Project: "/work/tides", Standing: "working"},
		{"/work/moon", "dk-1"}:  {Unit: "dk-1", Project: "/work/moon", Standing: "done"},
	}, got, "expected the standing of each unit")
}

func TestUnits_Standings_holds_what_the_later_status_line_of_a_unit_says(t *testing.T) {
	u, _ := told(t, logline.ActionStatus,
		`{"unit":"dk-1","project":"/work/tides","standing":"blocked","why":"1 question"}`,
		`{"unit":"dk-1","project":"/work/tides","standing":"done"}`)

	got := u.Standings()

	require.Equal(t, map[[2]string]work.Standing{
		{"/work/tides", "dk-1"}: {Unit: "dk-1", Project: "/work/tides", Standing: "done"},
	}, got, "expected the later standing alone")
}

func TestUnits_Standings_leaves_out_a_status_whose_fields_are_not_text(t *testing.T) {
	u, _ := told(t, logline.ActionStatus,
		`{"unit":"dk-1","project":"/work/tides","standing":7}`,
		`{"unit":"dk-2","project":"/work/tides","standing":"done"}`)

	got := u.Standings()

	require.Equal(t, map[[2]string]work.Standing{
		{"/work/tides", "dk-2"}: {Unit: "dk-2", Project: "/work/tides", Standing: "done"},
	}, got, "expected only the standing whose fields are text")
}

func TestUnits_Over_takes_out_a_unit_whose_status_fields_are_not_text(t *testing.T) {
	u, _ := told(t, logline.ActionStatus, `{"unit":"dk-1","project":"/work/tides","standing":7}`)

	got := u.Over(noneFound)

	require.Equal(t, []log.Entry{left("/work/tides", "dk-1")}, got, "expected the unit to leave")
}

func TestUnits_without_a_line_holds_no_standing_and_nothing_over(t *testing.T) {
	u := work.NewUnits()

	standings, over := u.Standings(), u.Over(noneFound)

	require.Equal(t, map[[2]string]work.Standing{}, standings, "expected no standing")
	require.Empty(t, over, "expected nothing over")
}

func TestUnits_a_unit_left_line_takes_out_the_unit_of_its_project_alone(t *testing.T) {
	u, set := told(t, logline.ActionStatus,
		`{"unit":"dk-1","project":"/work/tides"}`,
		`{"unit":"dk-2","project":"/work/tides"}`,
		`{"unit":"dk-1","project":"/work/moon"}`)

	require.NoError(t, set.Apply(unitsLine(4, logline.ActionUnitLeft, `{"project":"/work/tides","unit":"dk-1"}`)), "expected Apply to take the line")

	require.Equal(t, []log.Entry{left("/work/moon", "dk-1"), left("/work/tides", "dk-2")}, u.Over(noneFound), "expected the other two units")
}

func TestUnits_Standings_reads_a_status_logged_with_a_name_twice(t *testing.T) {
	u, _ := told(t, logline.ActionStatus, `{"unit":"dk-1","project":"/work/tides","standing":"working","standing":"done"}`)

	got := u.Standings()

	require.Equal(t, map[[2]string]work.Standing{{"/work/tides", "dk-1"}: {Unit: "dk-1", Project: "/work/tides", Standing: "done"}}, got,
		"expected the last of the two to count")
}

func TestUnits_keep_no_project_in_their_state_file_once_its_last_unit_has_left(t *testing.T) {
	u, set := told(t, logline.ActionStatus, `{"unit":"dk-1","project":"/work/tides"}`)
	require.NoError(t, set.Apply(unitsLine(2, logline.ActionUnitLeft, `{"project":"/work/tides","unit":"dk-1"}`)), "expected Apply to take the line")

	got, err := json.Marshal(u.Projection().Holds)

	require.NoError(t, err, "expected what the state file holds to encode")
	require.JSONEq(t, `{"Statuses":{}}`, string(got), "expected no project left")
}

func TestUnits_a_log_opened_line_changes_nothing(t *testing.T) {
	u, set := told(t, logline.ActionStatus, `{"unit":"dk-1","project":"/work/tides"}`)

	require.NoError(t, set.Apply(unitsLine(2, log.ActionOpened, `{"unit":"dk-2","project":"/work/tides"}`)), "expected Apply to take the line")

	require.Equal(t, []log.Entry{left("/work/tides", "dk-1")}, u.Over(noneFound), "expected the unit as before")
}

func TestUnits_a_line_with_data_that_does_not_fit_it_is_refused_and_changes_nothing(t *testing.T) {
	cases := []struct {
		name   string
		action string
		data   string
	}{
		{"a status with a number as its unit", logline.ActionStatus, `{"unit":1,"project":"/work/tides"}`},
		{"a unit.left with a number as its project", logline.ActionUnitLeft, `{"unit":"dk-1","project":7}`},
		{"a log.opened that is not an object", log.ActionOpened, `[]`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			u, set := told(t, logline.ActionStatus, `{"unit":"dk-1","project":"/work/tides"}`)

			err := set.Apply(unitsLine(2, c.action, c.data))

			var refusal *log.RefusalError
			require.ErrorAs(t, err, &refusal, "expected Apply to refuse %s", c.name)
			require.Equal(t, log.Invalid, refusal.Kind, "expected the data refused as invalid")
			require.Equal(t, []log.Entry{left("/work/tides", "dk-1")}, u.Over(noneFound), "expected the unit as before")
		})
	}
}

// nineUnits returns a Units with three units in each of three projects, told in
// neither their order.
func nineUnits(t *testing.T) *work.Units {
	t.Helper()
	var data []string
	for _, project := range []string{"/work/c", "/work/a", "/work/b"} {
		for _, unit := range []string{"dk-2", "dk-3", "dk-1"} {
			data = append(data, `{"unit":"`+unit+`","project":"`+project+`"}`)
		}
	}
	u, _ := told(t, logline.ActionStatus, data...)
	return u
}

func TestUnits_Over_orders_the_units_not_found_by_project_then_unit(t *testing.T) {
	u := nineUnits(t)

	got := u.Over(noneFound)

	require.Equal(t, []log.Entry{
		left("/work/a", "dk-1"), left("/work/a", "dk-2"), left("/work/a", "dk-3"),
		left("/work/b", "dk-1"), left("/work/b", "dk-2"), left("/work/b", "dk-3"),
		left("/work/c", "dk-1"), left("/work/c", "dk-2"), left("/work/c", "dk-3"),
	}, got, "expected every unit, by project then unit")
}

func TestUnits_Over_leaves_out_each_unit_that_is_found_by_its_project_and_unit(t *testing.T) {
	u := nineUnits(t)
	found := map[[2]string]bool{{"/work/a", "dk-2"}: true, {"/work/c", "dk-1"}: true}

	got := u.Over(func(project, unit string) bool { return found[[2]string{project, unit}] })

	require.Equal(t, []log.Entry{
		left("/work/a", "dk-1"), left("/work/a", "dk-3"),
		left("/work/b", "dk-1"), left("/work/b", "dk-2"), left("/work/b", "dk-3"),
		left("/work/c", "dk-2"), left("/work/c", "dk-3"),
	}, got, "expected the units not found")
}
