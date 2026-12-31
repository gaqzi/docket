package things_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/logline"
	"docket/internal/things"
)

// requireStartsAgain loads the state files of the board into another, as a start
// does, and has both go on in a new log file, twice. At each the state files read
// are to hold what the lines built. A log file does not end while a card is open,
// so the open ones are first withdrawn on both, by removing their sessions.
func requireStartsAgain(t *testing.T, live *things.Things, at string) {
	t.Helper()
	requireStartsAgainFrom(t, live, live.Seq(), at)
}

// requireStartsAgainFrom is requireStartsAgain for a board whose last line is at
// last, which one that was read from state files does not know.
func requireStartsAgainFrom(t *testing.T, live *things.Things, last int, at string) {
	t.Helper()
	got, damaged, err := loadBoard(texts(t, live), 0, last)
	require.NoError(t, err, "expected the state files read %s", at)
	require.Empty(t, damaged, "expected no damaged state file %s", at)
	require.Equal(t, asValues(t, texts(t, live)), asValues(t, texts(t, got)), "expected the state read to say what the lines built %s", at)
	for i := range 100 {
		id := fmt.Sprintf("s%d", i)
		if !live.Thread.HasOutstanding(id) {
			continue
		}
		last++
		removed := line(last, "p1", logline.ActionRemoved, fmt.Sprintf(`{"session":%q}`, id))
		require.NoError(t, live.Apply(removed), "setup: withdraw the open cards of %s %s", id, at)
		require.NoError(t, got.Apply(removed), "expected the open cards of %s withdrawn on the state read %s", id, at)
	}
	for _, seq := range []int{last + 1, last + 2} {
		opened := line(seq, "", log.ActionOpened, `{}`)
		require.NoError(t, live.Apply(opened), "expected a new log file %s", at)
		require.NoError(t, got.Apply(opened), "expected a new log file on the state read %s", at)
		require.NoError(t, live.CheckSame(got), "expected the state read to be that of the lines %s", at)
	}
}

func TestState_goes_on_in_a_new_log_file_after_any_line(t *testing.T) {
	t.Parallel()
	lines := append(everyAction(), nextDay()...)

	for count := range len(lines) + 1 {
		t.Run(fmt.Sprintf("after %d lines", count), func(t *testing.T) {
			t.Parallel()
			live := apply(t, lines[:count]...)

			requireStartsAgain(t, live, fmt.Sprintf("after %d lines", count))
		})
	}
}

// kind is a line of each kind with its lists and maps filled, again with them
// empty or left out, and again with them null or left out, and the lines of the
// kinds before it that the board takes, of which it needs some.
type kind struct {
	action                  string
	before                  []log.Line
	filled, emptied, nulled log.Line
}

// refusedEmptied holds, for each kind of line the board refuses without its
// lists, what the refusal says.
var refusedEmptied = map[string]string{logline.ActionWithdrawn: "withdraw needs at least one thread"}

func kinds(t *testing.T) []kind {
	t.Helper()
	rec := newRecording(t)
	var all []kind
	// The first state line of a session holds its messages, which a later one
	// says are unchanged.
	messages, err := rec.log.Append("s1", logline.ActionSessionState, logline.SessionStateLine{Status: "idle", LastMessage: odd, LastPrompt: odd})
	require.NoError(t, err, "setup: write the line of the messages")
	before := []log.Line{messages}
	for i, row := range ofEachType() {
		rec.now = minute(2 * i)
		filled, err := rec.log.Append(row.session, row.action, row.full)
		require.NoError(t, err, "setup: write a %s line", row.action)
		emptied, err := rec.log.Append(row.session, row.action, leftOut(row.full))
		require.NoError(t, err, "setup: write a %s line with no lists", row.action)
		null, err := json.Marshal(leftOut(row.full), json.FormatNilSliceAsNull(true), json.FormatNilMapAsNull(true), jsontext.AllowInvalidUTF8(true))
		require.NoError(t, err, "setup: encode a %s line with null lists", row.action)
		nulled, err := rec.log.Append(row.session, row.action, jsontext.Value(null))
		require.NoError(t, err, "setup: write a %s line with null lists", row.action)
		all = append(all, kind{row.action, followable(before, filled), filled, emptied, nulled})
		if takes(before, filled) {
			before = append(before, filled)
		}
	}
	return all
}

// leftOut is the data with its lists and maps left out, but for the asks of a
// call, which holds one at least: theirs are.
func leftOut(data any) any {
	if posted, ok := data.(logline.Posted); ok {
		posted.Asks = withoutListsInEach(posted.Asks)
		return posted
	}
	return withoutLists(reflect.ValueOf(data)).Interface()
}

func withoutListsInEach(asks []logline.Ask) []logline.Ask {
	out := slices.Clone(asks)
	for i := range out {
		out[i].Options, out[i].Details = nil, nil
	}
	return out
}

// followable is the longest start of before that the board takes l after, all of
// before when it takes it after none.
func followable(before []log.Line, l log.Line) []log.Line {
	for n := len(before); n >= 0; n-- {
		if takes(before[:n], l) {
			return slices.Clone(before[:n])
		}
	}
	return slices.Clone(before)
}

// withoutLists is a copy of v with every list and map in it, at every depth, nil.
func withoutLists(v reflect.Value) reflect.Value {
	out := reflect.New(v.Type()).Elem()
	out.Set(v)
	switch v.Kind() {
	case reflect.Slice, reflect.Map:
		out.SetZero()
	case reflect.Pointer:
		if !v.IsNil() {
			out.Set(withoutLists(v.Elem()).Addr())
		}
	case reflect.Struct:
		for i := range v.NumField() {
			if out.Field(i).CanSet() {
				out.Field(i).Set(withoutLists(v.Field(i)))
			}
		}
	}
	return out
}

// takes reports whether a board takes the lines of before and then l.
func takes(before []log.Line, l log.Line) bool {
	board := things.New()
	for _, b := range append(slices.Clone(before), l) {
		if board.Apply(b) != nil {
			return false
		}
	}
	return true
}

// fewest is the lines of before without each that the board takes l without.
func fewest(before []log.Line, l log.Line) []log.Line {
	need := before
	for i := range slices.Backward(before) {
		without := slices.Delete(slices.Clone(need), i, i+1)
		if takes(without, l) {
			need = without
		}
	}
	return need
}

// requireGoesOnAfter applies the line after the fewest of before it needs, and
// requires the board to start again from there. With a refusal given, it requires
// instead that the board refuses the line so: one a log file cannot hold.
func requireGoesOnAfter(t *testing.T, before []log.Line, l log.Line, refusal string) {
	t.Helper()
	if refusal != "" {
		require.ErrorContains(t, apply(t, before...).Apply(l), refusal, "expected the board to refuse the %s line", l.Action)
		return
	}
	require.True(t, takes(before, l), "expected the board to take the %s line", l.Action)
	live := apply(t, append(fewest(before, l), l)...)

	requireStartsAgain(t, live, "after the "+l.Action+" line")
}

func TestState_goes_on_in_a_new_log_file_after_each_kind_of_line_with_the_fewest_before_it(t *testing.T) {
	t.Parallel()

	for _, tt := range kinds(t) {
		t.Run(tt.action, func(t *testing.T) {
			t.Parallel()
			requireGoesOnAfter(t, tt.before, tt.filled, "")
			requireGoesOnAfter(t, tt.before, tt.emptied, refusedEmptied[tt.action])
			requireGoesOnAfter(t, tt.before, tt.nulled, refusedEmptied[tt.action])
		})
	}
}

// emptied is the state files with one list in them emptied, and the seq of the
// last line they cover.
type emptied struct {
	files map[string][]byte
	last  int
}

// emptiedOnce adds to found, for each list in the state files that holds
// something, those files with it emptied, under the list's place in them. It adds
// to refused each place where no docket reads them so.
func emptiedOnce(t *testing.T, files map[string][]byte, last int, found map[string]emptied, refused map[string]bool) {
	t.Helper()
	for _, name := range slices.Sorted(maps.Keys(files)) {
		for n := 0; ; n++ {
			var read any
			require.NoError(t, json.Unmarshal(files[name], &read), "setup: read %s", name)
			left := n
			place, ok := emptyList(read, name, &left)
			if !ok {
				break
			}
			if _, ok := found[place]; ok {
				continue
			}
			text, err := json.Marshal(read, json.Deterministic(true))
			require.NoError(t, err, "setup: write %s", name)
			changed := maps.Clone(files)
			changed[name] = text
			if _, damaged, err := loadBoard(changed, 0, last); err != nil || len(damaged) > 0 {
				refused[place] = true
				continue
			}
			found[place] = emptied{changed, last}
		}
	}
}

// emptyList empties the list of v, which stands at place, that holds something
// and comes after *left others that do. It returns where the list stands, with no
// index of a list in it, and whether there was one.
func emptyList(v any, place string, left *int) (string, bool) {
	switch v := v.(type) {
	case map[string]any:
		for _, name := range slices.Sorted(maps.Keys(v)) {
			if list, ok := v[name].([]any); ok && len(list) > 0 {
				if *left == 0 {
					v[name] = []any{}
					return place + "." + name, true
				}
				*left--
			}
			if at, ok := emptyList(v[name], place+"."+name, left); ok {
				return at, true
			}
		}
	case []any:
		for _, of := range v {
			if at, ok := emptyList(of, place, left); ok {
				return at, true
			}
		}
	}
	return "", false
}

// eachListEmptied is, for each list of state that boards of several runs of lines
// hold, their state files with it emptied, and the places of the lists no docket
// reads emptied.
func eachListEmptied(t *testing.T) (states map[string]emptied, never []string) {
	t.Helper()
	all := kinds(t)
	// A run that was left holds nothing against the beads it started being
	// emptied.
	leftRun := []log.Line{
		line(1, "scheduler", logline.ActionSchedulerStarted, `{"epic":"dk-2","project":"/work/shop","token":"dk-3"}`),
		line(2, "scheduler", logline.ActionSchedulerLeft, `{"epic":"dk-2"}`),
	}
	runs := [][]log.Line{all[len(all)-1].before, append(everyAction(), nextDay()...), leftRun}
	states = map[string]emptied{}
	refused := map[string]bool{}
	for _, lines := range runs {
		board := things.New()
		for _, l := range lines {
			require.NoError(t, board.Apply(l), "setup: apply line %d", l.Seq)
			emptiedOnce(t, texts(t, board), board.Seq(), states, refused)
		}
	}
	for place := range states {
		delete(refused, place)
	}
	return states, slices.Sorted(maps.Keys(refused))
}

func TestState_goes_on_in_a_new_log_file_after_each_list_in_state_is_emptied(t *testing.T) {
	t.Parallel()
	states, never := eachListEmptied(t)
	require.Subset(t, slices.Collect(maps.Keys(states)), []string{"feed.state.Entries", "merge.state.Waiting",
		"scheduler.state.Started", "scheduler.state.Runs", "sessions.state.Board.Threads"}, "setup: expected these lists held")
	// A run is not whole without its tabs.
	require.Equal(t, []string{"scheduler.state.Runs.Tabs"}, never, "expected this list alone never read emptied")

	for place, state := range states {
		t.Run(place, func(t *testing.T) {
			t.Parallel()
			live, damaged, err := loadBoard(state.files, 0, state.last)
			require.NoError(t, err, "setup: read the state with a list emptied")
			require.Empty(t, damaged, "setup: expected the state read")

			requireStartsAgainFrom(t, live, state.last, "with a list emptied")
		})
	}
}
