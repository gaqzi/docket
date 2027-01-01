// What the state files hold, and what a start makes of them and of the log.

package things_test

import (
	"cmp"
	"crypto/sha256"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/logjson"
	"docket/internal/logline"
	"docket/internal/merge"
	"docket/internal/things"
)

// loggedActions returns, by package and name, each constant named Action* with a string
// literal in the non-test files of internal/logline and of internal/log.
func loggedActions(t *testing.T) map[string]string {
	t.Helper()
	actions := map[string]string{}
	for pkg, pattern := range map[string]string{"logline": "../logline/*.go", "log": "../log/*.go"} {
		files, err := filepath.Glob(pattern)
		require.NoError(t, err, "expected to list %s", pattern)
		for _, path := range files {
			if !strings.HasSuffix(path, "_test.go") {
				addActions(t, path, pkg, actions)
			}
		}
	}
	return actions
}

func addActions(t *testing.T, path, pkg string, actions map[string]string) {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	require.NoError(t, err, "expected %s to parse", path)
	var specs []*ast.ValueSpec
	ast.Inspect(file, func(n ast.Node) bool {
		if spec, ok := n.(*ast.ValueSpec); ok {
			specs = append(specs, spec)
		}
		return true
	})
	for _, spec := range specs {
		for i, name := range spec.Names {
			if !strings.HasPrefix(name.Name, "Action") || i >= len(spec.Values) {
				continue
			}
			if literal, ok := spec.Values[i].(*ast.BasicLit); ok && literal.Kind == token.STRING {
				value, err := strconv.Unquote(literal.Value)
				require.NoError(t, err, "expected the value of %s to unquote", name.Name)
				actions[pkg+"."+name.Name] = value
			}
		}
	}
}

func actionsOf(lines []log.Line) []string {
	var actions []string
	for _, l := range lines {
		actions = append(actions, l.Action)
	}
	return actions
}

// texts is the text of each state file for the board as it is.
func texts(t *testing.T, s *things.Things) map[string][]byte {
	t.Helper()
	got := map[string][]byte{}
	for _, file := range s.Set().Files() {
		text, err := file.Text()
		require.NoError(t, err, "expected %s to encode", file.Name)
		got[file.Name] = text
	}
	return got
}

// written is the state files after each line of a file, the first before any.
func written(t *testing.T, s *things.Things, lines []log.Line) []map[string][]byte {
	t.Helper()
	after := []map[string][]byte{texts(t, s)}
	for _, l := range lines {
		require.NoError(t, s.Apply(l), "expected line %d, %s, to apply", l.Seq, l.Action)
		after = append(after, texts(t, s))
	}
	return after
}

// begun is the board a start gives on the state files and the lines.
func begun(t *testing.T, files map[string][]byte, lines []log.Line) *things.Things {
	t.Helper()
	s, damaged, err := loadBoard(files, 0, lines[len(lines)-1].Seq)
	require.NoError(t, err, "expected the state files to be read")
	require.Empty(t, damaged, "expected no state file to be damaged")
	for _, l := range lines {
		require.NoError(t, s.Apply(l), "expected line %d, %s, to apply on a start", l.Seq, l.Action)
	}
	return s
}

// requireSameBoard requires a start to give the board docket had, in what the
// state files hold and in what a page is shown.
func requireSameBoard(t *testing.T, want, got *things.Things, how string) {
	t.Helper()
	require.NoError(t, want.CheckSame(got), "expected the same state, %s", how)
	require.Equal(t, want.Shown(), got.Shown(), "expected the same board, %s", how)
	require.Equal(t, want.ChangedSince(0), got.ChangedSince(0), "expected the same cards, sent ones too, %s", how)
	require.Equal(t, want.Landing.Open(), got.Landing.Open(), "expected the same landings, %s", how)
	require.Equal(t, want.LineID(want.Seq()), got.LineID(want.Seq()), "expected the same line id, %s", how)
	wantUndo, _ := want.Thread.LastChange()
	gotUndo, _ := got.Thread.LastChange()
	require.Equal(t, wantUndo, gotUndo, "expected the same undo, %s", how)
}

// day is one file of a log that uses every action.
type day struct {
	name  string
	lines []log.Line
	// before is the board the file starts from.
	before func(t *testing.T) *things.Things
}

func twoDays() []day {
	return []day{
		{"the first file", everyAction(), func(*testing.T) *things.Things { return things.New() }},
		{"the file after it", nextDay(), func(t *testing.T) *things.Things {
			t.Helper()
			return apply(t, everyAction()...)
		}},
	}
}

// twoDaysBeforeTrends is twoDays without the lines that log what beads took.
func twoDaysBeforeTrends() []day {
	return []day{
		{"the first file", everyActionBeforeTrends(), func(*testing.T) *things.Things { return things.New() }},
		{"the file after it", nextDayBeforeTrends(), func(t *testing.T) *things.Things {
			t.Helper()
			return apply(t, everyActionBeforeTrends()...)
		}},
	}
}

func TestEveryAction_is_used_by_the_two_days(t *testing.T) {
	t.Parallel()
	actions := loggedActions(t)
	delete(actions, "log.ActionStarted")

	require.Subset(t, actionsOf(append(everyAction(), nextDay()...)), slices.Collect(maps.Values(actions)), "expected the lines to use every action")
}

// This is what docket rests on: the state files are projections of the log. Those
// from the start of a log file and that file give them as they were at its end.
func TestState_the_state_files_from_the_start_of_a_log_file_and_its_lines_give_those_at_its_end(t *testing.T) {
	t.Parallel()
	for _, tt := range twoDays() {
		t.Run(tt.name, func(t *testing.T) {
			live := tt.before(t)
			after := written(t, live, tt.lines)

			replayed := begun(t, after[0], tt.lines)

			require.Equal(t, asText(after[len(tt.lines)]), asText(texts(t, replayed)), "expected each state file as docket wrote it")
			requireSameBoard(t, live, replayed, "at the end of the file")
		})
	}
}

func asText(files map[string][]byte) map[string]string {
	got := map[string]string{}
	for name, text := range files {
		got[name] = string(text)
	}
	return got
}

// asValues is what the state files say, whatever their formats: a sample of an
// older format compares with what is written today.
func asValues(t *testing.T, files map[string][]byte) map[string]string {
	t.Helper()
	got := map[string]string{}
	for name, text := range files {
		got[name] = values(t, text, "")
	}
	return got
}

// The files in testdata/two-days hold what docket wrote of the two days before the
// code that writes its state files moved. A story which moves code never changes
// them. A story which changes a format on purpose adds a folder beside them. They
// are from before costs.json, transcripts.json and merge.json, so those and the
// lines that change them are left out.
// one-scheduler-3 and two-scheduler-3 are one and two with scheduler.json in
// format 3, the folders ending in scheduler-4 are them in format 4, those ending
// in sessions-5 have sessions.json in format 5 too, and those ending in
// sessions-6 have every file in the formats of lines of version 2, those ending
// in feed-4 have feed.json in format 4 too, those ending in sessions-7 have
// sessions.json in format 7 too, and those ending in sessions-8 have it in
// format 8.
func TestState_writes_the_state_files_as_it_did_before_its_code_moved(t *testing.T) {
	t.Parallel()
	folders := []string{"testdata/two-days/one-sessions-8", "testdata/two-days/two-sessions-8"}
	for i, tt := range twoDaysBeforeTrends() {
		t.Run(tt.name, func(t *testing.T) {
			want := keptDay{FirstDifference: "none", AtTheEnd: asText(readSample(t, folders[i]))}
			rows := linesOf(t, filepath.Join(folders[i], "lines.txt"))

			after := written(t, tt.before(t), tt.lines)
			withoutLaterFiles(after)

			got := keptDay{FirstDifference: firstDifference(rows, rowsOf(tt.lines, after)), AtTheEnd: asText(after[len(tt.lines)])}
			require.Equal(t, want, got, "expected the state files as kept in %s; first difference in lines.txt: %s", folders[i], got.FirstDifference)
		})
	}
}

// withoutLaterFiles takes out of the state files of each line those added since
// the kept days: costs.json, transcripts.json and merge.json.
func withoutLaterFiles(after []map[string][]byte) {
	for _, files := range after {
		delete(files, "costs")
		delete(files, "transcripts")
		delete(files, "merge")
	}
}

// keptDay is what is compared of one day: the first row of its lines.txt that
// differs, and each state file's text at its end.
type keptDay struct {
	FirstDifference string
	AtTheEnd        map[string]string
}

// rowsOf is the rows of lines.txt, "<seq> <kind> <file> <SHA-256 of its text>",
// for the state files as written after each line.
func rowsOf(lines []log.Line, after []map[string][]byte) []string {
	var rows []string
	for i, l := range lines {
		files := after[i+1]
		for _, name := range slices.Sorted(maps.Keys(files)) {
			rows = append(rows, fmt.Sprintf("%d %s %s.json %x", l.Seq, l.Action, name, sha256.Sum256(files[name])))
		}
	}
	return rows
}

// firstDifference quotes the first row that is not as kept, and gives "none" when
// every row is.
func firstDifference(kept, got []string) string {
	for i := range max(len(kept), len(got)) {
		if k, g := rowAt(kept, i), rowAt(got, i); k != g {
			return fmt.Sprintf("kept %q, written %q", k, g)
		}
	}
	return "none"
}

// rowAt is the row at i, empty past the last one.
func rowAt(rows []string, i int) string {
	if i < len(rows) {
		return rows[i]
	}
	return ""
}

// A state file can stay behind: a kill comes before its write, or it cannot be
// written for a while.
func TestState_a_state_file_behind_at_any_line_catches_up_by_itself(t *testing.T) {
	t.Parallel()
	for _, tt := range twoDays() {
		t.Run(tt.name, func(t *testing.T) {
			live := tt.before(t)
			after := written(t, live, tt.lines)

			requireCatchUp(t, live, after, tt.lines)
		})
	}
}

// The two days leave no claim without a state after it.
func TestState_a_state_file_behind_a_claim_catches_up_with_it(t *testing.T) {
	t.Parallel()
	live := things.New()
	lines := numbered(asked(0, "s1", "c1"), said(0, "s1", `{"status":"idle"}`), answered(0, "c1", "8080"),
		sentWith(0, "s1", "b1", "c1", "8080", "a"), claimed(0, "s1", "b1"))

	after := written(t, live, lines)

	require.Contains(t, held(t, live, "sessions"), `"Claimed":true`, "expected the claim to be kept")
	requireCatchUp(t, live, after, lines)
}

// The two days leave no run taken out by another of its bead.
func TestState_a_state_file_behind_a_start_that_takes_a_run_out_catches_up_with_it(t *testing.T) {
	t.Parallel()
	live := things.New()
	lines := numbered(asked(0, "s1", "c1"), storiesStarted(0, "al-e.1", "dk-40", "s1"), runStarted(0, "al-e.1", "dk-41", "s2"))

	after := written(t, live, lines)

	requireCatchUp(t, live, after, lines)
}

// requireCatchUp requires the board docket had from a start with any one state file
// as it was after any earlier line.
func requireCatchUp(t *testing.T, live *things.Things, after []map[string][]byte, lines []log.Line) {
	t.Helper()
	for name := range after[0] {
		for n := range lines {
			now := maps.Clone(after[len(lines)])
			now[name] = after[n][name]
			requireSameBoard(t, live, begun(t, now, lines), "with "+name+" as after "+strconv.Itoa(n)+" lines")
		}
	}
}

// A line from before the answers were in it gives what a line of today does.
func TestState_a_send_logged_without_its_answers_changes_the_same(t *testing.T) {
	t.Parallel()
	before := []log.Line{asked(1, "s1", "c1", "c2"), answered(2, "c1", "8080"), later(3, "c2")}

	old := apply(t, append(slices.Clone(before), sent(4, "s1", "b1"))...)
	today := apply(t, append(slices.Clone(before), sentWith(4, "s1", "b1", "c1", "8080", "a"))...)

	require.Contains(t, held(t, old, "answers"), `"c1: a\n"`, "expected the answer to wait")
	requireSameBoard(t, today, old, "after an old line")
}

// The page's id is any text its header holds, and a line holds it as it was sent
// until the log file is read again, where each invalid byte is U+FFFD.
func TestState_Apply_takes_the_session_of_a_line_as_it_reads_back_from_a_file(t *testing.T) {
	t.Parallel()
	marked := changed(answered(2, "c1", "8080"), "k1")
	marked.Session = "p\xff\xfe"
	raw, err := json.Marshal(marked, logjson.Writing)
	require.NoError(t, err, "setup: encode the line")
	var readBack log.Line
	require.NoError(t, json.Unmarshal(raw, &readBack), "setup: read the line back")
	want := apply(t, asked(1, "s1", "c1"), readBack)

	got := apply(t, asked(1, "s1", "c1"), marked)

	require.NoError(t, want.CheckSame(got), "expected the state of the line read back from a file")
}

// The error is written to stderr, and one state file holds the key that signs
// notifications.
func TestState_CheckSame_names_the_state_files_that_differ_and_nothing_they_hold(t *testing.T) {
	t.Parallel()
	s := apply(t, line(1, "docket", logline.ActionKeys, `{"private":"abc"}`))
	other := apply(t, line(1, "docket", logline.ActionKeys, `{"private":"def"}`))

	err := s.CheckSame(other)

	require.ErrorContains(t, err, "the state files would lose or change what is in [notifications.json]", "expected the file named")
	require.NotContains(t, err.Error(), "abc", "expected no key quoted")
	require.NotContains(t, err.Error(), "def", "expected no key quoted")
}

func TestState_CheckSame_fails_on_an_answer_no_state_file_holds(t *testing.T) {
	t.Parallel()
	s := apply(t, asked(1, "s1", "c1"), answered(2, "c1", "8080"))
	other := apply(t, asked(1, "s1", "c1"), answered(2, "c1", "9090"))

	err := s.CheckSame(other)

	require.ErrorContains(t, err, "the state files would lose or change something no state file holds", "expected the answers told apart")
}

// held is what the state file holds, as JSON.
func held(t *testing.T, s *things.Things, name string) string {
	t.Helper()
	return string(texts(t, s)[name])
}

func TestState_a_closing_line_takes_the_entry_out_of_its_state_file(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, file string
		opening    []log.Line
		closing    log.Line
		// entry is a text the file holds until the closing line.
		entry string
	}{
		{"a report reviewed", "reports", []log.Line{reportFiled(1, "r1")}, line(2, "", logline.ActionReviewed, `{"id":"r1"}`), `"r1"`},
		{"a report's bead closed", "reports", []log.Line{reportFiled(1, "r1"), line(2, "", logline.ActionReviewed, `{"id":"r1","bead":"dk-7"}`)},
			line(3, "", logline.ActionReportClosed, `{"id":"r1","bead":"dk-7"}`), `"r1"`},
		{"an answer picked up", "answers", []log.Line{asked(1, "s1", "c1"), answered(2, "c1", "8080"), sent(3, "s1", "b1")}, claimed(4, "s1", "b1"), `"b1"`},
		{"a message picked up", "answers", []log.Line{messaged(1, "s1", "b1", "Continue")}, claimedMessage(2, "s1", "b1"), `Continue`},
		{"a message whose session is removed", "answers", []log.Line{said(1, "s1", `{"status":"idle"}`), messaged(2, "s1", "b1", "Continue")},
			removed(3, "s1"), `Continue`},
		{"a session gone", "sessions", []log.Line{asked(1, "s1", "c1"), withdrawn(2, "s1", `["c1"]`), called(3, "s1", "Fix fonts"),
			said(4, "s1", `{"status":"idle"}`), turnedOff(5, "s1"), ended(6, "s1")}, plain(7, "s1", logline.ActionSessionLeft), `"s1"`},
		{"a removed session that left asking again", "sessions", []log.Line{said(1, "s1", `{"status":"idle"}`), removed(2, "s1"), leftRemoved(3, "s1")},
			asked(4, "s1", "c1"), `"LeftRemoved":{"s1":true}`},
		{"work gone", "units", []log.Line{status(1, "dk-1", "working")}, line(2, "", logline.ActionUnitLeft, `{"project":"/work/shop","unit":"dk-1"}`), `dk-1`},
		{"a device found gone", "notifications", []log.Line{line(1, "p1", logline.ActionNotifyOn, `{"host":"docket","endpoint":"https://push.example/a","p256dh":"p","auth":"a"}`)},
			line(2, "docket", logline.ActionForgotten, `{"endpoint":"https://push.example/a"}`), `push.example`},
		{"a resend id two log files on", "resends", []log.Line{changed(asked(1, "s1", "c1"), "k1"), withdrawn(2, "s1", `["c1"]`), line(3, "", log.ActionOpened, `{}`)},
			line(4, "", log.ActionOpened, `{}`), `"k1"`},
		{"a run long over", "scheduler", []log.Line{line(1, "scheduler", logline.ActionSchedulerStarted, `{"epic":"dk-2","title":"Phone app","project":"/work/shop","token":"dk-30","window":"window:w1"}`)},
			line(2, "scheduler", "scheduler.left", `{"epic":"dk-2"}`), `"dk-30"`},
		{"a branch finished", "merge", []log.Line{handingIn(1, "s1", "fonts")}, finishing(2, "s1", "fonts", "b1", "Landed"), `"fonts"`},
		{"a branch given back", "merge", []log.Line{handingIn(1, "s1", "fonts")}, returning(2, "s1", "fonts", "b1", "Gone"), `"fonts"`},
		{"an entry marked read", "feed", []log.Line{posting(1, "s1", "f1", "", "Landed shop-12 on main")}, reading(2, "f1"), `shop-12`},
		{"notifications off", "notifications", []log.Line{line(1, "p1", logline.ActionNotifyOn, `{"host":"docket","endpoint":"https://push.example/a","p256dh":"p","auth":"a"}`)},
			line(2, "p1", logline.ActionNotifyOff, `{"endpoint":"https://push.example/a"}`), `push.example`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := apply(t, tt.opening...)
			before := held(t, s, tt.file)

			require.NoError(t, s.Apply(tt.closing), "expected the closing line to apply")

			require.Contains(t, before, tt.entry, "expected the entry after its opening line")
			require.NotContains(t, held(t, s, tt.file), tt.entry, "expected the entry gone after its closing line")
		})
	}
}

func TestState_Apply_keeps_that_a_session_left_removed_by_its_line_alone(t *testing.T) {
	t.Parallel()
	const idle = `{"status":"idle"}`
	tests := []struct {
		name  string
		lines []log.Line
		// want is what sessions.json holds of the sessions that left removed.
		want string
	}{
		{"a line with no data, of a removed session", []log.Line{said(1, "s1", idle), removed(2, "s1"), plain(3, "s1", logline.ActionSessionLeft)},
			`"LeftRemoved":{}`},
		{"a line with no data after that of one removed", []log.Line{said(1, "s1", idle), removed(2, "s1"), leftRemoved(3, "s1"),
			said(4, "s1", idle), plain(5, "s1", logline.ActionSessionLeft)}, `"LeftRemoved":{"s1":true}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := apply(t, tt.lines...)

			got := held(t, s, "sessions")

			require.Contains(t, got, tt.want, "expected what sessions.json keeps of s1")
		})
	}
}

func TestLoad_tells_which_state_files_it_cannot_use_and_quotes_nothing_of_them(t *testing.T) {
	t.Parallel()
	good := texts(t, apply(t, everyAction()...))
	last := len(everyAction())
	at := strconv.Itoa(last)
	tests := []struct {
		name, file, text string
		damaged          []string
		err              string
	}{
		{"an empty one", "answers", "", []string{"answers.json is missing or empty"}, ""},
		{"one cut off", "notifications", string(good["notifications"][:50]), []string{"notifications.json is not whole JSON"}, ""},
		{"one that stops before the line asked for", "units", `{"format":3,"seq":2,"state":{"Statuses":{}}}`, nil, ""},
		{"one of a later docket", "reports", `{"format":5,"seq":90,"state":{}}`, nil, "reports.json has the unknown format 5"},
		{"answers of a later docket", "answers", `{"format":5,"seq":90,"state":{}}`, nil, "answers.json has the unknown format 5"},
		{"one with a field docket does not know", "notifications", `{"format":3,"seq":` + at + `,"state":{"private":"abc","Later":1}}`, nil, "notifications.json does not hold what docket keeps in it"},
		{"one whose state is null", "answers", `{"format":4,"seq":` + at + `,"state":null}`, nil, "answers.json does not hold what docket keeps in it"},
		{"the feed's empty", "feed", "", []string{"feed.json is missing or empty"}, ""},
		{"the feed's cut off", "feed", string(good["feed"][:min(20, len(good["feed"]))]), []string{"feed.json is not whole JSON"}, ""},
		{"the feed of a later docket", "feed", `{"format":5,"seq":90,"state":{}}`, nil, "feed.json has the unknown format 5"},
		{"the merge queue of a later docket", "merge", `{"format":6,"seq":90,"state":{}}`, nil, "merge.json has the unknown format 6"},
		{"the sessions of a later docket", "sessions", `{"format":9,"seq":90,"state":{}}`, nil, "sessions.json has the unknown format 9"},
		{"one ahead of the log", "reports", `{"format":2,"seq":999,"state":{}}`, nil, "reports.json covers line 999 and the log stops at line " + at},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files := maps.Clone(good)
			files[tt.file] = []byte(tt.text)

			s, damaged, err := loadBoard(files, 3, last)

			require.Nil(t, s, "expected no state")
			require.Equal(t, tt.damaged, damaged, "expected each damaged one named")
			require.Equal(t, tt.err, errorText(err), "expected the file named, and nothing it holds")
		})
	}
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func TestLoad_trusts_a_whole_state_file_with_no_entries(t *testing.T) {
	t.Parallel()
	files := texts(t, apply(t, reportFiled(1, "r1")))
	files["reports"] = []byte(`{"format":2,"seq":1,"state":{"Last":1,"Open":{}}}`)

	s, damaged, err := loadBoard(files, 0, 1)

	require.NoError(t, err, "expected the files to be read")
	require.Empty(t, damaged, "expected none damaged")
	require.Empty(t, s.Report.Open(), "expected no report open")
}

// A sample written by the docket that first had state files, with every file in
// format 1. It is never changed: a later format comes with a sample of its own.
// The lines of the next file, a line of today's among them, apply to what it
// holds. It has no scheduler.json: the scheduler is empty, and takes the lines
// of the next file. It has no feed.json either, and the feed starts empty.
func TestLoad_reads_the_state_files_of_the_first_format(t *testing.T) {
	t.Parallel()
	sample := readSample(t, "testdata/state-1")
	want := apply(t, beforeTheFeed()...)

	got, _, err := loadBoard(sample, 0, want.Seq())

	require.NoError(t, err, "expected the sample to be read")
	opened := nextDay()[0]
	require.NoError(t, want.Apply(opened), "expected a new file")
	require.NoError(t, got.Apply(opened), "expected a new file on the sample")
	require.NoError(t, want.CheckSame(got), "expected the board of the lines the sample was written from")
	applyBoth(t, want, got, nextDay()[1:])
	require.NoError(t, want.CheckSame(got), "expected the board of the older lines and the new ones")
}

// applyBoth applies the lines to the board docket had and to the sample.
func applyBoth(t *testing.T, want, got *things.Things, lines []log.Line) {
	t.Helper()
	for _, l := range lines {
		require.NoError(t, want.Apply(l), "expected line %d, %s, to apply", l.Seq, l.Action)
		require.NoError(t, got.Apply(l), "expected line %d, %s, to apply on the sample", l.Seq, l.Action)
	}
}

// state-2 was written from everyAction by the docket that first let a session
// that landed have its tab closed, with every file in format 2. It is never
// changed. answers.json and reports.json are since written in format 3,
// sessions.json in format 4, and the other three as here. It has no
// scheduler.json.
func TestLoad_reads_the_state_files_of_the_second_format(t *testing.T) {
	t.Parallel()
	sample := readSample(t, "testdata/state-2")
	want := apply(t, beforeTheFeed()...)

	got, _, err := loadBoard(sample, 0, want.Seq())

	require.NoError(t, err, "expected the sample to be read")
	wantTexts, sampleTexts := asValues(t, texts(t, want)), asValues(t, sample)
	delete(wantTexts, "answers")
	delete(wantTexts, "sessions")
	delete(wantTexts, "scheduler")
	delete(wantTexts, "feed")
	delete(wantTexts, "costs")
	delete(wantTexts, "transcripts")
	delete(wantTexts, "merge")
	delete(wantTexts, "reports")
	delete(sampleTexts, "reports")
	delete(sampleTexts, "answers")
	delete(sampleTexts, "sessions")
	require.Equal(t, wantTexts, sampleTexts, "expected today's state files of format 2 in the shape of the sample")
	applyBoth(t, want, got, nextDay())
	require.NoError(t, want.CheckSame(got), "expected the board of the older lines and the new ones")
}

// state-3 was written by the docket that first sent messages to a session, with
// answers.json and sessions.json in format 3: from everyAction, whose answer to
// s2 is not picked up, a message to s14 sent with a change id, and s8, removed
// there, leaving. It is never changed either. sessions.json is since written in
// format 4, and reports.json in format 3. It has no scheduler.json.
func TestLoad_reads_the_state_files_of_the_third_format(t *testing.T) {
	t.Parallel()
	sample := readSample(t, "testdata/state-3")
	message := changed(messaged(len(beforeTheFeed())+1, "s14", "b3", "Continue"), "k9")
	left := leftRemoved(message.Seq+1, "s8")
	want := apply(t, append(beforeTheFeed(), message, left)...)

	got, _, err := loadBoard(sample, 0, want.Seq())

	require.NoError(t, err, "expected the sample to be read")
	wantTexts, sampleTexts := asValues(t, texts(t, want)), asValues(t, sample)
	delete(wantTexts, "sessions")
	delete(wantTexts, "scheduler")
	delete(wantTexts, "feed")
	delete(wantTexts, "costs")
	delete(wantTexts, "transcripts")
	delete(wantTexts, "merge")
	delete(wantTexts, "reports")
	delete(sampleTexts, "sessions")
	delete(sampleTexts, "reports")
	require.Equal(t, wantTexts, sampleTexts, "expected today's state files but sessions.json and reports.json in the shape of the sample")
	opened := line(want.Seq()+1, "", log.ActionOpened, `{}`)
	require.NoError(t, want.Apply(opened), "expected a new file")
	require.NoError(t, got.Apply(opened), "expected a new file on the sample")
	require.NoError(t, want.CheckSame(got), "expected the board of the lines the sample was written from")
}

// state-4 was written by the docket that first had the scheduler, with
// scheduler.json in format 2: from everyAction, then the scheduler switched on
// and two runs started. It is never changed either. sessions.json is since
// written in format 4, and reports.json and scheduler.json in format 3.
func TestLoad_reads_the_state_files_with_the_scheduler(t *testing.T) {
	t.Parallel()
	sample := readSample(t, "testdata/state-4")
	n := len(beforeTheFeed())
	want := apply(t, append(beforeTheFeed(), switched(n+1, "true"), runStarted(n+2, "dk-2", "dk-30", "s9"), runStarted(n+3, "dk-8", "dk-31", "s1"))...)

	got, _, err := loadBoard(sample, 0, want.Seq())

	require.NoError(t, err, "expected the sample to be read")
	wantTexts, sampleTexts := asValues(t, texts(t, want)), asValues(t, sample)
	delete(wantTexts, "sessions")
	delete(wantTexts, "feed")
	delete(wantTexts, "costs")
	delete(wantTexts, "transcripts")
	delete(wantTexts, "merge")
	delete(sampleTexts, "sessions")
	delete(wantTexts, "reports")
	delete(sampleTexts, "reports")
	delete(wantTexts, "scheduler")
	delete(sampleTexts, "scheduler")
	require.Equal(t, wantTexts, sampleTexts, "expected today's state files but sessions.json, reports.json and scheduler.json in the shape of the sample")
	opened := line(want.Seq()+1, "", log.ActionOpened, `{}`)
	require.NoError(t, want.Apply(opened), "expected a new file")
	require.NoError(t, got.Apply(opened), "expected a new file on the sample")
	require.NoError(t, want.CheckSame(got), "expected the board of the lines the sample was written from")
}

// state-5 was written by the docket that first renamed a session, with
// sessions.json in format 4: the lines of state-4, then s14 renamed, and s2
// renamed and having run it. It is never changed either. reports.json and
// scheduler.json are since written in format 3.
func TestLoad_reads_the_state_files_with_a_renamed_session(t *testing.T) {
	t.Parallel()
	sample := readSample(t, "testdata/state-5")
	n := len(beforeTheFeed())
	before := append(beforeTheFeed(), switched(n+1, "true"), runStarted(n+2, "dk-2", "dk-30", "s9"), runStarted(n+3, "dk-8", "dk-31", "s1"))
	want := apply(t, append(before, timed(renamed(n+4, "s14", "k10", "Dark theme"), renamed(n+5, "s2", "k11", "Port talk"),
		renameSettled(n+6, "s2", "k11"))...)...)

	got, _, err := loadBoard(sample, 0, want.Seq())

	require.NoError(t, err, "expected the sample to be read")
	wantTexts, sampleTexts := asValues(t, texts(t, want)), asValues(t, sample)
	delete(wantTexts, "feed")
	delete(wantTexts, "costs")
	delete(wantTexts, "transcripts")
	delete(wantTexts, "merge")
	delete(wantTexts, "reports")
	delete(sampleTexts, "reports")
	delete(wantTexts, "scheduler")
	delete(sampleTexts, "scheduler")
	require.Equal(t, wantTexts, sampleTexts, "expected today's state files but reports.json and scheduler.json in the shape of the sample")
	opened := line(want.Seq()+1, "", log.ActionOpened, `{}`)
	require.NoError(t, want.Apply(opened), "expected a new file")
	require.NoError(t, got.Apply(opened), "expected a new file on the sample")
	require.NoError(t, want.CheckSame(got), "expected the board of the lines the sample was written from")
}

// state-6 was written by the docket that first had a feed, with feed.json in
// format 2: the lines of state-5, then the two entries of everyAction and the
// read of the first. It is never changed either. reports.json and
// scheduler.json are since written in format 3.
func TestLoad_reads_the_state_files_with_the_feed(t *testing.T) {
	t.Parallel()
	sample := readSample(t, "testdata/state-6")
	n := len(beforeTheFeed())
	before := append(beforeTheFeed(), switched(n+1, "true"), runStarted(n+2, "dk-2", "dk-30", "s9"), runStarted(n+3, "dk-8", "dk-31", "s1"))
	want := apply(t, append(before, timed(renamed(n+4, "s14", "k10", "Dark theme"), renamed(n+5, "s2", "k11", "Port talk"),
		renameSettled(n+6, "s2", "k11"),
		posting(n+7, "s1", "f1", "", "Landed shop-12 on main"), posting(n+8, "s2", "f2", "Fix fonts", "Landed shop-13 on main"),
		reading(n+9, "f1"))...)...)

	got, damaged, err := loadBoard(sample, 0, want.Seq())

	require.NoError(t, err, "expected the sample to be read")
	require.Empty(t, damaged, "expected no state file to be damaged")
	wantTexts, sampleTexts := asValues(t, texts(t, want)), asValues(t, sample)
	delete(wantTexts, "reports")
	delete(wantTexts, "costs")
	delete(wantTexts, "transcripts")
	delete(wantTexts, "merge")
	delete(sampleTexts, "reports")
	delete(wantTexts, "scheduler")
	delete(sampleTexts, "scheduler")
	require.Equal(t, wantTexts, sampleTexts, "expected today's state files but reports.json and scheduler.json in the shape of the sample")
	opened := line(want.Seq()+1, "", log.ActionOpened, `{}`)
	require.NoError(t, want.Apply(opened), "expected a new file")
	require.NoError(t, got.Apply(opened), "expected a new file on the sample")
	require.NoError(t, want.CheckSame(got), "expected the board of the lines the sample was written from")
}

// state-7 was written by the docket that first kept the reports in beads, with
// reports.json in format 3: the lines of state-6, then r1 gone into a bead, an
// older report recovered with no line of its own, and the older reports gone
// through. It is never changed either. scheduler.json is since written in format
// 3.
func TestLoad_reads_the_state_files_with_the_reports_in_beads(t *testing.T) {
	t.Parallel()
	sample := readSample(t, "testdata/state-7")
	n := len(beforeTheFeed())
	lines := append(beforeTheFeed(), switched(n+1, "true"), runStarted(n+2, "dk-2", "dk-30", "s9"), runStarted(n+3, "dk-8", "dk-31", "s1"))
	lines = append(lines, timed(renamed(n+4, "s14", "k10", "Dark theme"), renamed(n+5, "s2", "k11", "Port talk"),
		renameSettled(n+6, "s2", "k11"),
		posting(n+7, "s1", "f1", "", "Landed shop-12 on main"), posting(n+8, "s2", "f2", "Fix fonts", "Landed shop-13 on main"),
		reading(n+9, "f1"))...)
	lines = append(lines, line(n+10, "", logline.ActionReviewed, `{"id":"r1","bead":"dk-abc1"}`),
		line(n+11, "", logline.ActionReportRecovered, `{"id":"r9","bead":"dk-abc2"}`),
		line(n+12, "", logline.ActionReportsRecovered, `{}`))
	want := apply(t, lines...)

	got, damaged, err := loadBoard(sample, 0, want.Seq())

	require.NoError(t, err, "expected the sample to be read")
	require.Empty(t, damaged, "expected no state file to be damaged")
	wantTexts, sampleTexts := asValues(t, texts(t, want)), asValues(t, sample)
	delete(wantTexts, "costs")
	delete(wantTexts, "transcripts")
	delete(wantTexts, "merge")
	delete(wantTexts, "scheduler")
	delete(sampleTexts, "scheduler")
	require.Equal(t, wantTexts, sampleTexts, "expected today's state files but scheduler.json in the shape of the sample")
	opened := line(want.Seq()+1, "", log.ActionOpened, `{}`)
	require.NoError(t, want.Apply(opened), "expected a new file")
	require.NoError(t, got.Apply(opened), "expected a new file on the sample")
	require.NoError(t, want.CheckSame(got), "expected the board of the lines the sample was written from")
}

// linesWithTrends is what testdata/state-8 was written from.
func linesWithTrends() []log.Line {
	n := len(beforeTheFeed())
	lines := append(beforeTheFeed(), switched(n+1, "true"), runStarted(n+2, "dk-2", "dk-30", "s9"), runStarted(n+3, "dk-8", "dk-31", "s1"))
	lines = append(lines, timed(renamed(n+4, "s14", "k10", "Dark theme"), renamed(n+5, "s2", "k11", "Port talk"),
		renameSettled(n+6, "s2", "k11"),
		posting(n+7, "s1", "f1", "", "Landed shop-12 on main"), posting(n+8, "s2", "f2", "Fix fonts", "Landed shop-13 on main"),
		reading(n+9, "f1"))...)
	lines = append(lines, line(n+10, "", logline.ActionReviewed, `{"id":"r1","bead":"dk-abc1"}`),
		line(n+11, "", logline.ActionReportRecovered, `{"id":"r9","bead":"dk-abc2"}`),
		line(n+12, "", logline.ActionReportsRecovered, `{}`))
	al1, be1 := costed("al-1", "2026-12-01T09:00:00Z"), costedInTwoRoles("be-1", "2026-12-01T10:00:00Z")
	al1.Seq, be1.Seq = n+13, n+14
	return append(lines, timed(al1, be1)...)
}

// state-8 was written by the docket that first kept what beads took, with
// trends.json in format 2: the lines of state-7, then al-1 of the shop logged
// without a delivery time, and be-1 of the blog with one and with two roles. It
// is never changed either. scheduler.json is since written in format 3; the one
// here, of format 2, is read as it stands, with no number of slots set.
func TestLoad_reads_the_state_files_with_the_trends(t *testing.T) {
	t.Parallel()
	sample := readSample(t, "testdata/state-8")
	want := apply(t, linesWithTrends()...)

	got, damaged, err := loadBoard(sample, 0, want.Seq())

	require.NoError(t, err, "expected the sample to be read")
	require.Empty(t, damaged, "expected no state file to be damaged")
	wantTexts, sampleTexts := asValues(t, texts(t, want)), asValues(t, sample)
	delete(wantTexts, "scheduler")
	delete(sampleTexts, "scheduler")
	delete(wantTexts, "merge")
	delete(wantTexts, "costs")
	delete(wantTexts, "transcripts")
	// Of an older docket, and passed over.
	delete(sampleTexts, "trends")
	require.Equal(t, wantTexts, sampleTexts, "expected today's state files but scheduler.json in the shape of the sample")
	opened, again := line(want.Seq()+1, "", log.ActionOpened, `{}`), costed("al-1", "2026-12-02T09:00:00Z")
	again.Seq = want.Seq() + 2
	applyBoth(t, want, got, []log.Line{opened, again})
	require.NoError(t, want.CheckSame(got), "expected the board of the lines the sample was written from")
}

// state-9 was written by the docket that first let the owner set the number of
// slots, with scheduler.json in format 3: the lines of state-8, then 3 slots set.
// It is never changed either. scheduler.json is since written in format 4.
func TestLoad_reads_the_state_files_with_the_number_of_slots(t *testing.T) {
	t.Parallel()
	sample := readSample(t, "testdata/state-9")
	lines := linesWithTrends()
	want := apply(t, append(lines, slotsSet(len(lines)+1, "3"))...)

	got, damaged, err := loadBoard(sample, 0, want.Seq())

	require.NoError(t, err, "expected the sample to be read")
	require.Empty(t, damaged, "expected no state file to be damaged")
	wantTexts, sampleTexts := asValues(t, texts(t, want)), asValues(t, sample)
	delete(wantTexts, "merge")
	delete(wantTexts, "costs")
	delete(wantTexts, "transcripts")
	delete(sampleTexts, "trends")
	delete(wantTexts, "scheduler")
	delete(sampleTexts, "scheduler")
	require.Equal(t, wantTexts, sampleTexts, "expected today's state files but merge.json and scheduler.json in the shape of the sample")
	opened := line(want.Seq()+1, "", log.ActionOpened, `{}`)
	require.NoError(t, want.Apply(opened), "expected a new file")
	require.NoError(t, got.Apply(opened), "expected a new file on the sample")
	require.NoError(t, want.CheckSame(got), "expected the board of the lines the sample was written from")
}

// state-10 was written for the docket that first took branches to land, with
// merge.json in format 2: the lines of state-9, then fonts and cart of the shop
// handed in. It is never changed either. scheduler.json is since written in
// format 4, and merge.json in format 4.
func TestLoad_reads_the_state_files_with_branches_that_wait(t *testing.T) {
	t.Parallel()
	sample := readSample(t, "testdata/state-10")
	lines := linesWithTrends()
	n := len(lines)
	want := apply(t, append(lines, slotsSet(n+1, "3"), handingIn(n+2, "s1", "fonts"), handingIn(n+3, "s2", "cart"))...)

	got, damaged, err := loadBoard(sample, 0, want.Seq())

	require.NoError(t, err, "expected the sample to be read")
	require.Empty(t, damaged, "expected no state file to be damaged")
	wantTexts, sampleTexts := asValues(t, texts(t, want)), asValues(t, sample)
	delete(wantTexts, "costs")
	delete(wantTexts, "transcripts")
	delete(sampleTexts, "trends")
	delete(wantTexts, "scheduler")
	delete(sampleTexts, "scheduler")
	delete(wantTexts, "merge")
	delete(sampleTexts, "merge")
	require.Equal(t, wantTexts, sampleTexts, "expected today's state files but scheduler.json in the shape of the sample")
	require.Equal(t, []merge.Branch{{Session: "s1", Project: "/work/shop", Name: "fonts"}, {Session: "s2", Project: "/work/shop", Name: "cart"}},
		got.Merge.Waiting(), "expected the branches that wait, in the order they came")
}

// state-11 was written by the docket that first had stories written, with
// scheduler.json in format 4: the lines of state-10, then the run that writes the
// stories of al-e.1 and the run that builds it in its place. It is never changed
// either.
// merge.json is since written in format 4.
func TestLoad_reads_the_state_files_with_a_story_run(t *testing.T) {
	t.Parallel()
	sample := readSample(t, "testdata/state-11")
	lines := linesWithTrends()
	n := len(lines)
	want := apply(t, append(lines, slotsSet(n+1, "3"), handingIn(n+2, "s1", "fonts"), handingIn(n+3, "s2", "cart"),
		storiesStarted(n+4, "al-e.1", "dk-40", "s3"), runStarted(n+5, "al-e.1", "dk-41", "s4"))...)

	got, damaged, err := loadBoard(sample, 0, want.Seq())

	require.NoError(t, err, "expected the sample to be read")
	require.Empty(t, damaged, "expected no state file to be damaged")
	wantTexts, sampleTexts := asValues(t, texts(t, want)), asValues(t, sample)
	delete(wantTexts, "costs")
	delete(wantTexts, "transcripts")
	delete(sampleTexts, "trends")
	delete(wantTexts, "merge")
	delete(sampleTexts, "merge")
	require.Equal(t, wantTexts, sampleTexts, "expected today's state files in the shape of the sample")
	opened := line(want.Seq()+1, "", log.ActionOpened, `{}`)
	require.NoError(t, want.Apply(opened), "expected a new file")
	require.NoError(t, got.Apply(opened), "expected a new file on the sample")
	require.NoError(t, want.CheckSame(got), "expected the board of the lines the sample was written from")
}

// state-12 was written by the docket that first counted beads by the second
// rule, with costs.json in format 2: the lines of state-11, then al-2 of the shop
// counted under a parent, and al-3 without a transcript. It is never changed
// either.
// merge.json is since written in format 4.
func TestLoad_reads_the_state_files_with_the_costs(t *testing.T) {
	t.Parallel()
	sample := readSample(t, "testdata/state-12")
	lines := linesWithTrends()
	n := len(lines)
	want := apply(t, append(lines, slotsSet(n+1, "3"), handingIn(n+2, "s1", "fonts"), handingIn(n+3, "s2", "cart"),
		storiesStarted(n+4, "al-e.1", "dk-40", "s3"), runStarted(n+5, "al-e.1", "dk-41", "s4"),
		countedUnderAParent(n+6), countedWithNone(n+7))...)

	got, damaged, err := loadBoard(sample, 0, want.Seq())

	require.NoError(t, err, "expected the sample to be read")
	require.Empty(t, damaged, "expected no state file to be damaged")
	wantTexts, sampleTexts := asValues(t, texts(t, want)), asValues(t, sample)
	delete(wantTexts, "transcripts")
	delete(wantTexts, "merge")
	delete(sampleTexts, "merge")
	require.Equal(t, wantTexts, sampleTexts, "expected today's state files but transcripts.json and merge.json in the shape of the sample")
	opened := line(want.Seq()+1, "", log.ActionOpened, `{}`)
	require.NoError(t, want.Apply(opened), "expected a new file")
	require.NoError(t, got.Apply(opened), "expected a new file on the sample")
	require.NoError(t, want.CheckSame(got), "expected the board of the lines the sample was written from")
}

// countedUnderAParent is the line at seq that counts al-2, a bead of an epic.
func countedUnderAParent(seq int) log.Line {
	l := line(seq, "", logline.ActionBeadCost, `{"project":"/work/shop","bead":"al-2","title":"Count","type":"task",`+
		`"closedAt":"2026-12-02T09:00:00Z","rule":2,"parent":{"id":"al-9","title":"Parser"},"deliveryMinutes":60,"workingMinutes":4,"models":{},`+
		`"roles":[{"role":"main","runs":1,"workingMinutes":4,"purposes":[],`+
		`"models":{"opus":{"outputTokens":30,"freshInputTokens":50,"cachedInputTokens":200,"writtenInputTokens":40}}}]}`)
	l.At = time.Date(2026, time.December, 27, 9, 0, 0, 0, time.UTC)
	return l
}

// countedWithNone is the line at seq that says al-3 has no transcript.
func countedWithNone(seq int) log.Line {
	l := line(seq, "", logline.ActionBeadCost, `{"project":"/work/shop","bead":"al-3","title":"Count","type":"task",`+
		`"closedAt":"2026-12-02T10:00:00Z","rule":2,"none":true}`)
	l.At = time.Date(2026, time.December, 27, 9, 1, 0, 0, time.UTC)
	return l
}

// state-13 was written by the docket that first kept what each session and agent
// took, with transcripts.json in format 2: the lines of state-12, then what a
// look found of a session and its agent in the shop. It is never changed either.
// merge.json is since written in format 4.
func TestLoad_reads_the_state_files_with_the_transcripts(t *testing.T) {
	t.Parallel()
	sample := readSample(t, "testdata/state-13")
	lines := linesWithTrends()
	n := len(lines)
	want := apply(t, append(lines, slotsSet(n+1, "3"), handingIn(n+2, "s1", "fonts"), handingIn(n+3, "s2", "cart"),
		storiesStarted(n+4, "al-e.1", "dk-40", "s3"), runStarted(n+5, "al-e.1", "dk-41", "s4"),
		countedUnderAParent(n+6), countedWithNone(n+7), transcribed(n+8))...)

	got, damaged, err := loadBoard(sample, 0, want.Seq())

	require.NoError(t, err, "expected the sample to be read")
	require.Empty(t, damaged, "expected no state file to be damaged")
	wantTexts, sampleTexts := asValues(t, texts(t, want)), asValues(t, sample)
	delete(wantTexts, "merge")
	delete(sampleTexts, "merge")
	require.Equal(t, wantTexts, sampleTexts, "expected today's state files but merge.json in the shape of the sample")
	opened := line(want.Seq()+1, "", log.ActionOpened, `{}`)
	require.NoError(t, want.Apply(opened), "expected a new file")
	require.NoError(t, got.Apply(opened), "expected a new file on the sample")
	require.NoError(t, want.CheckSame(got), "expected the board of the lines the sample was written from")
}

// state-14 was written by the docket that first carried on with a landing after a
// restart, with merge.json in format 3: the lines of state-13, then fonts landed.
// It is never changed either. merge.json is since written in format 4.
func TestLoad_reads_the_state_files_with_a_branch_that_landed(t *testing.T) {
	t.Parallel()
	sample := readSample(t, "testdata/state-14")
	lines := linesWithTrends()
	n := len(lines)
	want := apply(t, append(lines, slotsSet(n+1, "3"), handingIn(n+2, "s1", "fonts"), handingIn(n+3, "s2", "cart"),
		storiesStarted(n+4, "al-e.1", "dk-40", "s3"), runStarted(n+5, "al-e.1", "dk-41", "s4"),
		countedUnderAParent(n+6), countedWithNone(n+7), transcribed(n+8), landedAt(n+9, "s1", "fonts"))...)

	got, damaged, err := loadBoard(sample, 0, want.Seq())

	require.NoError(t, err, "expected the sample to be read")
	require.Empty(t, damaged, "expected no state file to be damaged")
	wantTexts, sampleTexts := asValues(t, texts(t, want)), asValues(t, sample)
	delete(wantTexts, "merge")
	delete(sampleTexts, "merge")
	require.Equal(t, wantTexts, sampleTexts, "expected today's state files but merge.json in the shape of the sample")
	require.Equal(t, "1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a0b", got.Merge.LandedAt("/work/shop", "fonts"), "expected the commit fonts landed at")
}

// state-15 was written by the docket that first told a page of a session whose
// branch was handed in or left the queue, with merge.json in format 4: the lines
// of state-14. It is never changed either.
func TestLoad_reads_the_state_files_with_the_sessions_whose_branches_changed(t *testing.T) {
	t.Parallel()
	sample := readSample(t, "testdata/state-15")
	lines := linesWithTrends()
	n := len(lines)
	want := apply(t, append(lines, slotsSet(n+1, "3"), handingIn(n+2, "s1", "fonts"), handingIn(n+3, "s2", "cart"),
		storiesStarted(n+4, "al-e.1", "dk-40", "s3"), runStarted(n+5, "al-e.1", "dk-41", "s4"),
		countedUnderAParent(n+6), countedWithNone(n+7), transcribed(n+8), landedAt(n+9, "s1", "fonts"))...)

	got, damaged, err := loadBoard(sample, 0, want.Seq())

	require.NoError(t, err, "expected the sample to be read")
	require.Empty(t, damaged, "expected no state file to be damaged")
	require.Equal(t, asValues(t, texts(t, want)), asValues(t, sample), "expected today's state files in the shape of the sample")
	require.True(t, got.Merge.ChangedAfter("s2", n+2), "expected cart's hand-in to be kept")
}

// linesWithAHandInWhileLanding are the lines of state-15, then a session that
// hands in a branch while it lands.
func linesWithAHandInWhileLanding() []log.Line {
	lines := linesWithTrends()
	n := len(lines)
	return append(lines, slotsSet(n+1, "3"), handingIn(n+2, "s1", "fonts"), handingIn(n+3, "s2", "cart"),
		storiesStarted(n+4, "al-e.1", "dk-40", "s3"), runStarted(n+5, "al-e.1", "dk-41", "s4"),
		countedUnderAParent(n+6), countedWithNone(n+7), transcribed(n+8), landedAt(n+9, "s1", "fonts"),
		opened(n+10, "p9", "dk-90"), linked(n+11, "s90", "dk-90"), requested(n+12, "s90"), typed(n+13, "s90"),
		handingIn(n+14, "s90", "menu"))
}

// state-16 was written by the docket that first had a branch handed in call a
// landing off, with sessions.json in format 5. It is never changed either.
func TestLoad_reads_the_state_files_with_a_branch_handed_in_while_landing(t *testing.T) {
	t.Parallel()
	sample := readSample(t, "testdata/state-16")
	want := apply(t, linesWithAHandInWhileLanding()...)

	got, damaged, err := loadBoard(sample, 0, want.Seq())

	require.NoError(t, err, "expected the sample to be read")
	require.Empty(t, damaged, "expected no state file to be damaged")
	require.Equal(t, asValues(t, texts(t, want)), asValues(t, sample), "expected today's state files in the shape of the sample")
	require.Equal(t, "menu", got.Landing.NewBranch("s90"), "expected the branch handed in since s90 asked to land")
}

// state-17 was written by the docket that first wrote lines of version 2, of the
// lines of state-16. It is never changed either. feed.json is since written in
// format 4.
func TestLoad_reads_the_state_files_of_lines_of_version_2(t *testing.T) {
	t.Parallel()
	sample := readSample(t, "testdata/state-17")
	want := apply(t, linesWithAHandInWhileLanding()...)

	got, damaged, err := loadBoard(sample, 0, want.Seq())

	require.NoError(t, err, "expected the sample to be read")
	require.Empty(t, damaged, "expected no state file to be damaged")
	require.Equal(t, asValues(t, texts(t, want)), asValues(t, sample), "expected today's state files in the shape of the sample")
	opened := line(want.Seq()+1, "", log.ActionOpened, `{}`)
	require.NoError(t, want.Apply(opened), "expected a new file")
	require.NoError(t, got.Apply(opened), "expected a new file on the sample")
	require.NoError(t, want.CheckSame(got), "expected the board of the lines the sample was written from")
}

// state-18 was written by the docket that first put entries of its own on the
// feed, with feed.json in format 4: the lines of state-17, then an entry about a
// tab of s2. It is never changed either. sessions.json is since written in
// format 7.
func TestLoad_reads_the_state_files_with_an_entry_of_dockets(t *testing.T) {
	t.Parallel()
	sample := readSample(t, "testdata/state-18")
	lines := linesWithAHandInWhileLanding()
	want := apply(t, append(lines, notedOfTheTab(len(lines)+1, "s2", "f30"))...)

	got, damaged, err := loadBoard(sample, 0, want.Seq())

	require.NoError(t, err, "expected the sample to be read")
	require.Empty(t, damaged, "expected no state file to be damaged")
	require.Equal(t, asValues(t, texts(t, want)), asValues(t, sample), "expected today's state files in the shape of the sample")
	opened := line(want.Seq()+1, "", log.ActionOpened, `{}`)
	require.NoError(t, want.Apply(opened), "expected a new file")
	require.NoError(t, got.Apply(opened), "expected a new file on the sample")
	require.NoError(t, want.CheckSame(got), "expected the board of the lines the sample was written from")
}

// state-19 was written by the docket that first logged a start without direnv,
// with sessions.json in format 7: the lines of state-18, then such a start. It
// is never changed either. sessions.json is since written in format 8.
func TestLoad_reads_the_state_files_with_a_start_without_direnv(t *testing.T) {
	t.Parallel()
	sample := readSample(t, "testdata/state-19")
	lines := linesWithAHandInWhileLanding()
	lines = append(lines, notedOfTheTab(len(lines)+1, "s2", "f30"))
	want := apply(t, append(lines, startedWithoutDirenv(len(lines)+1, "p1", "dk-91"))...)

	got, damaged, err := loadBoard(sample, 0, want.Seq())

	require.NoError(t, err, "expected the sample to be read")
	require.Empty(t, damaged, "expected no state file to be damaged")
	require.Equal(t, asValues(t, texts(t, want)), asValues(t, sample), "expected today's state files in the shape of the sample")
	opened := line(want.Seq()+1, "", log.ActionOpened, `{}`)
	require.NoError(t, want.Apply(opened), "expected a new file")
	require.NoError(t, got.Apply(opened), "expected a new file on the sample")
	require.NoError(t, want.CheckSame(got), "expected the board of the lines the sample was written from")
}

// state-20 was written by the docket that first logged the model of a start, with
// sessions.json in format 8: the lines of state-19, then such a start. It is
// never changed either.
func TestLoad_reads_the_state_files_with_a_start_on_a_model(t *testing.T) {
	t.Parallel()
	sample := readSample(t, "testdata/state-20")
	lines := linesWithAHandInWhileLanding()
	lines = append(lines, notedOfTheTab(len(lines)+1, "s2", "f30"))
	lines = append(lines, startedWithoutDirenv(len(lines)+1, "p1", "dk-91"))
	want := apply(t, append(lines, startedOnAModel(len(lines)+1, "p1", "dk-92"))...)

	got, damaged, err := loadBoard(sample, 0, want.Seq())

	require.NoError(t, err, "expected the sample to be read")
	require.Empty(t, damaged, "expected no state file to be damaged")
	require.Equal(t, asText(texts(t, want)), asText(sample), "expected today's state files byte for byte")
	opened := line(want.Seq()+1, "", log.ActionOpened, `{}`)
	require.NoError(t, want.Apply(opened), "expected a new file")
	require.NoError(t, got.Apply(opened), "expected a new file on the sample")
	require.NoError(t, want.CheckSame(got), "expected the board of the lines the sample was written from")
}

// startedOnAModel is the line at seq of the start of a tab on a model.
func startedOnAModel(seq int, page, tabLabel string) log.Line {
	return line(seq, page, logline.ActionStarted,
		`{"token":"`+tabLabel+`","window":"window:w92","project":"shop","dir":"/work/shop","mode":"auto","model":"opus","prompt":"Plan the cart"}`)
}

// startedWithoutDirenv is the line at seq of the start of a tab without direnv.
func startedWithoutDirenv(seq int, page, tabLabel string) log.Line {
	return line(seq, page, logline.ActionStarted,
		`{"token":"`+tabLabel+`","window":"window:w91","project":"shop","dir":"/work/shop","mode":"auto","prompt":"Fix the envrc","withoutDirenv":true}`)
}

// transcribed is the line at seq that tells of a session and its agent.
func transcribed(seq int) log.Line {
	l := line(seq, "", logline.ActionTranscriptsCost, transcriptsOfTheShop)
	l.At = time.Date(2026, time.December, 27, 9, 2, 0, 0, time.UTC)
	return l
}

// withoutLeftData takes the data from each session.left line.
func withoutLeftData(lines []log.Line) []log.Line {
	for i := range lines {
		if lines[i].Action == logline.ActionSessionLeft {
			lines[i].Data = []byte(`{}`)
		}
	}
	return lines
}

// A docket with no format for session.left wrote those lines with no data.
func TestLoad_the_state_files_of_an_older_docket_take_the_lines_it_wrote_after_them(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, sample string
	}{
		{"the first format", "testdata/state-1"},
		{"the second format", "testdata/state-2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			after := withoutLeftData(nextDay())
			want := apply(t, append(beforeTheFeed(), after...)...)

			got := begun(t, readSample(t, tt.sample), after)

			require.NoError(t, want.CheckSame(got), "expected the state of a replay of every line")
		})
	}
}

// fieldsOf adds to fields the path of each field docket writes of a value of the
// type, with its omitempty or omitzero when it has one. seen holds the types the walk
// is inside of.
func fieldsOf(of reflect.Type, path string, seen []reflect.Type, fields *[]string) {
	if of == reflect.TypeFor[jsontext.Value]() || of == reflect.TypeFor[time.Time]() || slices.Contains(seen, of) {
		return
	}
	seen = append(seen, of)
	switch of.Kind() {
	case reflect.Pointer:
		fieldsOf(of.Elem(), path, seen, fields)
	case reflect.Slice, reflect.Array:
		fieldsOf(of.Elem(), path+"[]", seen, fields)
	case reflect.Map:
		fieldsOf(of.Elem(), path+"{}", seen, fields)
	case reflect.Struct:
		for field := range of.Fields() {
			fieldOf(field, path, seen, fields)
		}
	}
}

// fieldOf is fieldsOf for one field of a struct. The fields of an embedded struct
// with no name of its own are those of the struct that embeds it.
func fieldOf(field reflect.StructField, path string, seen []reflect.Type, fields *[]string) {
	tag := field.Tag.Get("json")
	name, options, _ := strings.Cut(tag, ",")
	embedded := field.Anonymous && name == ""
	if tag == "-" || !field.IsExported() && !embedded {
		return
	}
	if embedded {
		fieldsOf(field.Type, path, seen, fields)
		return
	}
	at := path + "." + cmp.Or(name, field.Name)
	written := at
	for _, option := range []string{"omitempty", "omitzero"} {
		if strings.Contains(options, option) {
			written += "," + option
		}
	}
	*fields = append(*fields, written)
	fieldsOf(field.Type, at, seen, fields)
}

// stateFields is the fields of what each state file holds, one a line, sorted.
func stateFields(s *things.Things) []string {
	var fields []string
	for _, file := range s.Set().Files() {
		// The projection is reached by its type, which things does not export.
		fieldsOf(reflect.ValueOf(file).FieldByName("holds").Elem().Type(), file.Name, nil, &fields)
	}
	slices.Sort(fields)
	return fields
}

// linesOf is the lines of the file.
func linesOf(t *testing.T, path string) []string {
	t.Helper()
	text, err := os.ReadFile(path)
	require.NoError(t, err, "expected %s to be read", path)
	return strings.Split(strings.TrimSuffix(string(text), "\n"), "\n")
}

// A sample shows only the fields its lines set, so one that is left out when
// empty would pass it unseen. A changed list comes with a new format, and a
// sample and a list of its own.
func TestState_StateFiles_hold_the_fields_of_their_formats(t *testing.T) {
	t.Parallel()
	want := linesOf(t, "testdata/state-20/fields.txt")

	got := stateFields(things.New())

	require.Equal(t, want, got, "expected no field added, renamed or removed without a new format")
}

// leavingOf is the lines that take out of the state files what is over
// with, as "<action> <session or data>".
func leavingOf(t *testing.T, s *things.Things, o outside) []string {
	t.Helper()
	got := []string{}
	for _, e := range s.Leaving(o.board()) {
		data, err := json.Marshal(e.Data, logjson.Writing)
		require.NoError(t, err, "expected the data to encode")
		got = append(got, strings.TrimSpace(e.Action+" "+e.Session+" "+strings.TrimPrefix(string(data), "{}")))
	}
	return got
}

func TestState_Leaving_is_what_is_gone_with_nothing_open(t *testing.T) {
	t.Parallel()
	started := []log.Line{opened(1, "p1", "dk-9"), linked(2, "s6", "dk-9"), requested(3, "s6"), typed(4, "s6")}
	failed := append(slices.Clone(started), complete(5, "s6", "go on"), opening(6, "s6", "dk-10"), line(7, "s6", logline.ActionRestartFailed, `{"error":"no tab"}`))
	onBoard := []log.Line{asked(1, "s6", "c1"), withdrawn(2, "s6", `["c1"]`)}
	const left = "session.left s6"
	tests := []struct {
		name    string
		lines   []log.Line
		outside outside
		want    []string
	}{
		{"a session no process holds", onBoard, outside{}, []string{left}},
		{"a running one", onBoard, outside{runs: []string{"s6"}}, []string{}},
		{"a running one whose end is logged", append(slices.Clone(onBoard), ended(3, "s6")), outside{runs: []string{"s6"}}, []string{}},
		{"one with an answer not picked up", []log.Line{asked(1, "s6", "c1"), answered(2, "c1", "8080"), sent(3, "s6", "b1")}, outside{}, []string{}},
		{"one with a message not picked up", []log.Line{said(1, "s6", `{"status":"idle"}`), messaged(2, "s6", "b1", "Continue")}, outside{}, []string{}},
		{"one whose message is claimed", []log.Line{said(1, "s6", `{"status":"idle"}`), messaged(2, "s6", "b1", "Continue"), claimedMessage(3, "s6", "b1")},
			outside{}, []string{left}},
		{"one docket is landing", started, outside{}, []string{}},
		{"one docket is typing a land into", started[:3], outside{landing: []string{"s6"}}, []string{}},
		{"one docket is restarting", append(slices.Clone(started), complete(5, "s6", "go on"), opening(6, "s6", "dk-10")), outside{}, []string{}},
		{"one whose restart failed", failed, outside{}, []string{}},
		{"one whose restart failed, removed by the owner", append(slices.Clone(failed), removed(8, "s6")), outside{}, []string{left + ` {"removed":true}`}},
		{"one removed by the owner, asked to land again, that docket is landing", append(slices.Clone(failed), removed(8, "s6"), requested(9, "s6")),
			outside{landing: []string{"s6"}}, []string{}},
		{"files that cannot tell, and no end logged", onBoard, outside{blind: true}, []string{}},
		{"files that cannot tell, and its end logged", append(slices.Clone(onBoard), ended(3, "s6")), outside{blind: true}, []string{left}},
		{"one with nothing but a state", []log.Line{said(1, "s6", `{"status":"idle"}`)}, outside{}, []string{left}},
		{"one with nothing but an end", []log.Line{ended(1, "s6")}, outside{}, []string{left}},
		{"one with nothing but docket off", []log.Line{turnedOff(1, "s6")}, outside{}, []string{left}},
		{"work no look finds, and work found", []log.Line{status(1, "dk-1", "working"), status(2, "dk-2", "working")}, outside{found: [][2]string{{"/work/shop", "dk-2"}}},
			[]string{`unit.left  {"project":"/work/shop","unit":"dk-1"}`}},
		{"a project folder not kept yet", onBoard, outside{runs: []string{"s6"}, projects: []string{"/work/shop", "/work/blog", "/work/blog"}}, []string{`project.known  {"dir":"/work/blog"}`}},
		{"one of each kind that is over", []log.Line{runStarted(1, "al-e", "dk-30", "s9"), status(2, "al-e", "landed"), said(3, "s6", `{"status":"idle"}`), status(4, "dk-1", "working")},
			outside{now: minute(1).AddDate(0, 0, 8), found: [][2]string{{"/work/shop", "al-e"}}, projects: []string{"/work/blog"}},
			[]string{left, `scheduler.left scheduler {"epic":"al-e"}`, `unit.left  {"project":"/work/shop","unit":"dk-1"}`, `project.known  {"dir":"/work/blog"}`}},
		{"sessions on the board, then with a name, an end and docket off alone",
			[]log.Line{asked(1, "s4", "c1"), withdrawn(2, "s4", `["c1"]`), called(3, "s3", "Port talk"), ended(4, "s2"), turnedOff(5, "s1")},
			outside{}, []string{"session.left s4", "session.left s3", "session.left s2", "session.left s1"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := leavingOf(t, apply(t, tt.lines...), tt.outside)

			require.Equal(t, tt.want, got, "expected these lines at the start of the new file")
		})
	}
}
