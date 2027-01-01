// The bytes of the log's lines and of the state files. The files of
// testdata/v2-bytes are what docket writes. They change only when a form changes
// on purpose, with a new version of the line or a new format number of the state
// file. A line or a state file that differs from them otherwise is one docket no
// longer writes as it did. The files of testdata/v1-bytes are read by
// read_test.go and are never written again.

package things_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/logline"
	"docket/internal/things"
	"docket/internal/work"
)

func TestState_writes_each_line_of_the_two_days_and_its_state_files_byte_for_byte(t *testing.T) {
	t.Parallel()
	want, err := os.ReadFile("testdata/v2-bytes/two-days.txt")
	require.NoError(t, err, "setup: read the bytes expected")
	rec := newRecording(t)

	rec.writeLines(t, append(everyAction(), nextDay()...))

	require.Equal(t, string(want), rec.ended(t), "expected each line and state file as expected")
}

// Every Go type docket logs as the data of a line is here, but the server's
// fileOpened, which only the server can build.
func TestState_writes_each_type_of_data_and_its_state_files_byte_for_byte(t *testing.T) {
	t.Parallel()
	want, err := os.ReadFile("testdata/v2-bytes/types.txt")
	require.NoError(t, err, "setup: read the bytes expected")
	rec := newRecording(t)

	// The message and prompt the full session.state line says are unchanged.
	rec.write(t, minute(0), "s1", logline.ActionSessionState, logline.SessionStateLine{
		Status: "idle", LastMessage: odd, LastPrompt: odd})
	rec.writeFullAndEmpty(t, ofEachType())

	require.Equal(t, string(want), rec.ended(t), "expected each line and state file as expected")
}

// A raw value is written compact, with its strings as docket writes any.
func TestState_writes_a_raw_value_of_a_line_byte_for_byte(t *testing.T) {
	t.Parallel()
	want, err := os.ReadFile("testdata/v2-bytes/raw.txt")
	require.NoError(t, err, "setup: read the bytes expected")
	rec := newRecording(t)

	rec.write(t, minute(0), "p1", logline.ActionReportFiled,
		jsontext.Value(`{ "id": "r1", "text": "\/ \u0041 <", "build": "abc", "attachments": [] }`))

	require.Equal(t, string(want), rec.ended(t), "expected the line and each state file as expected")
}

func TestState_reads_back_each_line_of_the_bytes_expected(t *testing.T) {
	t.Parallel()
	for _, path := range []string{"testdata/v2-bytes/two-days.txt", "testdata/v2-bytes/types.txt", "testdata/v2-bytes/raw.txt"} {
		t.Run(path, func(t *testing.T) {
			t.Parallel()
			raw, err := os.ReadFile(path)
			require.NoError(t, err, "setup: read the bytes expected")

			refused := refusedLines(string(raw))

			require.Empty(t, refused, "expected every line to be read")
		})
	}
}

// refusedLines are why each log line of the text, which holds other rows too,
// cannot be read.
func refusedLines(text string) []string {
	var refused []string
	for row := range strings.Lines(text) {
		if !strings.HasPrefix(row, `{"v":`) {
			continue
		}
		if _, err := log.ReadLine([]byte(row)); err != nil {
			refused = append(refused, err.Error())
		}
	}
	return refused
}

// recording is a log and the board its lines are applied to, and a text of what
// both wrote: each line, then the SHA-256 of each state file the line changed or
// why the board refused it, and at the end the text of each state file.
type recording struct {
	file  *memory
	log   *log.Log
	now   time.Time
	board *things.Things
	files map[string][]byte
	text  strings.Builder
}

// writeLines writes each line with the data it has.
func (r *recording) writeLines(t *testing.T, lines []log.Line) {
	t.Helper()
	for _, l := range lines {
		r.write(t, l.At, l.Session, l.Action, l.Data)
	}
}

// writeFullAndEmpty writes each line with every field of its data set, which it
// requires, and then with every field empty. Data of struct{} has one value.
func (r *recording) writeFullAndEmpty(t *testing.T, rows []filledLine) {
	t.Helper()
	for i, row := range rows {
		if row.full == (struct{}{}) {
			r.write(t, minute(2*i), row.session, row.action, row.full)
			continue
		}
		require.Empty(t, unset(reflect.ValueOf(row.full), fmt.Sprintf("%T", row.full)), "setup: expected every field of the full value set")
		r.write(t, minute(2*i), row.session, row.action, row.full)
		r.write(t, minute(2*i+1), row.session, row.action, zeroOf(row.full))
	}
}

func newRecording(t *testing.T) *recording {
	t.Helper()
	r := &recording{file: &memory{}, board: things.New(), files: map[string][]byte{}}
	l, err := log.New(r.file, nil, func() time.Time { return r.now }, func(int, int) {})
	require.NoError(t, err, "setup: an empty log")
	r.log = l
	return r
}

func (r *recording) write(t *testing.T, at time.Time, session, action string, data any) {
	t.Helper()
	r.now = at
	r.file.Reset()
	line, err := r.log.Append(session, action, data)
	require.NoError(t, err, "expected a %s line to be written", action)
	r.text.WriteString(r.file.String())
	if err := r.board.Apply(line); err != nil {
		fmt.Fprintf(&r.text, "  refused: %v\n", err)
		return
	}
	files := texts(t, r.board)
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if !bytes.Equal(files[name], r.files[name]) {
			fmt.Fprintf(&r.text, "  %s.json %x\n", name, sha256.Sum256(files[name]))
		}
	}
	r.files = files
}

// ended is the text with the state files as they are at the end.
func (r *recording) ended(t *testing.T) string {
	t.Helper()
	for _, name := range slices.Sorted(maps.Keys(r.files)) {
		fmt.Fprintf(&r.text, "%s.json %s", name, r.files[name])
	}
	return r.text.String()
}

// memory is a log file in memory. Only what an Append asks of it is there.
type memory struct{ bytes.Buffer }

var errNotAppending = errors.New("not asked of an append")

func (*memory) ReadAt([]byte, int64) (int, error) { return 0, errNotAppending }

func (*memory) Sync() error { return nil }

func (*memory) Truncate(int64) error { return errNotAppending }

// unset names each exported field under v that is zero, a list or a map with
// nothing in it included.
func unset(v reflect.Value, path string) []string {
	if v.IsZero() {
		return []string{path}
	}
	var found []string
	switch v.Kind() {
	case reflect.Pointer:
		if v.Elem().Kind() == reflect.Struct {
			return unset(v.Elem(), path)
		}
	case reflect.Slice:
		if v.Len() == 0 {
			return []string{path}
		}
		if v.Type().Elem().Kind() == reflect.Struct {
			for i := range v.Len() {
				found = append(found, unset(v.Index(i), fmt.Sprintf("%s[%d]", path, i))...)
			}
		}
	case reflect.Map:
		if v.Len() == 0 {
			return []string{path}
		}
		for _, key := range v.MapKeys() {
			found = append(found, unset(v.MapIndex(key), fmt.Sprintf("%s{%v}", path, key))...)
		}
	case reflect.Struct:
		if v.Type() == reflect.TypeFor[time.Time]() {
			return nil
		}
		for field, value := range v.Fields() {
			if field.IsExported() {
				found = append(found, unset(value, path+"."+field.Name)...)
			}
		}
	}
	return found
}

// odd is a text with what a browser would have escaped, U+2028 and a byte that is
// not UTF-8.
const odd = "a <b> & c\u2028d\xff"

// filledLine is a line with every field of its data set.
type filledLine struct {
	session, action string
	full            any
}

// ofEachType is a line of each type, in an order in which the board takes most of
// them.
func ofEachType() []filledLine {
	marked := func(id string) logline.Mark { return logline.Mark{Change: id} }
	at := time.Date(2026, time.December, 20, 9, 30, 0, 1000, time.UTC)
	tests := 2
	ask := func(id string) logline.Ask {
		return logline.Ask{ID: id, Question: odd, Options: []string{odd, "9090"}, Recommendation: odd, Why: odd,
			Details: []logline.Detail{{Title: odd, Body: odd, Option: "9090"}}, Follows: "c9",
			Quoted: &logline.Quote{Question: odd, Answer: odd}}
	}
	models := map[string]logline.ModelTokens{
		"b <model>": {OutputTokens: 1, FreshInputTokens: 2, CachedInputTokens: 3, WrittenInputTokens: 4},
		"a <model>": {OutputTokens: 5, FreshInputTokens: 6, CachedInputTokens: 7, WrittenInputTokens: 8},
	}
	raw := jsontext.Value(`{ "b" : "<x> & y", "a" : [ 1.50, "` + "\u2028" + `" ] }`)
	device := func(endpoint string) logline.Device {
		return logline.Device{Host: "docket", Endpoint: endpoint, P256dh: odd, Auth: odd}
	}
	return []filledLine{
		{"docket", logline.ActionKeys, logline.SigningKey{Private: odd}},
		{"p1", logline.ActionNotifyOn, logline.TurnedOn{Mark: marked("k10"), Device: device("https://push.example/b")}},
		{"p1", logline.ActionNotifyOn, logline.TurnedOn{Mark: marked("k2"), Device: device("https://push.example/a")}},
		{"p1", logline.ActionNotifyOff, logline.TurnedOff{Mark: marked("k3"), Endpoint: "https://push.example/a"}},
		{"docket", logline.ActionForgotten, logline.Forgotten{Endpoint: "https://push.example/none"}},
		{"s1", logline.ActionPosted, logline.Posted{Change: "k4", Project: "/work/<shop>",
			Source: odd, Topic: odd, Kind: "story", Briefing: odd, Blocks: odd, Asks: []logline.Ask{ask("c1"), ask("c2")}}},
		{"p1", logline.ActionAnswered, logline.Answered{Mark: marked("k5"), Thread: "c1", Answer: odd}},
		{"p1", logline.ActionParked, logline.Parked{Mark: marked("k6"), Thread: "c2"}},
		{"p1", logline.ActionUndone, logline.Undone{Mark: marked("k7"), Thread: "c2"}},
		{"p1", logline.ActionSent, logline.Sent{Change: "k8", Session: "s1", Prompt: "b1",
			Answers: []logline.SentAnswer{{Thread: "c1", Answer: odd, Reply: odd}}}},
		{"s1", logline.ActionClaimed, logline.Claimed{Prompt: "b1", Kind: "message"}},
		{"s1", logline.ActionWithdrawn, logline.Withdrawn{Mark: marked("k9"), Threads: []string{"c2"}}},
		{"s1", logline.ActionSessionState, logline.SessionStateLine{
			Status: "idle", WaitingFor: odd, LastMessage: odd, LastPrompt: odd, Project: "/work/<shop>",
			SamePrompt: true, SameMessage: true}},
		{"p1", logline.ActionStarted, logline.Started{Mark: marked("k11"), TabLabel: "dk-1", Tab: "window:w1", Project: odd, Dir: "/work/<shop>",
			Mode: "auto", Model: odd, Prompt: odd, WithoutDirenv: true}},
		{"s2", logline.ActionLinked, logline.Linked{TabLabel: "dk-1"}},
		{"s2", logline.ActionSessionNamed, logline.Named{Name: odd}},
		{"p1", logline.ActionRenamed, logline.Renamed{Mark: marked("k12"), Session: "s2", Name: odd}},
		{"s2", logline.ActionRenameSettled, logline.RenameSettled{Change: "k12"}},
		{"p1", logline.ActionMessaged, logline.Messaged{Mark: marked("k13"), Session: "s2", Prompt: "b2", Text: odd}},
		{"s2", logline.ActionLandRequested, struct{}{}},
		{"s2", logline.ActionLandTyped, struct{}{}},
		{"s2", logline.ActionHandOffPasted, logline.HandOffPasted{Block: odd}},
		{"s2", logline.ActionHandOffAskedAgain, struct{}{}},
		{"s2", logline.ActionHandOffAskFailed, logline.AskFailed{Error: odd}},
		{"s2", logline.ActionHandOffComplete, logline.HandOffComplete{HandOff: odd}},
		{"s2", logline.ActionRestartOpening, logline.RestartOpening{TabLabel: "dk-2"}},
		{"s2", logline.ActionRestartFailed, logline.RestartFailed{Error: odd}},
		{"p1", logline.ActionClosed, logline.Closed{Mark: marked("k14"), Session: "s2", Tab: "window:w1"}},
		{"s2", logline.ActionReplaced, logline.Replaced{TabLabel: "dk-2", CloseError: odd}},
		{"s2", logline.ActionCloseFailed, logline.CloseFailed{Error: odd}},
		{"s2", logline.ActionLandCalledOff, logline.CalledOff{Thread: "c3", Branch: odd}},
		{"s2", logline.ActionCloseLeft, struct{}{}},
		{"s2", logline.ActionLandFailed, struct{}{}},
		{"s2", logline.ActionDocketOff, struct{}{}},
		{"s2", logline.ActionEnded, struct{}{}},
		{"p1", logline.ActionRemoved, logline.Removed{Mark: marked("k15"), Session: "s1", Threads: []string{"c1"}}},
		{"s1", logline.ActionSessionLeft, logline.SessionLeft{Removed: true}},
		{"p1", logline.ActionReportFiled, logline.Filed{Change: "k16", ID: "r1", Text: odd,
			Build: odd, PageCommit: odd, Attachments: []string{odd}, Page: "folder", Model: raw, Messages: raw, Scroll: raw}},
		{"", logline.ActionReviewed, logline.Reviewed{ID: "r1", Bead: "dk-abc"}},
		{"", logline.ActionReportClosed, logline.ReportClosed{ID: "r1", Bead: "dk-abc"}},
		{"", logline.ActionReportRecovered, logline.ReportRecovered{ID: "r9", At: &at, Text: odd, Files: []string{odd}, Bead: "dk-abd"}},
		{"s3", logline.ActionFeedPosted, logline.FeedPosted{Mark: marked("k17"), ID: "f1", Project: "/work/<shop>", Name: odd, Title: odd, Text: odd}},
		{"p1", logline.ActionFeedRead, logline.FeedRead{Mark: marked("k18"), ID: "f1"}},
		{"s3", logline.ActionFeedNoted, logline.FeedNoted{Event: "tab-open", ID: "f2", Project: "/work/<shop>", Name: odd, Title: odd, Text: odd}},
		{"s3", logline.ActionFeedSettled, logline.FeedSettled{ID: "f2"}},
		{"docket", logline.ActionStatus, work.Standing{Unit: "dk-2", Project: "/work/<shop>", Standing: "working", State: odd, Why: odd}},
		{"", logline.ActionProjectKnown, logline.ProjectKnown{Dir: "/work/<blog>"}},
		{"p1", logline.ActionPrioritized, logline.Prioritized{Mark: marked("k19"), ID: "dk-2", Project: odd, Priority: 1}},
		{"p1", logline.ActionSchedulerSwitched, logline.SchedulerSwitched{Mark: marked("k20"), On: true}},
		{"p1", logline.ActionSchedulerSlots, logline.SchedulerSlots{Mark: marked("k21"), Slots: 3}},
		{"scheduler", logline.ActionSchedulerStarted, logline.SchedulerStarted{Bead: "dk-2", Title: odd, Project: "/work/<shop>",
			TabLabel: "dk-3", Tab: "window:w3", Session: "s3", For: "stories"}},
		{"scheduler", logline.ActionSchedulerPasted, logline.SchedulerPasted{Bead: "dk-2", Block: odd, Text: odd}},
		{"scheduler", logline.ActionSchedulerNudged, logline.SchedulerNudged{Bead: "dk-2", TabLabel: "dk-3"}},
		{"scheduler", logline.ActionSchedulerEnded, logline.SchedulerEnded{Bead: "dk-2", Why: odd}},
		{"scheduler", logline.ActionSchedulerDefined, logline.SchedulerDefined{Bead: "dk-2"}},
		{"scheduler", logline.ActionSchedulerLeft, logline.SchedulerLeft{Bead: "dk-2"}},
		{"docket", logline.ActionUnitLeft, logline.UnitLeft{Project: "/work/<shop>", Unit: "dk-2"}},
		{"s4", logline.ActionMergeRequested, logline.MergeRequested{Mark: marked("k22"), Project: "/work/<shop>", Branch: "a&b", Commit: odd}},
		{"s4", logline.ActionMergeLanded, logline.MergeLanded{Project: "/work/<shop>", Branch: "a&b", Commit: odd, Tests: 1}},
		{"s4", logline.ActionMergeFinished, logline.MergeFinished{Project: "/work/<shop>", Branch: "a&b", Push: odd, Batch: "b3", Text: odd}},
		{"s4", logline.ActionMergeRequested, logline.MergeRequested{Mark: marked("k23"), Project: "/work/<shop>", Branch: "c<d", Commit: odd}},
		{"s4", logline.ActionMergeReturned, logline.MergeReturned{Project: "/work/<shop>", Branch: "c<d", Outcome: "conflict", Onto: odd,
			Files: []string{odd}, Log: odd, Tests: &tests, Batch: "b4", Text: odd}},
		{"", logline.ActionBeadCost, logline.BeadCost{Bead: "dk-4", Title: odd, Type: odd, ClosedAt: at, DeliveryMinutes: &tests,
			WorkingMinutes: 3, Models: models, Project: "/work/<shop>", Rule: 2, Parent: &logline.ParentBead{ID: "dk-5", Title: odd}, None: true,
			Roles: []logline.RoleCost{{Role: odd, Runs: 1, WorkingMinutes: 2, Purposes: []string{odd}, Models: models}}}},
		{"", logline.ActionBeadCost, logline.BeadCost{Bead: "dk-6", Title: odd, Type: odd, ClosedAt: at, DeliveryMinutes: &tests,
			WorkingMinutes: 3, Models: models, Project: "/work/<shop>", Rule: 2, Parent: &logline.ParentBead{ID: "dk-5", Title: odd}, None: true,
			Roles: []logline.RoleCost{{Role: odd, Runs: 1, WorkingMinutes: 2, Purposes: []string{odd}, Models: models}}}},
		{"", logline.ActionBeadCost, logline.BeadNone{Project: "/work/<shop>", Bead: "dk-7", Title: odd, Type: odd, ClosedAt: at, Rule: 2, None: true}},
		{"", logline.ActionTranscriptsCost, logline.TranscriptsCost{Project: "/work/<shop>", Transcripts: []logline.Transcript{{
			ID: "a1", Session: "s1", Bead: "dk-4", Role: odd, Description: odd, StartedAt: at, EndedAt: at, Turns: 1, WorkingMinutes: 2, Size: 3,
			Days: []logline.TranscriptDay{{Day: "2026-12-20", NewInput: 1, WrittenInput: 2, CachedInput: 3, Output: 4}}, Purpose: "build"}}}},
	}
}

// zeroOf is a value of the type of v with every field empty.
func zeroOf(v any) any { return reflect.Zero(reflect.TypeOf(v)).Interface() }
