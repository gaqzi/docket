package backlog_test

import (
	"encoding/json/v2"
	"testing"

	"docket/internal/backlog"

	"github.com/stretchr/testify/require"
)

// openedAs is what ReadOpened answers.
type openedAs struct {
	opened backlog.Opened
	found  bool
}

func TestReadOpened(t *testing.T) {
	bare := openedAs{opened: backlog.Opened{ID: "dk-a1", Labels: []string{}}, found: true}
	for name, tc := range map[string]struct {
		text string
		want openedAs
	}{
		"reads every field by its name": {
			text: `[{"id":"dk-a1","title":"Mend the net","status":"open","description":"It tore.","design":"Knot it.",` +
				`"acceptance_criteria":"It holds.","notes":"Use twine.","labels":["area:kelp"]}]`,
			want: openedAs{opened: backlog.Opened{ID: "dk-a1", Title: "Mend the net", Status: "open", Description: "It tore.",
				Design: "Knot it.", AcceptanceCriteria: "It holds.", Notes: "Use twine.", Labels: []string{"area:kelp"}}, found: true},
		},
		"takes the first entry":              {text: `[{"id":"dk-a1"},{"id":"dk-b2"}]`, want: bare},
		"gives no labels as an empty list":   {text: `[{"id":"dk-a1"}]`, want: bare},
		"gives null labels as an empty list": {text: `[{"id":"dk-a1","labels":null}]`, want: bare},
		"finds none in an empty list":        {text: `[]`, want: openedAs{}},
	} {
		t.Run(name, func(t *testing.T) {
			opened, found, err := backlog.ReadOpened([]byte(tc.text))

			require.NoError(t, err, "expected ReadOpened() to read the list")
			require.Equal(t, tc.want, openedAs{opened: opened, found: found}, "expected the bead of ReadOpened()")
		})
	}
}

func TestReadOpened_refuses_text_that_is_no_list(t *testing.T) {
	_, _, err := backlog.ReadOpened([]byte(`{"id":"dk-a1"}`))

	require.ErrorContains(t, err, "parsing bd show output: ", "expected ReadOpened() to refuse an object")
}

func TestReadFound(t *testing.T) {
	notFound := backlog.Found{ID: "dk-a1", Error: "not found"}
	for name, tc := range map[string]struct {
		text string
		want backlog.Found
	}{
		"takes the entry of the id, though not the first": {
			text: `[{"id":"dk-a1.2","title":"A part","status":"open"},{"id":"dk-a1","title":"Mend the net","status":"closed"}]`,
			want: backlog.Found{ID: "dk-a1", Title: "Mend the net", Status: "closed"},
		},
		"refuses the bead a shortened id matches": {text: `[{"id":"dk-a1b2","title":"Another","status":"open"}]`, want: notFound},
		"refuses a bead of a shorter id":          {text: `[{"id":"dk-a","title":"Another","status":"open"}]`, want: notFound},
		"finds none in an empty list":             {text: `[]`, want: notFound},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := backlog.ReadFound("dk-a1", []byte(tc.text))

			require.NoError(t, err, "expected ReadFound() to read the list")
			require.Equal(t, tc.want, got, "expected the answer of ReadFound()")
		})
	}
}

func TestReadFound_names_the_bead_of_an_answer_it_cannot_parse(t *testing.T) {
	for name, tc := range map[string]struct {
		text, want string
	}{
		"cut off": {text: `[`, want: "jsontext: unexpected EOF after offset 1"},
		"no list": {text: `{"id":"dk-a1"}`, want: "unmarshal JSON object into Go []backlog.Opened"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := backlog.ReadFound("dk-a1", []byte(tc.text))

			require.ErrorContains(t, err, "cannot parse what bd show answered for dk-a1: ", "expected ReadFound() to name the bead")
			require.ErrorContains(t, err, tc.want, "expected ReadFound() to say why")
		})
	}
}

func TestOpened_as_JSON(t *testing.T) {
	for name, tc := range map[string]struct {
		opened backlog.Opened
		want   string
	}{
		"has every field in order": {
			opened: backlog.Opened{ID: "dk-a1", Title: "Mend the net", Status: "open", Description: "It tore.",
				Design: "Knot it.", AcceptanceCriteria: "It holds.", Notes: "Use twine.", Labels: []string{"area:kelp"}},
			want: `{"id":"dk-a1","title":"Mend the net","status":"open","description":"It tore.","design":"Knot it.",` +
				`"acceptance_criteria":"It holds.","notes":"Use twine.","labels":["area:kelp"]}`,
		},
		"leaves out blank texts": {
			opened: backlog.Opened{ID: "", Title: "", Status: "", Description: "", Design: "", AcceptanceCriteria: "",
				Notes: "", Labels: []string{}},
			want: `{"id":"","title":"","status":"","labels":[]}`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := json.Marshal(tc.opened)

			require.NoError(t, err, "expected the bead to marshal")
			require.Equal(t, tc.want, string(got), "expected the JSON of the Opened")
		})
	}
}
