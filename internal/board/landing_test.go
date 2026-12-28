// How a session and its landing stand to each other: what is asked of both, the
// lines each takes, and what sessions.json and a new log file keep of them.

package board_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/board"
	"docket/internal/log"
	"docket/internal/log/projection"
	"docket/internal/logline"
)

// boardText is the list of sessions on the board as sessions.json holds it.
func boardText(t *testing.T, s *board.State) string {
	t.Helper()
	var file struct {
		State struct {
			Board json.RawMessage `json:"Board"`
		} `json:"state"`
	}
	require.NoError(t, json.Unmarshal(texts(t, s)["sessions"], &file), "expected sessions.json to be JSON")
	return string(file.State.Board)
}

func TestState_sessions_json_tells_an_emptied_board_from_a_new_one(t *testing.T) {
	cases := []struct {
		name  string
		lines []log.Line
		want  string
	}{
		{"a new board has no list", nil, "null"},
		{"the last session having left, the list is empty", []log.Line{asked(1, "s1", "c1"), removed(2, "s1"),
			leftRemoved(3, "s1")}, "[]"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t, c.lines...)

			got := boardText(t, s)

			require.Equal(t, c.want, got, "expected the Board of sessions.json")
		})
	}
}

// loadedWithBoard is the board a start gives on the state files of s with list
// as the Board of sessions.json.
func loadedWithBoard(t *testing.T, s *board.State, list string) *board.State {
	t.Helper()
	files := texts(t, s)
	files["sessions"] = bytes.Replace(files["sessions"], []byte(boardText(t, s)), []byte(list), 1)

	var loaded *board.State
	var damaged []string
	var err error
	require.NotPanics(t, func() { loaded, damaged, err = loadBoard(files, 0, s.Seq()) }, "expected the load not to panic")

	require.NoError(t, err, "expected the state files to be read")
	require.Empty(t, damaged, "expected no state file to be damaged")
	require.NotNil(t, loaded, "expected the state files to be used")
	return loaded
}

func TestState_sessions_json_keeps_a_null_entry_of_the_board_through_a_load(t *testing.T) {
	s := loadedWithBoard(t, apply(t, asked(1, "s1", "c1")), "[null]")

	got := boardText(t, s)

	require.Equal(t, "[null]", got, "expected the Board of sessions.json")
}

func TestState_LandWindow_counts_the_landing_of_the_first_entry_of_a_session_that_stands_twice_on_the_board(t *testing.T) {
	linkedUp := apply(t, numbered(opened(0, "p1", "dk-1"), linked(0, "s1", "dk-1"))...)
	landingUp := apply(t, numbered(landing("s1")...)...)
	linkedEntry := strings.Trim(boardText(t, linkedUp), "[]")
	landingEntry := strings.Trim(boardText(t, landingUp), "[]")
	type answer struct {
		window string
		err    error
	}
	cases := []struct {
		name  string
		board string
		want  answer
	}{
		{"the first landing, the second not", "[" + landingEntry + "," + linkedEntry + "]",
			answer{err: &log.RefusalError{Kind: log.Conflict, Text: "Already landing."}}},
		{"the second landing, the first not", "[" + linkedEntry + "," + landingEntry + "]",
			answer{window: "window:w1"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := loadedWithBoard(t, landingUp, c.board)

			window, err := s.LandWindow("s1", false)

			require.Equal(t, c.want, answer{window, err}, "expected the answer to a land of s1")
		})
	}
}

func TestState_sessions_json_reads_an_emptied_board_back_as_emptied(t *testing.T) {
	s := restarted(t, asked(1, "s1", "c1"), removed(2, "s1"), leftRemoved(3, "s1"))

	got := boardText(t, s)

	require.Equal(t, "[]", got, "expected the Board of sessions.json")
}

// filled is a value of the type with every field set, each string, number and
// time told from the others by n, and two entries in each list and map.
func filled(t *testing.T, typ reflect.Type, n *int) reflect.Value {
	t.Helper()
	*n++
	value := reflect.New(typ).Elem()
	switch {
	case typ == reflect.TypeFor[time.Time]():
		value.Set(reflect.ValueOf(time.Date(2026, 1, 1, 0, 0, *n, 0, time.UTC)))
	case typ.Kind() == reflect.String:
		value.SetString(fmt.Sprintf("v%d", *n))
	case typ.Kind() == reflect.Int || typ.Kind() == reflect.Int64:
		value.SetInt(int64(*n))
	case typ.Kind() == reflect.Bool:
		value.SetBool(true)
	case typ.Kind() == reflect.Pointer:
		value.Set(reflect.New(typ.Elem()))
		value.Elem().Set(filled(t, typ.Elem(), n))
	case typ.Kind() == reflect.Struct:
		for i := range typ.NumField() {
			value.Field(i).Set(filled(t, typ.Field(i).Type, n))
		}
	case typ.Kind() == reflect.Slice:
		value.Set(reflect.Append(value, filled(t, typ.Elem(), n), filled(t, typ.Elem(), n)))
	case typ.Kind() == reflect.Map:
		value.Set(reflect.MakeMap(typ))
		value.SetMapIndex(filled(t, typ.Key(), n), filled(t, typ.Elem(), n))
		value.SetMapIndex(filled(t, typ.Key(), n), filled(t, typ.Elem(), n))
	default:
		t.Fatalf("expected a type this can fill, not %s", typ)
	}
	return value
}

// filledSessions is the text of sessions.json as docket would write it for s with
// every field of what it holds set.
func filledSessions(t *testing.T, s *board.State) []byte {
	t.Helper()
	files := s.Set().Files()
	i := slices.IndexFunc(files, func(f projection.Contents) bool { return f.Name == "sessions" })
	require.GreaterOrEqual(t, i, 0, "expected a sessions file")
	// What the file holds is reached by its type, which the board does not export.
	typ := reflect.ValueOf(files[i]).FieldByName("holds").Elem().Type()
	n := 0
	state, err := json.Marshal(filled(t, typ, &n).Interface())
	require.NoError(t, err, "expected the filled value to encode")
	var envelope struct {
		Format int             `json:"format"`
		Seq    int             `json:"seq"`
		State  json.RawMessage `json:"state"`
	}
	require.NoError(t, json.Unmarshal(texts(t, s)["sessions"], &envelope), "expected sessions.json to be JSON")
	envelope.State = state
	text, err := json.Marshal(envelope)
	require.NoError(t, err, "expected sessions.json to encode")
	return append(text, '\n')
}

// zeroFields names, as type.field, each field of the struct that is zero, those
// that hold a function aside.
func zeroFields(of reflect.Value) []string {
	var zero []string
	for i := range of.NumField() {
		if field := of.Type().Field(i); field.Type.Kind() != reflect.Func && of.Field(i).IsZero() {
			zero = append(zero, of.Type().Name()+"."+field.Name)
		}
	}
	return zero
}

// zeroKept names each field that is zero of what s keeps of its sessions, their
// landings and their threads.
func zeroKept(s *board.State) []string {
	kept := reflect.ValueOf(s).Elem().FieldByName("projections")
	sessions := reflect.ValueOf(s).Elem().FieldByName("Session").Elem().FieldByName("Kept")
	landings := kept.FieldByName("landings")
	zero := append(zeroFields(sessions), zeroFields(landings)...)
	list := sessions.FieldByName("Board")
	for i := range list.Len() {
		zero = append(zero, zeroFields(list.Index(i).Elem())...)
	}
	bySession := landings.FieldByName("bySession")
	for _, id := range bySession.MapKeys() {
		zero = append(zero, zeroFields(bySession.MapIndex(id).Elem())...)
	}
	threads := reflect.ValueOf(s).Elem().FieldByName("Thread").Elem().FieldByName("keptThreads")
	zero = append(zero, zeroFields(threads)...)
	threadsOf := threads.FieldByName("threadsOf")
	for _, id := range threadsOf.MapKeys() {
		list := threadsOf.MapIndex(id)
		for i := range list.Len() {
			zero = append(zero, zeroFields(list.Index(i))...)
		}
	}
	slices.Sort(zero)
	return slices.Compact(zero)
}

func TestState_sessions_json_keeps_every_field_of_a_session_and_its_landing_through_a_load(t *testing.T) {
	type kept struct {
		zero []string
		text string
	}
	s := apply(t, asked(1, "s1", "c1"))
	files := texts(t, s)
	files["sessions"] = filledSessions(t, s)

	loaded, damaged, err := loadBoard(files, 0, s.Seq())
	require.NoError(t, err, "expected the state files to be read")
	require.Empty(t, damaged, "expected no state file to be damaged")
	require.NotNil(t, loaded, "expected the state files to be used")
	got := kept{zeroKept(loaded), string(texts(t, loaded)["sessions"])}

	require.Equal(t, kept{text: string(files["sessions"])}, got, "expected no field left zero and sessions.json as it was read")
}

// dueClose is what is asked about the close of a landed session.
type dueClose struct {
	window  string
	stopped bool
	closing board.Closing
	due     bool
}

func TestState_DueClosing_leaves_the_tab_of_a_landed_session_whose_landing_a_remove_stopped(t *testing.T) {
	const idle = `{"status":"idle","lastPrompt":"land the plane. Write to /log/handovers/s1.md","project":"/work/shop"}`
	cases := []struct {
		name string
		// settle follows the hand-off with nothing in it, and leaves no card open.
		settle []log.Line
		want   dueClose
	}{
		{"a remove that left one card, since withdrawn", []log.Line{removedCards(0, "s1", `["c1"]`), withdrawn(0, "s1", `["c2"]`)},
			dueClose{window: "window:w1", stopped: true}},
		{"both cards withdrawn", []log.Line{withdrawn(0, "s1", `["c1","c2"]`)},
			dueClose{window: "window:w1", closing: board.Closing{Session: "s1", Window: "window:w1", Seq: 6}, due: true}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			lines := []log.Line{opened(0, "p1", "dk-1"), linked(0, "s1", "dk-1"), asked(0, "s1", "c1"), asked(0, "s1", "c2"),
				requested(0, "s1"), typed(0, "s1"), complete(0, "s1", "")}
			s := apply(t, numbered(append(append(lines, c.settle...), said(0, "s1", idle))...)...)

			window, err := s.CloseWindow("s1")
			closing, due := s.DueClosing("s1")
			stopped := s.LandStoppedSince("s1", 6)

			require.NoError(t, err, "expected s1 to be closable")
			require.Equal(t, c.want, dueClose{window, stopped, closing, due}, "expected the close of s1")
		})
	}
}

func TestState_RestartPending_holds_until_the_successor_s_tab_is_logged(t *testing.T) {
	restarting := []log.Line{complete(0, "s1", "go on"), opening(0, "s1", "dk-2")}
	cases := []struct {
		name string
		// then follows the typed land of s1.
		then []log.Line
		want bool
	}{
		{"the token is logged", restarting, true},
		{"the tab is logged under the session", append(restarting[:2:2], opened(0, "s1", "dk-2")), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t, numbered(append(landing("s1"), c.then...)...)...)

			got := s.RestartPending("dk-2")

			require.Equal(t, c.want, got, "expected whether the restart of dk-2 is pending")
		})
	}
}

func TestState_Shown_does_not_flag_a_landed_session_as_idle_while_the_tab_docket_failed_to_close_is_open(t *testing.T) {
	const cause = "rex could not close the tab: Error: no server"
	failed := line(0, "s1", logline.ActionCloseFailed, `{"error":"`+cause+`"}`)
	s := apply(t, numbered(append(landing("s1"), complete(0, "s1", ""), failed, at(42, said(0, "s1", idleState)))...)...)
	open := idleMarksOf(t, s, "s1")

	applyNext(t, s, closedByPage(0, "s1"), at(50, said(0, "s1", idleState)))
	closed := idleMarksOf(t, s, "s1")

	want := []idleMarks{{landNote: cause, closable: true}, {ended: true, idleSince: minute(50).UnixMilli()}}
	require.Equal(t, want, []idleMarks{open, closed}, "expected s1 flagged only once its tab is closed")
}

func TestState_Check_and_Apply_refuse_an_unreadable_replacement_as_not_landing_before_its_data(t *testing.T) {
	cases := []struct {
		name string
		// lines bring s1 to where the replacement comes.
		lines []log.Line
		// reason requires what the refusal says.
		reason func(*testing.T, *log.RefusalError)
	}{
		{"of a session that is not landing", []log.Line{opened(0, "p1", "dk-1"), linked(0, "s1", "dk-1")},
			func(t *testing.T, got *log.RefusalError) {
				t.Helper()
				want := &log.RefusalError{Kind: log.Conflict, Text: "session s1 is not landing"}
				require.Equal(t, want, got, "expected the whole refusal")
			}},
		{"of a landing session", landing("s1"), func(t *testing.T, got *log.RefusalError) {
			t.Helper()
			require.Equal(t, log.Invalid, got.Kind, "expected the kind of the refusal")
			require.ErrorContains(t, got, "data of session.replaced is not valid: ", "expected the reason of the refusal")
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t, numbered(c.lines...)...)
			unreadable := line(s.Seq()+1, "s1", logline.ActionReplaced, `{"tab":7}`)

			checked := s.Check(unreadable)
			applied := s.Apply(unreadable)

			var refused *log.RefusalError
			require.ErrorAs(t, applied, &refused, "expected Apply to refuse the line")
			c.reason(t, refused)
			require.Equal(t, applied, checked, "expected Check to refuse as Apply does")
		})
	}
}

func TestState_Check_and_Apply_refuse_a_line_of_a_landing_of_a_session_docket_did_not_start(t *testing.T) {
	cases := []struct {
		name string
		line log.Line
	}{
		{"the request to land", requested(2, "s1")},
		{"the typed land", typed(2, "s1")},
		{"a line that follows a typed land", complete(2, "s1", "")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t, asked(1, "s1", "c1"))

			checked := s.Check(c.line)
			applied := s.Apply(c.line)

			want := &log.RefusalError{Kind: log.Conflict, Text: "Docket did not start this session, so it cannot land it."}
			require.Equal(t, want, checked, "expected Check to refuse the line")
			require.Equal(t, want, applied, "expected Apply to refuse the line")
		})
	}
}

func TestState_Apply_an_end_a_remove_and_a_close_of_a_session_never_heard_of_leave_its_landing_empty(t *testing.T) {
	s := apply(t, ended(1, "s9"), removed(2, "s9"), closedByPage(3, "s9"), asked(4, "s9", "c1"))

	got := boardText(t, s)

	want := `[{"ID":"s9","Project":"/work/shop","Threads":[{"ID":"c1","Question":"Which port?","Settled":"","Answer":"","Reply":""}],` +
		`"FirstAsk":"c1","Tab":"","FirstPrompt":"","Linked":0,` +
		`"Land":{"Requested":0,"Typed":0,"TypedAt":"0001-01-01T00:00:00Z","Note":"","Asked":false,"Pasted":"","HandOff":"","Opening":"",` +
		`"Next":"","Closed":false,"Over":false,"Failed":false,"CloseFailed":false,"Written":false,"Left":false},` +
		`"Ended":false,"ReplacedTab":"","Changed":0,"Removed":0,"LastStopped":0}]`
	require.Equal(t, want, got, "expected the whole entry of s9 in sessions.json")
}

func TestState_Landings_names_a_successor_s_tab_only_of_a_session_with_a_hand_off(t *testing.T) {
	started := logline.Started{Token: "dk-1", Window: "window:w1", Project: "shop", Dir: "/work/shop", Mode: "auto", Prompt: "Build it"}
	successor := opened(0, "s1", "dk-2")
	cases := []struct {
		name string
		// then follows the typed land of s1.
		then []log.Line
		want []board.Landing
	}{
		{"no hand-off yet", []log.Line{successor},
			[]board.Landing{{Session: "s1", Seq: 4, Started: started}}},
		{"a hand-off", []log.Line{complete(0, "s1", "go on"), successor},
			[]board.Landing{{Session: "s1", Seq: 4, Started: started, HandOff: "go on", Next: "dk-2"}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t, numbered(append(landing("s1"), c.then...)...)...)

			got := s.Landings()

			require.Equal(t, c.want, got, "expected the landing of s1")
		})
	}
}

// writtenOf is whether sessions.json holds that the owner wrote to the one
// session on the board since its land.
func writtenOf(t *testing.T, s *board.State) bool {
	t.Helper()
	var sessions []struct {
		Land struct {
			Written bool `json:"Written"`
		} `json:"Land"`
	}
	require.NoError(t, json.Unmarshal([]byte(boardText(t, s)), &sessions), "expected the Board to be a list")
	require.Len(t, sessions, 1, "expected one session on the board")
	return sessions[0].Land.Written
}

func TestState_Apply_marks_a_landing_written_only_by_a_new_prompt_of_the_owner_while_it_is_typed(t *testing.T) {
	const (
		prompted = `{"status":"busy","lastPrompt":"Also add tests","format":"prompt","project":"/work/shop"}`
		kept     = `{"status":"busy","lastPrompt":"Also add tests","samePrompt":true,"format":"prompt","project":"/work/shop"}`
		own      = `{"status":"busy","lastPrompt":"land the plane. Write to /log/handovers/s1.md","format":"prompt","project":"/work/shop"}`
		empty    = `{"status":"busy","lastPrompt":"","format":"prompt","project":"/work/shop"}`
	)
	linkedUp := []log.Line{opened(0, "p1", "dk-1"), linked(0, "s1", "dk-1"), said(0, "s1", prompted)}
	typedLand := append(linkedUp[:3:3], requested(0, "s1"), typed(0, "s1"))
	cases := []struct {
		name  string
		lines []log.Line
		want  bool
	}{
		{"a prompt before any land", linkedUp, false},
		{"a line that keeps the prompt held", append(typedLand[:5:5], said(0, "s1", kept)), false},
		{"a new prompt", append(typedLand[:5:5], said(0, "s1", prompted)), true},
		{"docket's own land message", append(typedLand[:5:5], said(0, "s1", own)), false},
		{"an empty prompt", append(typedLand[:5:5], said(0, "s1", empty)), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t, numbered(slices.Clone(c.lines)...)...)

			got := writtenOf(t, s)

			require.Equal(t, c.want, got, "expected Land.Written of s1 in sessions.json")
		})
	}
}

// keptTabs is the successor's tab as the landing names it, and which tabs the
// state still holds.
type keptTabs struct {
	opening, next  string
	named, unnamed bool
}

func TestState_Apply_two_new_log_files_keep_a_tab_that_only_a_landing_names(t *testing.T) {
	cases := []struct {
		name string
		// restart follows the hand-off of s1, and starts the tab dk-2.
		restart []log.Line
		want    keptTabs
	}{
		{"as the tab to be opened", []log.Line{opening(0, "s1", "dk-2"), opened(0, "p1", "dk-2")},
			keptTabs{opening: "dk-2", named: true}},
		{"as the next tab", []log.Line{opened(0, "s1", "dk-2")},
			keptTabs{next: "dk-2", named: true}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			newFile := plain(0, "docket", log.ActionOpened)
			lines := append(append(landing("s1"), complete(0, "s1", "go on")), c.restart...)
			s := apply(t, numbered(append(lines, opened(0, "p1", "dk-3"), newFile, newFile)...)...)

			landings := s.Landings()
			_, named := s.Session.StartedTab("dk-2")
			_, unnamed := s.Session.StartedTab("dk-3")

			require.Len(t, landings, 1, "expected the landing of s1")
			require.Equal(t, c.want, keptTabs{landings[0].Opening, landings[0].Next, named, unnamed},
				"expected dk-2 kept and dk-3 forgotten")
		})
	}
}
