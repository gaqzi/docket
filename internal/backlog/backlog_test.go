package backlog_test

import (
	"encoding/json/v2"
	"testing"

	"docket/internal/backlog"

	"github.com/stretchr/testify/require"
)

// open is an open bead as bd list gives it.
func open(id string, priority int) backlog.Listed {
	return backlog.Listed{ID: id, Status: "open", Priority: priority}
}

// shownOpen is what the backlog shows of open(id, priority).
func shownOpen(id string, priority int) backlog.Bead {
	return backlog.Bead{ID: id, Status: "open", Priority: priority, Labels: []string{}}
}

func TestUnclosed_orders_by_priority_then_id(t *testing.T) {
	listed := []backlog.Listed{
		open("dk-a", 4), open("dk-n", 2), open("dk-m", 2), open("dk-k", 2), open("dk-h", 2),
		open("dk-a9", 1), open("dk-a10", 1), open("dk-g", 2), open("dk-f", 2), open("dk-e", 2),
		open("dk-d", 2), open("dk-c", 2), open("dk-b", 3), open("dk-y", 0), open("dk-x", 0),
	}

	got := backlog.Unclosed(listed)

	require.Equal(t, []backlog.Bead{
		shownOpen("dk-x", 0), shownOpen("dk-y", 0), shownOpen("dk-a10", 1), shownOpen("dk-a9", 1),
		shownOpen("dk-c", 2), shownOpen("dk-d", 2), shownOpen("dk-e", 2), shownOpen("dk-f", 2),
		shownOpen("dk-g", 2), shownOpen("dk-h", 2), shownOpen("dk-k", 2), shownOpen("dk-m", 2),
		shownOpen("dk-n", 2), shownOpen("dk-b", 3), shownOpen("dk-a", 4),
	}, got, "expected the order of Unclosed()")
}

func TestUnclosed_leaves_out(t *testing.T) {
	for name, tc := range map[string]struct {
		status string
		labels []string
		want   []backlog.Bead
	}{
		"a closed bead":                 {status: "closed", labels: nil, want: []backlog.Bead{}},
		"a feedback bead":               {status: "open", labels: []string{"area:kelp", "feedback"}, want: []backlog.Bead{}},
		"a ruling bead":                 {status: "open", labels: []string{"area:kelp", "ruling"}, want: []backlog.Bead{}},
		"no bead for a label like them": {status: "open", labels: []string{"feedback:uncovered", "rulings"}, want: []backlog.Bead{{ID: "dk-a1", Status: "open", Labels: []string{"feedback:uncovered", "rulings"}}}},
		"no bead in progress":           {status: "in_progress", labels: nil, want: []backlog.Bead{{ID: "dk-a1", Status: "in_progress", Labels: []string{}}}},
	} {
		t.Run(name, func(t *testing.T) {
			got := backlog.Unclosed([]backlog.Listed{{ID: "dk-a1", Status: tc.status, Labels: tc.labels}})

			require.Equal(t, tc.want, got, "expected the beads of Unclosed()")
		})
	}
}

func TestUnclosed_carries_over_every_field(t *testing.T) {
	listed := []backlog.Listed{{ID: "dk-a1.2", Title: "Mend the net", Status: "blocked", Priority: 3,
		Type: "task", Parent: "dk-a1", Labels: []string{"area:kelp", "ready:dispatch"}}}

	got := backlog.Unclosed(listed)

	require.Equal(t, []backlog.Bead{{ID: "dk-a1.2", Title: "Mend the net", Status: "blocked", Priority: 3,
		Type: "task", Parent: "dk-a1", Labels: []string{"area:kelp", "ready:dispatch"}, Ready: false}},
		got, "expected the bead of Unclosed()")
}

func TestUnclosed_of_nothing_is_an_empty_list(t *testing.T) {
	got := backlog.Unclosed(nil)

	require.Equal(t, []backlog.Bead{}, got, "expected an empty list, not nil, from Unclosed()")
}

func TestMarkReady_needs_the_label_and_bd_ready(t *testing.T) {
	labelled := []string{"area:kelp", "ready:dispatch"}
	for name, tc := range map[string]struct {
		labels []string
		was    bool
		ready  string
		want   bool
	}{
		"takes a labelled bead bd lists":            {labels: labelled, was: false, ready: `[{"id":"dk-zz"},{"id":"dk-a1"}]`, want: true},
		"refuses a labelled bead bd does not list":  {labels: labelled, was: false, ready: `[{"id":"dk-zz"}]`, want: false},
		"refuses a listed bead without the label":   {labels: []string{"area:kelp"}, was: false, ready: `[{"id":"dk-a1"}]`, want: false},
		"refuses a listed bead with a longer label": {labels: []string{"ready:dispatch-later"}, was: false, ready: `[{"id":"dk-a1"}]`, want: false},
		"goes by the beads' label, not bd ready's":  {labels: []string{}, was: false, ready: `[{"id":"dk-a1","labels":["ready:dispatch"]}]`, want: false},
		"unsets a bead that bd no longer lists":     {labels: labelled, was: true, ready: `[]`, want: false},
		"unsets a listed bead that lost the label":  {labels: []string{}, was: true, ready: `[{"id":"dk-a1"}]`, want: false},
	} {
		t.Run(name, func(t *testing.T) {
			beads := []backlog.Bead{{ID: "dk-a1", Labels: tc.labels, Ready: tc.was}}

			got, err := backlog.MarkReady(beads, []byte(tc.ready))

			require.NoError(t, err, "expected MarkReady() to read the list")
			require.Equal(t, []backlog.Bead{{ID: "dk-a1", Labels: tc.labels, Ready: tc.want}}, got, "expected the beads of MarkReady()")
		})
	}
}

func TestMarkReady_tells_which_beads_await_their_stories(t *testing.T) {
	waiting := []string{"area:kelp", "ready:define"}
	for name, tc := range map[string]struct {
		labels []string
		ready  string
		want   bool
	}{
		"takes a labelled bead bd lists":           {labels: waiting, ready: `[{"id":"dk-a1"}]`, want: true},
		"refuses a labelled bead bd does not list": {labels: waiting, ready: `[{"id":"dk-zz"}]`, want: false},
		"refuses a listed bead without the label":  {labels: []string{"ready:defined"}, ready: `[{"id":"dk-a1"}]`, want: false},
	} {
		t.Run(name, func(t *testing.T) {
			beads := []backlog.Bead{{ID: "dk-a1", Labels: tc.labels}}

			got, err := backlog.MarkReady(beads, []byte(tc.ready))

			require.NoError(t, err, "expected MarkReady() to read the list")
			require.Equal(t, []backlog.Bead{{ID: "dk-a1", Labels: tc.labels, AwaitsStories: tc.want}}, got, "expected the beads of MarkReady()")
		})
	}
}

func TestMarkReady_leaves_its_input_as_it_was(t *testing.T) {
	beads := []backlog.Bead{{ID: "dk-a1", Labels: []string{"ready:dispatch"}}}

	_, err := backlog.MarkReady(beads, []byte(`[{"id":"dk-a1"}]`))

	require.NoError(t, err, "expected MarkReady() to read the list")
	require.Equal(t, []backlog.Bead{{ID: "dk-a1", Labels: []string{"ready:dispatch"}}}, beads, "expected MarkReady() to change a copy")
}

func TestMarkReady_keeps_an_empty_list_a_list(t *testing.T) {
	got, err := backlog.MarkReady([]backlog.Bead{}, []byte(`[]`))

	require.NoError(t, err, "expected MarkReady() to read the list")
	require.Equal(t, []backlog.Bead{}, got, "expected an empty list, not nil, from MarkReady()")
}

func TestMarkReady_refuses_text_that_is_no_list(t *testing.T) {
	_, err := backlog.MarkReady([]backlog.Bead{{ID: "dk-a1"}}, []byte(`{"id":"dk-a1"}`))

	require.ErrorContains(t, err, "parsing bd ready output: ", "expected MarkReady() to refuse an object")
}

func TestTaken(t *testing.T) {
	for name, tc := range map[string]struct {
		standings []string
		want      bool
	}{
		"is not so with no unit":                    {standings: []string{}, want: false},
		"is not so with one landed unit":            {standings: []string{"landed"}, want: false},
		"is so with a done unit":                    {standings: []string{"done"}, want: true},
		"is so with a landed unit beside a working": {standings: []string{"landed", "working"}, want: true},
	} {
		t.Run(name, func(t *testing.T) {
			got := backlog.Taken(tc.standings)

			require.Equal(t, tc.want, got, "expected the answer of Taken()")
		})
	}
}

func TestParseListed_reads_every_field_by_its_name(t *testing.T) {
	text := `[{"id":"dk-a1.2","title":"Mend the net","status":"open","priority":3,` +
		`"issue_type":"task","parent":"dk-a1","labels":["area:kelp"]}]`

	got, err := backlog.ParseListed([]byte(text))

	require.NoError(t, err, "expected ParseListed() to read the list")
	require.Equal(t, []backlog.Listed{{ID: "dk-a1.2", Title: "Mend the net", Status: "open", Priority: 3,
		Type: "task", Parent: "dk-a1", Labels: []string{"area:kelp"}}}, got, "expected the beads of ParseListed()")
}

func TestParseListed_refuses_text_that_is_no_list(t *testing.T) {
	_, err := backlog.ParseListed([]byte(`{"id":"dk-a1"}`))

	require.ErrorContains(t, err, "parsing bd list output: ", "expected ParseListed() to refuse an object")
}

func TestParseListed_reads_a_title_that_is_not_UTF_8_and_passes_over_what_it_does_not_know(t *testing.T) {
	got, err := backlog.ParseListed([]byte("[{\"id\":\"dk-a1\",\"title\":\"Mend\xffit\",\"owner\":\"you\"}]"))

	require.NoError(t, err, "expected ParseListed() to read the list")
	require.Equal(t, []backlog.Listed{{ID: "dk-a1", Title: "Mend\uFFFDit"}}, got, "expected U+FFFD for the byte")
}

func TestParseListed_refuses_a_bead_with_a_name_twice(t *testing.T) {
	_, err := backlog.ParseListed([]byte(`[{"id":"dk-a1","id":"dk-b2"}]`))

	require.ErrorContains(t, err, "parsing bd list output: ", "expected ParseListed() to refuse the list")
}

func TestByID(t *testing.T) {
	for name, tc := range map[string]struct {
		beads []backlog.Listed
		want  map[string]backlog.Listed
	}{
		"holds each bead by its id, closed ones too": {
			beads: []backlog.Listed{{ID: "dk-a1", Status: "open"}, {ID: "dk-b2", Status: "closed"}},
			want:  map[string]backlog.Listed{"dk-a1": {ID: "dk-a1", Status: "open"}, "dk-b2": {ID: "dk-b2", Status: "closed"}},
		},
		"keeps the last of an id listed twice": {
			beads: []backlog.Listed{{ID: "dk-a1", Status: "open"}, {ID: "dk-a1", Status: "closed"}},
			want:  map[string]backlog.Listed{"dk-a1": {ID: "dk-a1", Status: "closed"}},
		},
		"is empty for an empty list": {beads: []backlog.Listed{}, want: map[string]backlog.Listed{}},
		"is empty, not nil, for nil": {beads: nil, want: map[string]backlog.Listed{}},
	} {
		t.Run(name, func(t *testing.T) {
			got := backlog.ByID(tc.beads)

			require.Equal(t, tc.want, got, "expected the beads of ByID()")
		})
	}
}

func TestProjects(t *testing.T) {
	for name, tc := range map[string]struct {
		known              []string
		prefixes, failures map[string]string
		want               []string
	}{
		"keeps those with a prefix or a failed lookup": {
			known:    []string{"/work/bay", "/work/kelp", "/work/moon", "/work/reef"},
			prefixes: map[string]string{"/work/kelp": "kp", "/work/moon": ""},
			failures: map[string]string{"/work/reef": "bd failed", "/work/moon": ""},
			want:     []string{"/work/kelp", "/work/reef"},
		},
		"adds none that is not known": {
			known:    []string{"/work/kelp"},
			prefixes: map[string]string{"/work/kelp": "kp", "/work/moon": "mn"},
			failures: map[string]string{"/work/reef": "bd failed"},
			want:     []string{"/work/kelp"},
		},
		"orders by directory name before path": {
			known:    []string{"/a/tides", "/b/reef", "/c/moon", "/d/kelp"},
			prefixes: map[string]string{"/a/tides": "td", "/b/reef": "rf", "/c/moon": "mn", "/d/kelp": "kp"},
			failures: nil,
			want:     []string{"/d/kelp", "/c/moon", "/b/reef", "/a/tides"},
		},
		"orders one name by path and lists each once": {
			known:    []string{"/c/kelp", "/a/kelp", "/b/kelp", "/c/kelp", "/a/kelp"},
			prefixes: map[string]string{"/a/kelp": "ka", "/b/kelp": "kb", "/c/kelp": "kc"},
			failures: nil,
			want:     []string{"/a/kelp", "/b/kelp", "/c/kelp"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			got := backlog.Projects(tc.known, tc.prefixes, tc.failures)

			require.Equal(t, tc.want, got, "expected the projects of Projects()")
		})
	}
}

func TestNameStarts_names_only_where_a_session_can_start(t *testing.T) {
	sections := []backlog.Section{
		{Project: "/work/kelp", Name: "kelp"},
		{Project: "/work/moon", Name: "moon"},
		{Project: "/work/reef", Name: "reef"},
	}
	startable := map[string]bool{"/work/kelp": true, "/work/reef": true}

	backlog.NameStarts(sections, func(project string) bool { return startable[project] })

	require.Equal(t, []backlog.Section{
		{Project: "/work/kelp", Name: "kelp", StartAs: "kelp"},
		{Project: "/work/moon", Name: "moon"},
		{Project: "/work/reef", Name: "reef", StartAs: "reef"},
	}, sections, "expected the sections NameStarts() named")
}

func TestSection_as_JSON(t *testing.T) {
	for name, tc := range map[string]struct {
		section backlog.Section
		want    string
	}{
		"has every field in order, and not what bd listed": {
			section: backlog.Section{Project: "/work/kelp", Name: "kelp", StartAs: "kelp-start",
				Beads: []backlog.Bead{{ID: "dk-a1", Labels: []string{}}}, Error: "no list", ReadyError: "no ready",
				Listed: map[string]backlog.Listed{"dk-a1": {ID: "dk-a1", Title: "Mend the net"}}},
			want: `{"project":"/work/kelp","name":"kelp","startAs":"kelp-start",` +
				`"beads":[{"id":"dk-a1","title":"","status":"","priority":0,"type":"","labels":[],"ready":false}],` +
				`"error":"no list","readyError":"no ready"}`,
		},
		"leaves out what is blank": {
			section: backlog.Section{Project: "/work/kelp", Name: "kelp", StartAs: "", Beads: []backlog.Bead{},
				Error: "", ReadyError: "", Listed: map[string]backlog.Listed{}},
			want: `{"project":"/work/kelp","name":"kelp","beads":[]}`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := json.Marshal(tc.section)

			require.NoError(t, err, "expected the section to marshal")
			require.Equal(t, tc.want, string(got), "expected the JSON of the Section")
		})
	}
}

func TestBead_as_JSON(t *testing.T) {
	for name, tc := range map[string]struct {
		bead backlog.Bead
		want string
	}{
		"has every field in order": {
			bead: backlog.Bead{ID: "dk-a1.2", Title: "Mend the net", Status: "open", Priority: 3,
				Type: "task", Parent: "dk-a1", Labels: []string{"area:kelp"}, Ready: true},
			want: `{"id":"dk-a1.2","title":"Mend the net","status":"open","priority":3,` +
				`"type":"task","parent":"dk-a1","labels":["area:kelp"],"ready":true}`,
		},
		"leaves out a blank parent alone": {
			bead: backlog.Bead{ID: "", Title: "", Status: "", Priority: 0, Type: "", Parent: "", Labels: []string{}, Ready: false},
			want: `{"id":"","title":"","status":"","priority":0,"type":"","labels":[],"ready":false}`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := json.Marshal(tc.bead)

			require.NoError(t, err, "expected the bead to marshal")
			require.Equal(t, tc.want, string(got), "expected the JSON of the Bead")
		})
	}
}

func TestMarkReady_marks_no_story_with_a_parent(t *testing.T) {
	for name, tc := range map[string]struct {
		kind, parent string
		want         bool
	}{
		"takes a story with no parent":  {kind: "story", parent: "", want: true},
		"refuses a story under an epic": {kind: "story", parent: "dk-e", want: false},
		"takes an epic with no parent":  {kind: "epic", parent: "", want: true},
		"takes an epic under an epic":   {kind: "epic", parent: "dk-e", want: true},
	} {
		t.Run(name, func(t *testing.T) {
			bead := backlog.Bead{ID: "dk-a1", Type: tc.kind, Parent: tc.parent, Labels: []string{"ready:dispatch", "ready:define"}}

			got, err := backlog.MarkReady([]backlog.Bead{bead}, []byte(`[{"id":"dk-a1"}]`))

			require.NoError(t, err, "expected MarkReady() to read the list")
			require.Equal(t, []bool{tc.want, tc.want}, []bool{got[0].Ready, got[0].AwaitsStories}, "expected this ready and awaiting from MarkReady()")
		})
	}
}

func TestSection_Unsee_drops_what_no_epic_decides_of_the_marked_beads_alone(t *testing.T) {
	section := backlog.Section{
		Listed: backlog.ByID([]backlog.Listed{
			{ID: "zz-1", Labels: []string{"ready:dispatch"}}, {ID: "zz-2", Labels: []string{"ready:define"}}, {ID: "zz-3"},
		}),
		NoRun: map[string]backlog.NoRun{
			"zz-1": backlog.ParentNoEpic, "zz-2": backlog.RunOfItsKind, "zz-3": backlog.NothingOpen, "al-1": backlog.RunOfItsKind,
		},
	}

	section.Unsee([]string{"zz-1", "zz-2", "zz-3"})

	want := map[string]backlog.NoRun{"zz-3": backlog.NothingOpen, "al-1": backlog.RunOfItsKind}
	require.Equal(t, want, section.NoRun, "expected nothing said of the marked beads unseen")
}
