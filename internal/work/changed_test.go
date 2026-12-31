package work_test

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"docket/internal/testsetup"
	"docket/internal/work"

	"github.com/stretchr/testify/require"
)

func TestScan_carries_the_records_session_full_project_path_and_state_text(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	session(t, sessions, os.Getpid(), cwd)
	testsetup.WriteFile(t, filepath.Join(cwd, ".dispatch/dk-9-x/work-status/dk-9"),
		record("working", "/p/docket", "Style guide", "build")+"state: running\n")

	got := scan(sessions)

	want := []work.Unit{{
		Unit: "dk-9", Project: "docket", Title: "Style guide", Standing: "working", Step: "build",
		Session: "s-" + strconv.Itoa(os.Getpid()), ProjectPath: "/p/docket", State: "running",
	}}
	require.Equal(t, want, got, "expected the unit to carry session, project path and state")
}

func TestChanged_compares_a_unit_with_the_last_logged_standing_of_its_project_and_unit(t *testing.T) {
	unit := work.Unit{Unit: "dk-9", Project: "docket", ProjectPath: "/p/docket", Standing: "working", State: "running", Step: "build", Why: "", Session: "s-1"}
	current := work.Standing{Unit: "dk-9", Project: "/p/docket", Standing: "working", State: "running"}
	key := [2]string{"/p/docket", "dk-9"}
	cases := []struct {
		name       string
		logged     map[[2]string]work.Standing
		unit       work.Unit
		wantChange bool
	}{
		{"no entry for the key", map[[2]string]work.Standing{}, unit, true},
		{"an entry for another project with the same unit id", map[[2]string]work.Standing{{"/p/other", "dk-9"}: current}, unit, true},
		{"the same standing, state and why", map[[2]string]work.Standing{key: current}, unit, false},
		{"only the step differs", map[[2]string]work.Standing{key: current}, withStep(unit, "review round 1"), false},
		{"the standing differs", map[[2]string]work.Standing{key: {Unit: "dk-9", Project: "/p/docket", Standing: "blocked", State: "running"}}, unit, true},
		{"the state differs", map[[2]string]work.Standing{key: {Unit: "dk-9", Project: "/p/docket", Standing: "working", State: "waiting"}}, unit, true},
		{"the why differs", map[[2]string]work.Standing{key: {Unit: "dk-9", Project: "/p/docket", Standing: "working", State: "running", Why: "1 question"}}, unit, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			standing, changed := work.Changed(c.logged, c.unit)

			require.Equal(t, c.wantChange, changed, "expected Changed to report whether the standing differs")
			require.Equal(t, current, standing, "expected the standing of the unit")
		})
	}
}

func withStep(u work.Unit, step string) work.Unit {
	u.Step = step
	return u
}

func TestStanding_leaves_out_the_fields_the_record_lacks(t *testing.T) {
	cases := []struct {
		name string
		in   work.Standing
		want string
	}{
		{"no project", work.Standing{Unit: "dk-9", Standing: "working"}, `{"unit":"dk-9","standing":"working"}`},
		{"only unit and project", work.Standing{Unit: "dk-9", Project: "/p/docket"}, `{"unit":"dk-9","project":"/p/docket"}`},
		{"every field", work.Standing{Unit: "dk-9", Project: "/p/docket", Standing: "blocked", State: "waiting on the human", Why: "1 question"},
			`{"unit":"dk-9","project":"/p/docket","standing":"blocked","state":"waiting on the human","why":"1 question"}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := json.Marshal(c.in)

			require.NoError(t, err, "expected the standing to marshal")
			require.Equal(t, c.want, string(got), "expected only the fields the record has")
		})
	}
}
