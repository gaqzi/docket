package backlog_test

import (
	"encoding/json/v2"
	"testing"

	"docket/internal/backlog"

	"github.com/stretchr/testify/require"
)

// foundAs is what Find answers.
type foundAs struct {
	found backlog.Found
	ask   string
}

func TestIndex_Find(t *testing.T) {
	sections := []backlog.Section{
		{Project: "/work/kelp", Listed: map[string]backlog.Listed{
			"dk-a1":    {ID: "dk-a1", Title: "Mend the net", Status: "closed"},
			"dk-both1": {ID: "dk-both1", Title: "Kelp's first", Status: "open"},
			"dk-both2": {ID: "dk-both2", Title: "Kelp's second", Status: "open"},
		}},
		{Project: "/work/moon", Listed: map[string]backlog.Listed{
			"dk-both1": {ID: "dk-both1", Title: "Moon's first", Status: "blocked"},
			"dk-both2": {ID: "dk-both2", Title: "Moon's second", Status: "blocked"},
		}},
		{Project: "/work/reef", Listed: nil},
		{Project: "/work/tides", Listed: map[string]backlog.Listed{}},
	}
	owners := map[string]string{
		"dk-a1": "/work/kelp", "dk-b2": "/work/kelp", "dk-both1": "/work/kelp", "dk-both2": "/work/moon",
		"rf-a1": "/work/reef", "td-a1": "/work/tides", "bay-a1": "/work/bay",
	}
	owner := func(id string) (string, bool) {
		project, ok := owners[id]
		return project, ok
	}
	for name, tc := range map[string]struct {
		id      string
		looking bool
		want    foundAs
	}{
		"tells a listed bead's title and status": {id: "dk-a1", looking: false,
			want: foundAs{found: backlog.Found{ID: "dk-a1", Title: "Mend the net", Status: "closed"}}},
		"asks for a bead the list lacks": {id: "dk-b2", looking: false,
			want: foundAs{found: backlog.Found{ID: "dk-b2"}, ask: "/work/kelp"}},
		"asks a project that listed no bead": {id: "td-a1", looking: false,
			want: foundAs{found: backlog.Found{ID: "td-a1"}, ask: "/work/tides"}},
		"has not read a project whose list failed": {id: "rf-a1", looking: false,
			want: foundAs{found: backlog.Found{ID: "rf-a1", Error: "bd could not say how far it is"}}},
		"has not read a project without a section": {id: "bay-a1", looking: false,
			want: foundAs{found: backlog.Found{ID: "bay-a1", Error: "bd could not say how far it is"}}},
		"takes the owner's project, the first of two with the id": {id: "dk-both1", looking: false,
			want: foundAs{found: backlog.Found{ID: "dk-both1", Title: "Kelp's first", Status: "open"}}},
		"takes the owner's project, the last of two with the id": {id: "dk-both2", looking: false,
			want: foundAs{found: backlog.Found{ID: "dk-both2", Title: "Moon's second", Status: "blocked"}}},
		"does not know the project of an id": {id: "zz-a1", looking: false,
			want: foundAs{found: backlog.Found{ID: "zz-a1", Error: "docket does not know its project"}}},
		"says nothing of an id while still looking": {id: "zz-a1", looking: true,
			want: foundAs{found: backlog.Found{ID: "zz-a1"}}},
	} {
		t.Run(name, func(t *testing.T) {
			index := backlog.NewIndex(sections, owner, tc.looking)

			found, ask := index.Find(tc.id)

			require.Equal(t, tc.want, foundAs{found: found, ask: ask}, "expected the answer of Find()")
		})
	}
}

func TestTexts_of_an_unknown_state_are_those_the_page_reads(t *testing.T) {
	got := []string{backlog.UnknownProject, backlog.NotFound, backlog.Unread}

	require.Equal(t, []string{"docket does not know its project", "not found", "bd could not say how far it is"},
		got, "expected the texts of UnknownProject, NotFound and Unread")
}

func TestClosed_takes_only_the_status_closed(t *testing.T) {
	beads := []backlog.Found{
		{ID: "dk-a1", Status: "closed"},
		{ID: "dk-b2", Status: "open"},
		{ID: "dk-c3", Status: "in_progress"},
		{ID: "dk-d4", Error: "not found"},
		{ID: "dk-e5"},
		{ID: "dk-f6", Status: "closed"},
	}

	got := backlog.Closed(beads)

	require.Equal(t, map[string]bool{"dk-a1": true, "dk-f6": true}, got, "expected the ids of Closed()")
}

func TestFound_as_JSON(t *testing.T) {
	for name, tc := range map[string]struct {
		found backlog.Found
		want  string
	}{
		"has every field in order": {
			found: backlog.Found{ID: "dk-a1", Title: "Mend the net", Status: "open", Error: "not found"},
			want:  `{"id":"dk-a1","title":"Mend the net","status":"open","error":"not found"}`,
		},
		"leaves out all that is blank but the id": {
			found: backlog.Found{ID: "", Title: "", Status: "", Error: ""},
			want:  `{"id":""}`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := json.Marshal(tc.found)

			require.NoError(t, err, "expected the answer to marshal")
			require.Equal(t, tc.want, string(got), "expected the JSON of the Found")
		})
	}
}
