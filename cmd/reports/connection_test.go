package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/stretchr/testify/require"
)

// The words a record may hold are spelled out in each case rather than shared
// with the code.

// ms is a time of 2026-12-25 UTC as a record holds it.
func ms(hour, minute, second int) int64 {
	return time.Date(2026, 12, 25, hour, minute, second, 0, time.UTC).UnixMilli()
}

// loadJSON is a load of a record; answered is a time or "null".
func loadJSON(atMillis int64, how, served, answered string, entries ...string) string {
	return fmt.Sprintf(`{"page":"p","at":%d,"how":%q,"served":%q,"answered":%s,"entries":[%s]}`,
		atMillis, how, served, answered, strings.Join(entries, ","))
}

// quietLoad is a load with no trouble and no entries, answered as it started.
func quietLoad(atMillis int64) string {
	return loadJSON(atMillis, "navigate", "worker", fmt.Sprint(atMillis))
}

func entryJSON(kind string, atMillis int64) string {
	return fmt.Sprintf(`{%q:%d}`, kind, atMillis)
}

func failedJSON(first, last int64, answered, outcomes, tests string) string {
	return fmt.Sprintf(`{"failed":{"first":%d,"last":%d,"answered":%s,"outcomes":%s,"tests":%s}}`,
		first, last, answered, outcomes, tests)
}

const (
	oneTimeout = `{"timeout":{"count":1,"shortest":10000,"longest":10000}}`
	noTests    = `{"made":0,"offline":0,"worker":0,"other":0,"otherFirst":null}`
)

// pageOf is a page.json whose connection holds the loads.
func pageOf(loads ...string) string {
	return `{"model":{},"messages":[],"scroll":{},"connection":[` + strings.Join(loads, ",") + `]}`
}

// filedWithPage writes a log holding report r1 and, beside it, its page.json,
// and returns the log path and the path of the page.json.
func filedWithPage(t *testing.T, page string) (logPath, pagePath string) {
	t.Helper()
	dir := t.TempDir()
	logPath = filepath.Join(dir, "log.jsonl")
	writeReportFile(t, logPath, `{"seq":1,"at":"2026-01-01T00:00:01Z","session":"s1","action":"report.filed","data":{"id":"r1","text":"cards jump","build":"def456"}}`+"\n")
	pagePath = filepath.Join(dir, "reports", "r1", "page.json")
	writeReportFile(t, pagePath, page)
	return logPath, pagePath
}

// connectionListed lists a report with the page.json and returns what its block
// holds between the page commit line and the files.
func connectionListed(t *testing.T, page string) string {
	t.Helper()
	logPath, pagePath := filedWithPage(t, page)
	var stdout bytes.Buffer

	err := run([]string{"--log", logPath}, &stdout, io.Discard)

	require.NoError(t, err, "expected the listing")
	section, found := strings.CutPrefix(stdout.String(), "r1 2026-01-01T00:00:01Z def456 cards jump\npage commit: unknown\n")
	require.True(t, found, "expected the block to start with its header and page commit, got:\n%s", stdout.String())
	section, found = strings.CutSuffix(section, "files:\n  "+pagePath+"\nactions before it:\n")
	require.True(t, found, "expected the block to end with its files and actions, got:\n%s", stdout.String())
	return section
}

func TestRun_tells_the_connection_record_line_by_line(t *testing.T) {
	page := pageOf(
		loadJSON(ms(14, 0, 0), "navigate", "worker", fmt.Sprint(ms(14, 0, 1))),
		loadJSON(ms(14, 10, 0), "navigate", "worker", fmt.Sprint(ms(14, 10, 1)),
			entryJSON("hidden", ms(14, 20, 0)),
			entryJSON("shown", ms(17, 32, 0)),
			failedJSON(ms(17, 32, 0), ms(17, 32, 14), "null",
				`{"network-error":{"count":1,"shortest":4,"longest":4},"timeout":{"count":2,"shortest":10000,"longest":10003}}`,
				fmt.Sprintf(`{"made":1,"offline":0,"worker":1,"other":1,"otherFirst":%d}`, ms(17, 32, 12))),
			entryJSON("reload", ms(17, 32, 20))),
		loadJSON(ms(17, 32, 23), "reload", "kept-late", "null"),
		loadJSON(ms(17, 33, 0), "navigate", "worker", fmt.Sprint(ms(17, 33, 1))),
	)

	got := connectionListed(t, page)

	want := `connection, by the device's clock:
  (1 page load with no trouble left out)
  2026-12-25T14:10:00Z loaded (navigate), page from docket through its worker, first answer 2026-12-25T14:10:01Z
  2026-12-25T14:20:00Z hidden
  2026-12-25T17:32:00Z shown
  2026-12-25T17:32:00Z checks failed until 2026-12-25T17:32:14Z: 2 timeout (10000-10003 ms), 1 network error (4-4 ms); 1 test: no network 0, worker answered 1, other route answered 1 (first 2026-12-25T17:32:12Z); then no answer
  2026-12-25T17:32:20Z Reload pressed
  2026-12-25T17:32:23Z loaded (reload), kept page as docket did not reply in 3 s, no answer
  2026-12-25T17:33:00Z loaded (navigate), page from docket through its worker, first answer 2026-12-25T17:33:01Z
`
	require.Equal(t, want, got, "expected the record told line by line")
}

func TestRun_tells_a_failed_run_in_its_short_forms(t *testing.T) {
	tests := []struct {
		name     string
		served   string
		answered string
		outcomes string
		tests    string
		want     string
	}{
		{
			name:     "a 5xx comes after the network errors, whose words stay for every count",
			served:   "worker",
			answered: "null",
			outcomes: `{"5xx":{"count":3,"shortest":200,"longest":300},"network-error":{"count":2,"shortest":4,"longest":9}}`,
			tests:    noTests,
			want:     "2 network error (4-9 ms), 3 status 5xx (200-300 ms); then no answer",
		},
		{
			name:     "two tests, no other route and an answer",
			served:   "worker",
			answered: fmt.Sprint(ms(14, 0, 40)),
			outcomes: oneTimeout,
			tests:    `{"made":2,"offline":1,"worker":1,"other":0,"otherFirst":null}`,
			want:     "1 timeout (10000-10000 ms); 2 tests: no network 1, worker answered 1, other route answered 0; then answered 2026-12-25T14:00:40Z",
		},
		{
			name:     "a page no worker served has no worker to answer",
			served:   "docket",
			answered: "null",
			outcomes: oneTimeout,
			tests:    `{"made":1,"offline":0,"worker":0,"other":0,"otherFirst":null}`,
			want:     "1 timeout (10000-10000 ms); 1 test: no network 0, no worker, other route answered 0; then no answer",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			page := pageOf(loadJSON(ms(14, 0, 0), "navigate", tt.served, "null",
				failedJSON(ms(14, 0, 0), ms(14, 0, 30), tt.answered, tt.outcomes, tt.tests)))

			got := connectionListed(t, page)

			_, run, _ := strings.Cut(got, "checks failed until 2026-12-25T14:00:30Z: ")
			require.Equal(t, tt.want+"\n", run, "expected the run's line, in:\n%s", got)
		})
	}
}

func TestRun_tells_how_a_load_started_and_where_its_page_came_from(t *testing.T) {
	tests := []struct {
		name   string
		how    string
		served string
		want   string
	}{
		{name: "from docket with no worker", how: "other", served: "docket", want: "loaded (other), page from docket, no worker"},
		{name: "kept after a network error", how: "back_forward", served: "kept-network-error", want: "loaded (back_forward), kept page after a network error"},
		{name: "kept after a 5xx", how: "navigate", served: "kept-5xx", want: "loaded (navigate), kept page after a status 5xx"},
		{name: "kept after another failure", how: "navigate", served: "kept-other", want: "loaded (navigate), kept page after another failure"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// A reload entry gives a page from docket the trouble that lists it.
			page := pageOf(loadJSON(ms(14, 0, 0), tt.how, tt.served, "null", entryJSON("reload", ms(14, 0, 5))))

			got := connectionListed(t, page)

			want := "connection, by the device's clock:\n" +
				"  2026-12-25T14:00:00Z " + tt.want + ", no answer\n" +
				"  2026-12-25T14:00:05Z Reload pressed\n"
			require.Equal(t, want, got, "expected the line of the load")
		})
	}
}

func TestRun_lists_the_loads_with_trouble_and_the_load_after_each_in_the_order_they_started(t *testing.T) {
	failed := failedJSON(ms(5, 0, 1), ms(5, 0, 11), "null", oneTimeout, noTests)
	page := pageOf(
		quietLoad(ms(8, 0, 0)), // written first, started after the load of 07:00 with its reload
		loadJSON(ms(2, 0, 0), "navigate", "kept-5xx", "null"),
		quietLoad(ms(3, 0, 0)),
		loadJSON(ms(4, 0, 0), "navigate", "worker", "null", entryJSON("hidden", ms(4, 0, 1)), entryJSON("shown", ms(4, 0, 2))),
		loadJSON(ms(5, 0, 0), "navigate", "worker", "null", failed),
		quietLoad(ms(6, 0, 0)),
		loadJSON(ms(7, 0, 0), "navigate", "worker", "null", entryJSON("reload", ms(7, 0, 1))),
		quietLoad(ms(9, 0, 0)),
	)

	got := connectionListed(t, page)

	want := `connection, by the device's clock:
  (2 page loads with no trouble left out)
  2026-12-25T02:00:00Z loaded (navigate), kept page after a status 5xx, no answer
  2026-12-25T03:00:00Z loaded (navigate), page from docket through its worker, first answer 2026-12-25T03:00:00Z
  2026-12-25T05:00:00Z loaded (navigate), page from docket through its worker, no answer
  2026-12-25T05:00:01Z checks failed until 2026-12-25T05:00:11Z: 1 timeout (10000-10000 ms); then no answer
  2026-12-25T06:00:00Z loaded (navigate), page from docket through its worker, first answer 2026-12-25T06:00:00Z
  2026-12-25T07:00:00Z loaded (navigate), page from docket through its worker, no answer
  2026-12-25T07:00:01Z Reload pressed
  2026-12-25T08:00:00Z loaded (navigate), page from docket through its worker, first answer 2026-12-25T08:00:00Z
`
	require.Equal(t, want, got, "expected the loads with trouble and the one after each")
}

func TestRun_tells_in_one_line_that_a_record_has_no_trouble_is_missing_or_cannot_be_read(t *testing.T) {
	// with is a record of one listed load holding the entry.
	with := func(entry string) string {
		return pageOf(loadJSON(ms(14, 0, 0), "navigate", "worker", "null", entry))
	}
	ranWith := func(outcomes, tests string) string {
		return with(failedJSON(ms(14, 0, 0), ms(14, 0, 10), "null", outcomes, tests))
	}
	good := loadJSON(ms(14, 0, 0), "navigate", "worker", "null")
	// changed is a record of a good load with one text of it replaced.
	changed := func(old, replacement string) string {
		return pageOf(strings.Replace(good, old, replacement, 1))
	}
	// The page keeps 8 loads of 20 entries each, and no more.
	loadsOf := func(count int) string {
		return pageOf(slices.Repeat([]string{quietLoad(ms(1, 0, 0))}, count)...)
	}
	entriesOf := func(count int) string {
		return with(strings.Join(slices.Repeat([]string{entryJSON("hidden", ms(14, 0, 1))}, count), ","))
	}
	const (
		unread = "connection: cannot be read\n"
		none   = "connection: not recorded\n"
	)
	tests := []struct {
		name string
		page string
		want string
	}{
		{"three loads, none of them trouble", pageOf(quietLoad(ms(1, 0, 0)), quietLoad(ms(2, 0, 0)), quietLoad(ms(3, 0, 0))), "connection: no failed check in the last 3 page loads\n"},
		{"one load, hidden but no trouble", with(entryJSON("hidden", ms(14, 0, 1))), "connection: no failed check in the last page load\n"},
		{"as many loads as the page keeps", loadsOf(8), "connection: no failed check in the last 8 page loads\n"},
		{"one load more than the page keeps", loadsOf(9), unread},
		{"as many entries in a load as the page keeps", entriesOf(20), "connection: no failed check in the last page load\n"},
		{"one entry more than the page keeps", entriesOf(21), unread},
		{"an empty array", pageOf(), none},
		{"no connection", `{"model":{},"messages":[],"scroll":{}}`, none},
		{"a page.json that is not JSON", "{", unread},
		{"a connection that is not an array", `{"connection":{}}`, unread},
		{"a load that is not an object", pageOf(`7`), unread},
		{"a served that would forge a line", changed(`"worker"`, `"x\nr9 forged"`), unread},
		{"a how it does not allow", changed(`"navigate"`, `"teleport"`), unread},
		{"a page that is not a text", changed(`"page":"p"`, `"page":7`), unread},
		{"a time that is a text", changed(`"answered":null`, `"answered":"x\u001b[2J"`), unread},
		{"a time that is null", changed(fmt.Sprintf(`"at":%d`, ms(14, 0, 0)), `"at":null`), unread},
		{"a time that is no whole number", changed(`"answered":null`, `"answered":1.5`), unread},
		{"a load with a key too many", changed(`"page":"p"`, `"page":"p","note":"x"`), unread},
		{"a load with a key in another case", changed(`"how"`, `"How"`), unread},
		{"a load with a key missing", changed(`"how":"navigate",`, ``), unread},
		{"one bad load among good ones", pageOf(good, `{}`), unread},
		{"an entry of no kind", with(`{}`), unread},
		{"an entry of an unknown kind", with(`{"typed":1}`), unread},
		{"an entry of two kinds", with(`{"hidden":1,"shown":2}`), unread},
		{"a run with a key too many", with(`{"failed":{"first":1,"last":2,"answered":null,"outcomes":{},"tests":` + noTests + `,"note":"x"}}`), unread},
		{"an outcome of an unknown name", ranWith(`{"4xx":{"count":1,"shortest":1,"longest":1}}`, noTests), unread},
		{"an outcome with a key too many", ranWith(`{"timeout":{"count":1,"shortest":1,"longest":1,"note":"x"}}`, noTests), unread},
		{"a count that is a text", ranWith(`{"timeout":{"count":"1","shortest":1,"longest":1}}`, noTests), unread},
		{"tests with a key too many", ranWith(oneTimeout, `{"made":0,"offline":0,"worker":0,"other":0,"otherFirst":null,"note":"x"}`), unread},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := connectionListed(t, tt.page)

			require.Equal(t, tt.want, got, "expected the one line about the connection")
		})
	}
}

// requireSafeConnection requires that the listing tells of the connection and
// holds no control character but its newlines.
func requireSafeConnection(t *testing.T, listed string) {
	t.Helper()
	require.Contains(t, listed, "\npage commit: unknown\nconnection", "expected the listing to tell of the connection")
	for _, c := range listed {
		require.False(t, c != '\n' && unicode.IsControl(c), "expected no control character in %q", listed)
	}
}

func FuzzRun_prints_no_control_character_from_a_page(f *testing.F) {
	f.Add(pageOf(quietLoad(ms(14, 0, 0))))
	f.Add(pageOf(loadJSON(ms(14, 0, 0), "reload", "kept-late", "null", entryJSON("reload", ms(14, 0, 1)))))
	f.Add(`{"connection":[{"page":"\u001b[2J","how":"\r"}]}`)
	f.Add("{\x1b")
	f.Fuzz(func(t *testing.T, page string) {
		logPath, _ := filedWithPage(t, page)
		var stdout bytes.Buffer

		err := run([]string{"--log", logPath}, &stdout, io.Discard)

		require.NoError(t, err, "expected the listing whatever page.json holds")
		requireSafeConnection(t, stdout.String())
	})
}

func TestRun_lists_every_report_when_a_page_json_cannot_be_read(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "log.jsonl")
	writeReportFile(t, logPath, `{"seq":1,"at":"2026-01-01T00:00:01Z","session":"s1","action":"report.filed","data":{"id":"r1","text":"cards jump","build":"def456"}}`+"\n"+
		`{"seq":2,"at":"2026-01-01T00:00:02Z","session":"s1","action":"report.filed","data":{"id":"r2","text":"cards stick","build":"def456"}}`+"\n")
	// A directory in the place of page.json is there and cannot be read.
	pagePath := filepath.Join(dir, "reports", "r1", "page.json")
	require.NoError(t, os.MkdirAll(pagePath, 0o700), "expected a directory in the place of page.json")
	var stdout bytes.Buffer

	err := run([]string{"--log", logPath}, &stdout, io.Discard)

	require.NoError(t, err, "expected the listing though one page.json cannot be read")
	want := "r1 2026-01-01T00:00:01Z def456 cards jump\n" +
		"page commit: unknown\n" +
		"connection: cannot be read\n" +
		"files:\n" +
		"  " + pagePath + "\n" +
		"actions before it:\n" +
		"r2 2026-01-01T00:00:02Z def456 cards stick\n" +
		"page commit: unknown\n" +
		"connection: not recorded\n" +
		"actions before it:\n" +
		`  1 2026-01-01T00:00:01Z report.filed s1 {"id":"r1","text":"cards jump","build":"def456"}` + "\n"
	require.Equal(t, want, stdout.String(), "expected both reports listed, the first with no readable connection")
}
