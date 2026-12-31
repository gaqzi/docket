// Docket starting on a log and state files written before lines had a version.

package server_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/logline"
)

func TestServer_takes_of_an_older_line_what_it_took_before_and_after_a_restart(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, members, data, answer string
	}{
		{"the last of an answer that stands twice", ``, `{"card":"c1","answer":"9090","answer":"8080"}`, "a"},
		{"U+FFFD for a byte that is not UTF-8", ``, "{\"card\":\"c1\",\"answer\":\"a\xff\"}", "a\uFFFD"},
		{"U+FFFD for half a character", ``, `{"card":"c1","answer":"yes \ud83d"}`, "yes \uFFFD"},
		{"nothing of a name docket does not know", ``, `{"card":"c1","answer":"8080","later":1}`, "a"},
		{"a line that says version 1 as one with none", `"v":1,`, `{"card":"c1","answer":"9090","answer":"8080"}`, "a"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "log.jsonl")
			writeFile(t, path, postedLine+`{`+tt.members+strings.TrimPrefix(answeredLine("2", tt.data), `{`))
			e := start(t, path)
			e.requireOK(e.send("s1"))
			e = e.restart()

			claimed := e.claim("s1")

			e.requireJSON(`{"batch":"b1","text":"c1: `+tt.answer+`\n"}`, claimed, 200)
		})
	}
}

func TestServer_sends_what_the_cards_held_for_a_send_from_before_lines_held_the_answers(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "log.jsonl")
	writeFile(t, path, postedLine+answeredLine("2", `{"card":"c1","answer":"8080"}`)+
		`{"seq":3,"at":"2026-12-17T10:00:00Z","session":"p1","action":"session.sent","data":{"format":"change","change":"p1:2","session":"s1","batch":"b1"}}`+"\n")
	e := start(t, path)

	claimed := e.claim("s1")

	// 8080 is the first option.
	e.requireJSON(`{"batch":"b1","text":"c1: a\n"}`, claimed, 200)
}

func TestServer_does_not_start_on_a_line_it_does_not_take_and_leaves_the_log(t *testing.T) {
	t.Parallel()
	second := func(members, data string) string {
		return `{` + members + strings.TrimPrefix(answeredLine("2", data), `{`)
	}
	const answer = `{"card":"c1","answer":"8080"}`
	tests := []struct {
		name, line string
	}{
		{"version 0", second(`"v":0,`, answer)},
		{"version 3", second(`"v":3,`, answer)},
		{"a version that is a text", second(`"v":"2",`, answer)},
		{"a format on version 2", second(`"v":2,`, `{"card":"c1","answer":"8080","change":"k1","format":"change"}`)},
		{"a name twice on version 2", second(`"v":2,`, `{"card":"c1","answer":"9090","answer":"8080"}`)},
		{"a byte that is not UTF-8 on version 2", second(`"v":2,`, "{\"card\":\"c1\",\"answer\":\"a\xff\"}")},
		{"such a last line with no newline", strings.TrimSuffix(second(`"v":2,`, "{\"card\":\"c1\",\"answer\":\"a\xff\"}"), "\n")},
		{"a send of answers that holds none", `{"seq":2,"at":"2026-12-17T10:00:00Z","session":"p1","action":"session.sent","data":{"format":"answers","session":"s1","batch":"b1"}}` + "\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := refusedStart(t, postedLine+tt.line)

			requireErrorPrefix(t, err, "cannot read log line 2:")
		})
		t.Run(tt.name+", the log as it was", func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "log.jsonl")
			writeFile(t, path, postedLine+tt.line)

			_, _ = log.Open(path, logline.Turn, func(int, int) {}) //nolint:errcheck // the refusal is the case above

			require.Equal(t, postedLine+tt.line, readText(t, path), "expected the log byte for byte as it was")
		})
	}
}

func TestServer_serves_an_older_report_line_with_the_last_of_each_name_and_its_numbers_kept(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "log.jsonl")
	writeFile(t, path, `{"seq":1,"at":"2026-12-17T10:00:00Z","session":"p1","action":"report.filed","data":{"id":"r1","text":"look","build":"`+reportBuild+
		`","attachments":[],"model":{"tab":"a","n":9007199254740993,"tab":"b"},"messages":[],"scroll":{}}}`+"\n")
	e := start(t, path)

	got := e.do("GET", "/api/reports/r1", "p1", "")

	require.Equal(t, 200, got.status, "expected the report, got %q", got.body)
	require.Contains(t, got.body, `"model":{"n":9007199254740993,"tab":"b"}`, "expected tab once and the number kept")
}

func TestServer_reads_an_older_line_a_log_started_row_names_with_a_name_twice_and_a_bad_byte(t *testing.T) {
	t.Parallel()
	e := start(t, startedLog(t, []row{
		askRow("c12"),
		{"p1", "card.answered", "{\"card\":\"c12\",\"answer\":\"9090\",\"answer\":\"a\xff\",\"change\":\"k1\",\"format\":\"change\"}"},
	}, `"card":"c12",`, named(1, 2), named(2)))
	repeat := changed("k1", answerRequest("c12", "a\uFFFD"))

	again := e.exec(repeat)
	e.requireOK(e.send("s1"))

	e.requireJSON(`{}`, again, 200)
	e.requireJSON(`{"batch":"b1","text":"c12: a`+"\uFFFD"+`\n"}`, e.claim("s1"), 200)
}

func TestServer_writes_new_lines_as_v2_does(t *testing.T) {
	t.Parallel()
	e := fresh(t)

	e.requireJSON(`{"ids":["c1"],"url":"`+docketURL+`"}`, e.postCall(okCall(okAsk("Which port?").with(func(a *ask) { a.Details = nil })).with(func(c *call) { c.Briefing = "a <b> & c\u2028d" })), 200)
	e.requireJSON(`{"id":"r1"}`, e.fileReport(text("cut \xff"), page(pageJSON)), 200)

	got := readText(t, e.path)
	require.True(t, strings.HasPrefix(got, `{"v":2,"seq":1,`), "expected v first, got %q", got)
	require.Contains(t, got, "a <b> & c\u2028d", "expected the text as it is")
	require.Contains(t, got, `"details":[]`, "expected an empty list, not null")
	require.Contains(t, got, "cut \uFFFD", "expected U+FFFD for the bad byte")
	require.NotContains(t, got, `"format"`, "expected no format")
}

func TestServer_starts_a_new_log_file_over_older_lines(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "log.jsonl")
	writeFile(t, path, postedLine+
		`{"seq":2,"at":"2026-12-17T10:00:00Z","session":"s1","action":"cards.withdrawn","data":{"cards":["c1","c2"]}}`+"\n")
	e := startDaily(t, path, &testClock{})

	e.startNewFile()

	require.Equal(t, []string{"log.opened"}, e.fileActions()[:1], "expected a new file")
}

// mainState copies testdata/main-state into a folder: what the docket from
// before lines had a version wrote and showed, its home renamed. It holds a log
// that begins with log.opened and the one before it, their state files, a tab
// started with a change id, an open report and kept replies.
func mainState(t *testing.T) (folder string, shown map[string]any) {
	t.Helper()
	folder = t.TempDir()
	require.NoError(t, os.CopyFS(folder, os.DirFS(filepath.Join("testdata", "main-state"))), "setup: copy the state main wrote")
	raw, err := os.ReadFile(filepath.Join(folder, "shown.json"))
	require.NoError(t, err, "setup: read the board main showed")
	return folder, decodeMap(t, string(raw))
}

// kept is what of a board comes from the log and the state files, not from the
// machine docket runs on.
func kept(shown map[string]any) map[string]any {
	return map[string]any{"sessions": shown["sessions"], "reports": shown["reports"], "feed": shown["feed"]}
}

func TestServer_builds_the_state_files_an_older_docket_wrote_again_from_the_log_once(t *testing.T) {
	t.Parallel()
	folder, want := mainState(t)
	copies := copiesIn(t, folder)

	e, stderr, err := tryStart(t, folder)
	require.NoError(t, err, "expected docket to start")
	shown, _ := e.boardAndSeq()
	_, again, err := tryStart(t, folder)
	require.NoError(t, err, "expected docket to start again")

	require.Contains(t, stderr, "docket built its state files again from the log: sessions.json is of format 5\n", "expected the older format told")
	require.Empty(t, again, "expected them built again only once")
	require.Equal(t, kept(want), kept(shown), "expected the board main showed")
	require.Contains(t, projectionOf(t, folder)["sessions"], `{"format":6,`, "expected today's format")
	require.Equal(t, copies, copiesIn(t, folder), "expected the copies as they were")
}

// copiesIn is the text of each state file of each kept copy of the folder.
func copiesIn(t *testing.T, folder string) map[string]string {
	t.Helper()
	copies := map[string]string{}
	for path, content := range keptIn(t, folder) {
		if strings.HasPrefix(path, "log.from-") {
			copies[path] = content
		}
	}
	require.NotEmpty(t, copies, "setup: expected a copy")
	return copies
}
