package work_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"docket/internal/work"
)

func TestScan_carries_the_records_session_full_project_path_and_state_text(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	session(t, sessions, os.Getpid(), cwd)
	writeFile(t, filepath.Join(cwd, ".dispatch/dk-9-x/work-status/dk-9"),
		record("working", "/p/docket", "Style guide", "build")+"state: running\n")

	got := work.Scan(sessions)

	want := []work.Unit{{
		Unit: "dk-9", Project: "docket", Title: "Style guide", Standing: "working", Step: "build",
		Session: "s-" + itoa(os.Getpid()), ProjectPath: "/p/docket", State: "running",
	}}
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("expected the unit to carry session, project path and state\nwant %#v\ngot  %#v", want, got)
	}
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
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

			if changed != c.wantChange {
				t.Fatalf("expected changed %v, got %v", c.wantChange, changed)
			}
			if !reflect.DeepEqual(current, standing) {
				t.Fatalf("expected the standing of the unit\nwant %#v\ngot  %#v", current, standing)
			}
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

			if err != nil {
				t.Fatal(err)
			}
			if c.want != string(got) {
				t.Fatalf("expected %s, got %s", c.want, got)
			}
		})
	}
}
