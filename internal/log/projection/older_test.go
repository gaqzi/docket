package projection_test

import (
	"encoding/json/jsontext"
	"errors"
	"testing"

	"docket/internal/log/projection"

	"github.com/stretchr/testify/require"
)

// olderTower is a tower whose file turns an older state: the texts it was handed
// are kept, and it gives back turned.
type olderTower struct {
	set        *projection.Set
	bell, gong heard
	handed     []string
}

func newOlderTower(turned string, fails error) *olderTower {
	w := &olderTower{}
	file := towerFile(&w.bell, &w.gong)
	file.Format = 3
	file.Older = func(state jsontext.Value) (jsontext.Value, error) {
		w.handed = append(w.handed, string(state))
		return jsontext.Value(turned), fails
	}
	w.set = projection.New(unchanged, partOf(file, rung, &w.bell), partOf(file, struck, &w.gong))
	return w
}

func TestSet_Load_turns_the_state_of_an_older_file(t *testing.T) {
	t.Parallel()
	w := newOlderTower(`{"bell":[7]}`, nil)

	usable, damaged, err := w.set.Load(map[string][]byte{"tower": []byte(`{"format":2,"seq":4,"state":{"bell":[1]}}`)}, 0, 6)

	require.NoError(t, err, "expected the older file to be read")
	require.True(t, usable, "expected the older copy used, damaged: %v", damaged)
	require.Equal(t, []string{`{"bell":[1]}`}, w.handed, "expected the state handed over to be turned")
	require.Equal(t, []int{7}, w.bell.Seqs, "expected the turned state dealt")
}

func TestSet_Load_does_not_use_an_older_file_as_it_stands(t *testing.T) {
	t.Parallel()
	w := newOlderTower(`{}`, nil)

	usable, damaged, err := w.set.Load(map[string][]byte{"tower": []byte(towerAt4)}, 4, 6)

	require.NoError(t, err, "expected the older file to be read")
	require.False(t, usable, "expected the older file not used")
	require.Equal(t, []string{"tower.json is of format 2"}, damaged, "expected the format told")
}

func TestSet_Load_refuses_a_file_and_quotes_nothing_of_it(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, text string
		fails      error
		damaged    []string
		want       string
	}{
		{name: "an older one that cannot be turned", text: towerAt4, fails: errors.New("bell 31337 rang"),
			want: "tower.json does not hold what docket keeps in it"},
		{name: "one of its own format with a name twice", text: `{"format":3,"seq":4,"state":{"bell":[1],"bell":[1]}}`,
			damaged: []string{"tower.json is not whole JSON"}},
		{name: "one of its own format with a byte that is not UTF-8", text: "{\"format\":3,\"seq\":4,\"state\":{\"x\":\"\xff\"}}",
			damaged: []string{"tower.json is not whole JSON"}},
		{name: "an older one with a name twice", text: `{"format":2,"seq":4,"state":{"bell":[1],"bell":[1]}}`,
			damaged: []string{"tower.json is not whole JSON"}},
		{name: "an older one with a byte that is not UTF-8", text: "{\"format\":2,\"seq\":4,\"state\":{\"x\":\"\xff\"}}",
			damaged: []string{"tower.json is not whole JSON"}},
		{name: "a later one", text: `{"format":4,"seq":4,"state":{}}`,
			want: "tower.json has the unknown format 4"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			w := newOlderTower(`{}`, tt.fails)

			_, damaged, err := w.set.Load(map[string][]byte{"tower": []byte(tt.text)}, 0, 6)

			require.Equal(t, tt.damaged, damaged, "expected what is damaged told")
			require.Equal(t, tt.want, errorText(err), "expected the refusal to quote nothing")
		})
	}
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func TestSet_CheckSame_counts_an_empty_list_as_one_never_set(t *testing.T) {
	t.Parallel()
	never, empty := newTower(), newTower()
	apply(t, never.set, lineOf(5, struck))
	apply(t, empty.set, lineOf(5, struck))
	empty.bell.Seqs = []int{}

	require.NoError(t, never.set.CheckSame(empty.set), "expected the two to be the same")
}

func TestSet_CheckSame_tells_two_states_apart_that_differ_in_a_list(t *testing.T) {
	t.Parallel()
	one, other := newTower(), newTower()
	apply(t, one.set, lineOf(5, struck))
	apply(t, other.set, lineOf(5, struck))
	other.gong.Seqs = []int{6}

	require.ErrorContains(t, one.set.CheckSame(other.set), "the state files would lose or change what is in [tower.json]",
		"expected the difference told")
}
