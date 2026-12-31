// Reports: filing one, its folder, old formats and what is refused.
//
// Black-box budget: one filed report with its folder is the happy path of that
// boundary, and what is refused, fetched and restarted are rules.

package server_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/logline"
	"docket/internal/server"
)

func TestServer_New_refuses_an_empty_reports_folder(t *testing.T) {
	l, err := log.Open(filepath.Join(t.TempDir(), "log.jsonl"), logline.Turn, func(int, int) {})
	require.NoError(t, err, "expected the log to open")

	_, err = server.New(l, &testClock{}, docketURL, "", pathBd, pathGit, noRex, http.DefaultClient)

	require.ErrorContains(t, err, "reports folder", "expected New to refuse a blank reports folder")
}

func TestServer_a_filed_report_is_one_log_line_and_a_folder_holding_its_files_page_and_seq(t *testing.T) {
	e := fresh(t)
	e.post("s1", "story-1", "Which port?")

	first := e.fileReport(text("the suggested mark is easy to miss"), page(pageJSON), file("shots/card.png", "PNG-1"))
	second := e.fileReport(text("second"), page(pageJSON))

	e.requireJSON(`{"id":"r1"}`, first, 200)
	e.requireJSON(`{"id":"r2"}`, second, 200)
	lines := e.logged()
	require.Len(t, lines, 3, "expected the ask and two report lines in the log")
	require.Equal(t, "p1", lines[1].Session, "expected the report line's session to be the page id")
	require.Equal(t, "report.filed", lines[1].Action, "expected the report line's action")
	require.Equal(t, wantLine("r1", "the suggested mark is easy to miss", "card.png"), decodeMap(t, string(lines[1].Data)), "expected the report line's data: the format marker and no model, messages or scroll")
	require.Equal(t, wantLine("r2", "second"), decodeMap(t, string(lines[2].Data)), "expected the second report line's data, with no attachments as []")
	require.Equal(t, []string{"card.png", "page.json", "seq"}, e.folderEntries("r1"), "expected r1's folder to hold its attachment, page.json and seq, and no log copy")
	require.Equal(t, []string{"page.json", "seq"}, e.folderEntries("r2"), "expected r2's folder to hold page.json and seq")
	require.Equal(t, decodeMap(t, pageJSON), decodeMap(t, e.readFile(filepath.Join(e.reports, "r1", "page.json"))), "expected r1's page.json to hold the page's model, messages and scroll")
	require.Equal(t, "2\n", e.readFile(filepath.Join(e.reports, "r1", "seq")), "expected r1's seq to be its line's number and a newline")
	require.Equal(t, "3\n", e.readFile(filepath.Join(e.reports, "r2", "seq")), "expected r2's seq to be its line's number and a newline")
	require.Equal(t, "PNG-1", e.readFile(filepath.Join(e.reports, "r1", "card.png")), "expected the attachment stored under its base name")
	require.Equal(t, []string{"r1", "r2"}, e.reportFolderNames(), "expected one folder per report")
}

func TestServer_a_report_keeps_the_restoreFrom_marker_of_its_page_as_sent(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		marker string
	}{
		{"a text", `"model"`},
		{"null", `null`},
		{"an empty object", `{}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := fresh(t)
			marked := `{"model":{"page":"p1"},"messages":[],"scroll":{"x":0,"y":0},"restoreFrom":` + tt.marker + `}`

			got := e.fileReport(text("marked"), page(marked))

			e.requireJSON(`{"id":"r1"}`, got, 200)
			require.Equal(t, decodeMap(t, marked), decodeMap(t, e.readFile(filepath.Join(e.reports, "r1", "page.json"))), "expected r1's page.json to hold restoreFrom beside the model, messages and scroll")
		})
	}
}

func TestServer_a_report_posted_without_the_marker_stores_none(t *testing.T) {
	e := fresh(t)

	got := e.fileReport(text("unmarked"), page(pageJSON))

	e.requireJSON(`{"id":"r1"}`, got, 200)
	stored := decodeMap(t, e.readFile(filepath.Join(e.reports, "r1", "page.json")))
	_, marked := stored["restoreFrom"]
	require.False(t, marked, "expected r1's page.json to hold no restoreFrom key")
}

// oldLine is a report.filed line in the format before the folder format.
func oldLine(seq int, id, text string) string {
	return fmt.Sprintf(`{"seq":%d,"at":"2026-12-17T10:00:00Z","session":"p1","action":"report.filed","data":{"id":%q,"text":%q,"build":%q,"attachments":[],"model":{"open":true},"messages":[],"scroll":{"y":0}}}`+"\n", seq, id, text, reportBuild)
}

func newLine(seq int, id, text, page string) string {
	return fmt.Sprintf(`{"seq":%d,"at":"2026-12-17T10:00:00Z","session":"p1","action":"report.filed","data":{"id":%q,"text":%q,"build":%q,"attachments":[],"page":%q}}`+"\n", seq, id, text, reportBuild, page)
}

func TestServer_a_report_filed_before_the_folder_format_is_served_from_its_line_and_its_log_copy_is_untouched(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "log.jsonl")
	writeFile(t, path, oldLine(1, "r1", "old"))
	writeFile(t, filepath.Join(dir, "reports", "r1", "log.jsonl"), oldLine(1, "r1", "old"))
	e := start(t, path)

	got := e.do("GET", "/api/reports/r1", "p1", "")

	require.Equal(t, 200, got.status, "expected the old report to be found")
	d := decodeFiled(t, got.body)
	require.Equal(t, "old", d.Text, "expected the old report's text from its line")
	require.Equal(t, map[string]any{"open": true}, d.Model, "expected the old report's model from its line")
	require.Equal(t, oldLine(1, "r1", "old"), e.readFile(filepath.Join(dir, "reports", "r1", "log.jsonl")), "expected the old report's log copy unchanged")
	require.Equal(t, []string{"log.jsonl"}, e.folderEntries("r1"), "expected no page.json written for the old report")
}

func TestServer_a_log_holding_an_old_and_a_folder_format_report_starts_and_serves_both(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "log.jsonl")
	writeFile(t, path, oldLine(1, "r1", "old")+newLine(2, "r2", "look", "folder"))
	writeFile(t, filepath.Join(dir, "reports", "r2", "page.json"), pageJSON)
	writeFile(t, filepath.Join(dir, "reports", "r2", "seq"), "2\n")
	e := start(t, path)

	oldReport := e.do("GET", "/api/reports/r1", "p1", "")
	newReport := e.do("GET", "/api/reports/r2", "p1", "")

	require.Equal(t, 200, oldReport.status, "expected the old report to be found")
	require.Equal(t, "old", decodeFiled(t, oldReport.body).Text, "expected the old report's text")
	require.Equal(t, map[string]any{"open": true}, decodeFiled(t, oldReport.body).Model, "expected the old report's model")
	require.Equal(t, 200, newReport.status, "expected the new report to be found")
	want := wantFiled("r2", "look")
	want.Attachments = []string{}
	require.Equal(t, want, decodeFiled(t, newReport.body), "expected the new report's line merged with its page.json")
}

func TestServer_New_refuses_a_report_line_of_an_unknown_page_format_naming_the_line_and_value(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "log.jsonl")
	writeFile(t, path, oldLine(1, "r1", "old")+newLine(2, "r2", "look", "tarball"))
	l, err := log.Open(path, logline.Turn, func(int, int) {})
	require.NoError(t, err, "expected the log to open")

	_, err = server.New(l, &testClock{}, docketURL, filepath.Join(dir, "reports"), pathBd, pathGit, noRex, http.DefaultClient, server.WithBuild(reportBuild))

	require.ErrorContains(t, err, "line 2", "expected an error naming line 2 and %q", "tarball")
	require.ErrorContains(t, err, "tarball", "expected an error naming line 2 and %q", "tarball")
}

func TestServer_a_report_line_naming_the_folder_format_with_an_escaped_spelling_is_served_merged_with_its_page(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "log.jsonl")
	writeFile(t, path, `{"seq":1,"at":"2026-12-17T10:00:00Z","session":"p1","action":"report.filed","data":{"id":"r1","text":"look","build":"`+reportBuild+`","attachments":[],"page":"\u0066older"}}`+"\n")
	writeFile(t, filepath.Join(dir, "reports", "r1", "page.json"), pageJSON)
	e := start(t, path)

	got := e.do("GET", "/api/reports/r1", "p1", "")

	require.Equal(t, 200, got.status, "expected the report to be found")
	want := wantFiled("r1", "look")
	want.Attachments = []string{}
	require.Equal(t, want, decodeFiled(t, got.body), "expected the line merged with its page.json though its page value is spelled with an escape")
}

// A report stored before docket refused a name twice may hold one, which only
// a hand-made upload could make.
func TestServer_an_old_report_with_a_name_twice_is_served_with_the_last_value(t *testing.T) {
	t.Parallel()
	const held = `{"tab":"a","tab":"b","in":[{"tab":"a","tab":"cut \ud83d","n":1.50e1,"big":12345678901234567890}]}`
	const read = "{\"tab\":\"b\",\"in\":[{\"tab\":\"cut \ufffd\",\"n\":1.50e1,\"big\":12345678901234567890}]}"
	line := `{"seq":1,"at":"2026-12-17T10:00:00Z","session":"p1","action":"report.filed","data":{"id":"r1","text":"look","build":"` + reportBuild + `","attachments":[]`
	tests := []struct {
		name, log, page string
	}{
		{"in its page.json", line + `,"page":"folder"}}` + "\n", `{"model":` + held + `,"messages":[],"scroll":{}}`},
		{"in its line, which holds the page", line + `,"model":` + held + `,"messages":[],"scroll":{}}}` + "\n", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			path := filepath.Join(dir, "log.jsonl")
			writeFile(t, path, tt.log)
			stored := filepath.Join(dir, "reports", "r1", "page.json")
			writeFile(t, stored, tt.page)
			e := start(t, path)

			got := e.do("GET", "/api/reports/r1", "p1", "")

			require.Equal(t, 200, got.status, "expected the report to be found, got %q", got.body)
			require.Contains(t, got.body, `"model":`+read, "expected each name once, with its last value, and the numbers' text")
			require.Equal(t, "look", decodeFiled(t, got.body).Text, "expected the line's text beside it")
			require.Equal(t, tt.page, e.readFile(stored), "expected the stored page as it was")
		})
	}
}

func TestServer_a_report_posted_with_extra_keys_in_its_page_keeps_only_model_messages_and_scroll(t *testing.T) {
	e := fresh(t)

	filed := e.fileReport(text("look"), page(`{"model":{},"messages":[],"scroll":{},"extra":1}`))
	got := e.do("GET", "/api/reports/r1", "p1", "")

	e.requireJSON(`{"id":"r1"}`, filed, 200)
	require.Equal(t, map[string]any{"model": map[string]any{}, "messages": []any{}, "scroll": map[string]any{}}, decodeMap(t, e.readFile(filepath.Join(e.reports, "r1", "page.json"))), "expected page.json to hold only model, messages and scroll")
	require.Equal(t, 200, got.status, "expected the report to be found")
	require.NotContains(t, decodeMap(t, got.body), "extra", "expected the served report to carry no extra key, got %q", got.body)
}

func TestServer_a_folder_format_report_whose_page_json_is_missing_answers_500_and_writes_the_cause_to_stderr(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "log.jsonl")
	writeFile(t, path, newLine(1, "r1", "look", "folder"))
	stderr := &syncBuffer{}
	e := startWithStderr(t, path, stderr)

	got := e.do("GET", "/api/reports/r1", "p1", "")

	require.Equal(t, 500, got.status, "expected a missing page.json to be a 500")
	require.Contains(t, got.body, "cannot read the page of report r1", "expected the body to say the page cannot be read")
	require.Contains(t, stderr.String(), "page.json", "expected the cause on stderr")
	require.Contains(t, stderr.String(), "no such file", "expected the cause on stderr")
}

func TestServer_New_starts_with_a_report_line_that_has_no_page_key(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "log.jsonl")
	writeFile(t, path, oldLine(1, "r1", "old")+oldLine(2, "r2", "older"))
	l, err := log.Open(path, logline.Turn, func(int, int) {})
	require.NoError(t, err, "expected the log to open")

	h, err := server.New(l, &testClock{}, docketURL, filepath.Join(dir, "reports"), pathBd, pathGit, noRex, http.DefaultClient, server.WithBuild(reportBuild))

	require.NoError(t, err, "expected a log of old-format report lines to start")
	t.Cleanup(h.Close)
}

func TestServer_a_report_can_be_fetched_by_id_and_survives_a_restart(t *testing.T) {
	e := fresh(t)
	e.fileReport(text("look"), page(pageJSON), file("card.png", "PNG-1"))
	want := wantFiled("r1", "look", "card.png")

	before := e.do("GET", "/api/reports/r1", "p1", "")
	e = e.restart()
	after := e.do("GET", "/api/reports/r1", "p1", "")
	missing := e.do("GET", "/api/reports/r9", "p1", "")
	next := e.fileReport(text("again"), page(pageJSON))

	require.Equal(t, 200, before.status, "expected the report to be found")
	require.Equal(t, want, decodeFiled(t, before.body), "expected the report's data")
	require.Equal(t, 200, after.status, "expected the report to be found after a restart")
	require.Equal(t, want, decodeFiled(t, after.body), "expected the report's data after a restart")
	e.requireJSON(`{"error":"No report r9"}`, missing, 404)
	e.requireJSON(`{"id":"r2"}`, next, 200)
}

func TestServer_a_report_on_a_server_given_no_build_names_the_running_binary(t *testing.T) {
	dir := t.TempDir()
	l, err := log.Open(filepath.Join(dir, "log.jsonl"), logline.Turn, func(int, int) {})
	require.NoError(t, err, "expected the log to open")
	srv := httptest.NewTestServer(t, nil)
	h, err := server.New(l, &testClock{}, docketURL, filepath.Join(dir, "reports"), pathBd, pathGit, noRex, http.DefaultClient,
		server.WithAddresses([]string{ownAddress(srv)}))
	require.NoError(t, err, "expected the server to start")
	srv.Config.Handler = h
	startServer(srv)
	t.Cleanup(h.Close)
	t.Cleanup(srv.Close)
	e := &env{t: t, srv: srv}
	want := wantFiled("r1", "look")
	want.Build = server.BuildLabel(debug.ReadBuildInfo())

	filed := e.fileReport(text("look"), page(pageJSON))
	got := e.do("GET", "/api/reports/r1", "p1", "")

	e.requireJSON(`{"id":"r1"}`, filed, 200)
	require.Equal(t, 200, got.status, "expected the report to be found")
	require.Equal(t, want, decodeFiled(t, got.body), "expected the report to carry the running binary's build label")
}

func TestServer_a_report_that_cannot_be_logged_fails_and_leaves_nothing(t *testing.T) {
	e := fresh(t)
	e.log.fail = true

	failed := e.fileReport(text("look"), page(pageJSON), file("card.png", "PNG-1"))
	e.log.fail = false

	require.Equal(t, 500, failed.status, "expected a failed log write to be a 500")
	require.Contains(t, failed.body, "cannot write the log: ", "expected an error beginning %q", "cannot write the log: ")
	require.Equal(t, []logged(nil), e.logged(), "expected nothing logged")
	require.Equal(t, []string(nil), e.reportFolderNames(), "expected no report folder")
	e.requireJSON(`{"id":"r1"}`, e.fileReport(text("look"), page(pageJSON)), 200)
}

func TestServer_refuses_a_report_with_400_and_leaves_nothing_logged_or_written(t *testing.T) {
	tests := []struct {
		name  string
		page  string
		parts []part
		want  string
	}{
		{"no text and no file", "p1", []part{text(" \n\t"), page(pageJSON)}, "a report needs text or a file"},
		{"no Docket-Page header", "", []part{text("look"), page(pageJSON)}, "missing Docket-Page header"},
		{"no page part", "p1", []part{text("look")}, "page is not valid: "},
		{"page that is not JSON", "p1", []part{text("look"), page("{")}, "page is not valid: "},
		{"page that is not an object", "p1", []part{text("look"), page("[1]")}, "page is not valid: "},
		{"page with a name twice", "p1", []part{text("look"), page(`{"model":{"page":"p1","page":"p2"},"messages":[],"scroll":{}}`)}, "page is not valid: "},
		{"page whose messages are not an array", "p1", []part{text("look"), page(`{"model":{},"messages":{},"scroll":{}}`)}, "page is not valid: "},
		{"page without messages", "p1", []part{text("look"), page(`{"model":{},"scroll":{}}`)}, "page is not valid: "},
		{"page without a model", "p1", []part{text("look"), page(`{"messages":[],"scroll":{}}`)}, "page is not valid: "},
		{"page without a scroll", "p1", []part{text("look"), page(`{"model":{},"messages":[]}`)}, "page is not valid: "},
		{"an uppercase page commit", "p1", []part{text("look"), page(`{"model":{},"messages":[],"scroll":{},"commit":"ABC123"}`)}, "page is not valid: "},
		{"a branch name as page commit", "p1", []part{text("look"), page(`{"model":{},"messages":[],"scroll":{},"commit":"main"}`)}, "page is not valid: "},
		{"a -dirty page commit", "p1", []part{text("look"), page(`{"model":{},"messages":[],"scroll":{},"commit":"abc123-dirty"}`)}, "page is not valid: "},
		{"a bare -modified as page commit", "p1", []part{text("look"), page(`{"model":{},"messages":[],"scroll":{},"commit":"-modified"}`)}, "page is not valid: "},
		{"a modified unknown page commit", "p1", []part{text("look"), page(`{"model":{},"messages":[],"scroll":{},"commit":"unknown-modified"}`)}, "page is not valid: "},
		{"a two-line page commit", "p1", []part{text("look"), page(`{"model":{},"messages":[],"scroll":{},"commit":"abc123\nr9 forged"}`)}, "page is not valid: "},
		{"a 65-digit page commit", "p1", []part{text("look"), page(`{"model":{},"messages":[],"scroll":{},"commit":"` + strings.Repeat("a", 65) + `"}`)}, "page is not valid: "},
		{"a number as page commit", "p1", []part{text("look"), page(`{"model":{},"messages":[],"scroll":{},"commit":123}`)}, "page is not valid: "},
		{"two files with one base name", "p1", []part{text("look"), page(pageJSON), file("a/card.png", "1"), file("b/card.png", "2")}, "attachment names must differ and none may be log.jsonl, page.json or seq"},
		{"a file named log.jsonl", "p1", []part{text("look"), page(pageJSON), file("log.jsonl", "1")}, "attachment names must differ and none may be log.jsonl, page.json or seq"},
		{"a file named log.jsonl in a folder", "p1", []part{text("look"), page(pageJSON), file("x/log.jsonl", "1")}, "attachment names must differ and none may be log.jsonl, page.json or seq"},
		{"a file named ..", "p1", []part{text("look"), page(pageJSON), file("..", "1")}, "attachment names must differ and none may be log.jsonl, page.json or seq"},
		{"a file named page.json", "p1", []part{text("look"), page(pageJSON), file("page.json", "1")}, "attachment names must differ and none may be log.jsonl, page.json or seq"},
		{"a file named seq", "p1", []part{text("look"), page(pageJSON), file("seq", "1")}, "attachment names must differ and none may be log.jsonl, page.json or seq"},
		{"more than 20 attachments", "p1", append([]part{text("look"), page(pageJSON)}, numberedFiles(21)...), "a report holds at most 20 attachments"},
		{"an attachment name over 200 bytes", "p1", []part{text("look"), page(pageJSON), file(strings.Repeat("n", 201), "1")}, "an attachment name is at most 200 bytes"},
		{"files over 32 MiB together", "p1", []part{text("look"), page(pageJSON), file("a.bin", strings.Repeat("a", 20<<20)), file("b.bin", strings.Repeat("b", 12<<20+1))}, "attachments over 32 MiB"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := fresh(t)

			got := e.postReport(tt.page, tt.parts...)

			require.True(t, strings.HasPrefix(e.errorText(got, 400), tt.want), "expected an error beginning %q, got %q", tt.want, got.body)
			require.Equal(t, []logged(nil), e.logged(), "expected nothing logged")
			require.Equal(t, []string(nil), e.reportFolderNames(), "expected no report folder")
		})
	}
}

func TestServer_refuses_a_report_that_is_not_multipart(t *testing.T) {
	e := fresh(t)

	got := e.do("POST", "/api/reports", "p1", "text=look")

	require.Equal(t, 400, got.status, "expected the refusal to be a 400")
	require.Contains(t, got.body, "invalid form: ", "expected an error beginning %q", "invalid form: ")
	require.Equal(t, []logged(nil), e.logged(), "expected nothing logged")
}

func TestServer_accepts_a_report_of_files_that_are_exactly_32_MiB_and_one_with_a_file_and_no_text(t *testing.T) {
	e := fresh(t)

	got := e.fileReport(text(""), page(pageJSON), file("a.bin", strings.Repeat("a", 20<<20)), file("b.bin", strings.Repeat("b", 12<<20)))

	e.requireJSON(`{"id":"r1"}`, got, 200)
	stored := len(e.readFile(filepath.Join(e.reports, "r1", "b.bin")))
	require.Equal(t, 12<<20, stored, "expected the second attachment stored whole")
}

// numberedFiles is n empty attachments with distinct names.
func numberedFiles(n int) []part {
	var parts []part
	for i := 1; i <= n; i++ {
		parts = append(parts, file(fmt.Sprintf("f%d.txt", i), ""))
	}
	return parts
}

func TestServer_accepts_a_report_of_20_attachments_and_one_whose_name_is_200_bytes(t *testing.T) {
	e := fresh(t)
	long := strings.Repeat("n", 200)

	twenty := e.fileReport(append([]part{text("look"), page(pageJSON)}, numberedFiles(20)...)...)
	named := e.fileReport(text("look"), page(pageJSON), file(long, ""))

	e.requireJSON(`{"id":"r1"}`, twenty, 200)
	e.requireJSON(`{"id":"r2"}`, named, 200)
	require.Empty(t, e.readFile(filepath.Join(e.reports, "r2", long)), "expected the 200 byte name stored")
}

func (e *env) requirePathFree500(got reply) {
	e.t.Helper()
	require.Equal(e.t, 500, got.status, "expected the failure to be a 500")
	require.NotContains(e.t, got.body, filepath.Dir(e.path), "expected the 500 body to hold no path")
}

func TestServer_a_report_whose_folder_already_exists_moves_it_aside_and_files_the_new_report_under_the_id(t *testing.T) {
	t.Parallel()
	stderr := &syncBuffer{}
	e := startWithStderr(t, filepath.Join(t.TempDir(), "log.jsonl"), stderr)
	earlier := filepath.Join(e.reports, "r1")
	require.NoError(t, os.MkdirAll(earlier, 0o700), "expected the earlier folder to be made")
	require.NoError(t, os.WriteFile(filepath.Join(earlier, "card.png"), []byte("EARLIER"), 0o600), "expected the earlier file to be written")

	e.clock.advance(1000 * time.Hour)
	before := time.Now()

	got := e.fileReport(text("look"), page(pageJSON), file("card.png", "PNG-1"))

	after := time.Now()
	require.Equal(t, reply{status: 200, body: `{"id":"r1"}`}, reply{status: got.status, body: strings.TrimSpace(got.body)}, "expected the report to be filed as r1")
	require.Equal(t, "PNG-1", e.readFile(filepath.Join(e.reports, "r1", "card.png")), "expected the new upload under r1")
	names := e.reportFolderNames()
	require.Len(t, names, 2, "expected the folders r1 and r1.orphan-<unix seconds>")
	require.Equal(t, "r1", names[0], "expected the folders r1 and r1.orphan-<unix seconds>, got %v", names)
	require.Regexp(t, orphanName, names[1], "expected the folders r1 and r1.orphan-<unix seconds>, got %v", names)
	moved := orphanSeconds(t, names[1])
	require.GreaterOrEqual(t, moved, before.Add(1000*time.Hour).Unix(), "expected the suffix of %s to be the clock's Unix seconds", names[1])
	require.LessOrEqual(t, moved, after.Add(1000*time.Hour).Unix(), "expected the suffix of %s to be the clock's Unix seconds", names[1])
	orphan := filepath.Join(e.reports, names[1])
	require.Equal(t, "EARLIER", e.readFile(filepath.Join(orphan, "card.png")), "expected the earlier report's file kept in the orphan")
	require.Len(t, e.logged(), 1, "expected the report logged")
	written := stderr.String()
	require.Contains(t, written, earlier, "expected stderr to name %s and %s", earlier, orphan)
	require.Contains(t, written, orphan, "expected stderr to name %s and %s", earlier, orphan)
}

var orphanName = regexp.MustCompile(`^r1\.orphan-[0-9]+$`)

// orphanSeconds is the number an orphaned folder's name ends in.
func orphanSeconds(t *testing.T, name string) int64 {
	t.Helper()
	seconds, err := strconv.ParseInt(name[strings.LastIndex(name, "-")+1:], 10, 64)
	require.NoError(t, err, "expected %s to end in a number", name)
	return seconds
}

func TestServer_a_report_whose_recording_fails_and_whose_folder_cannot_be_removed_answers_500_without_a_path(t *testing.T) {
	stderr := &syncBuffer{}
	e := startWithStderr(t, filepath.Join(t.TempDir(), "log.jsonl"), stderr)
	placed := filepath.Join(e.reports, "r1")
	e.log.fail = true
	e.log.onFail = func() {
		if err := os.MkdirAll(filepath.Join(placed, "stuck"), 0o700); err != nil {
			t.Error(err)
		}
		if err := os.Chmod(placed, 0o500); err != nil {
			t.Error(err)
		}
	}
	t.Cleanup(func() { require.NoError(t, os.Chmod(placed, 0o700), "expected %s to be writable again", placed) })

	got := e.fileReport(text("look"), page(pageJSON))

	e.requirePathFree500(got)
	require.Contains(t, got.body, "cannot write the log", "expected the body to say the log cannot be written")
	require.Equal(t, "unlinkat "+filepath.Join(placed, "stuck")+": permission denied\n", stderr.String(), "expected the removal failure on the stderr option")
}

func TestServer_a_report_whose_reports_folder_cannot_be_created_answers_500_without_a_path(t *testing.T) {
	stderr := &syncBuffer{}
	e := startWithStderr(t, filepath.Join(t.TempDir(), "log.jsonl"), stderr)
	require.NoError(t, os.RemoveAll(e.reports), "expected the reports folder to be removed")
	require.NoError(t, os.WriteFile(e.reports, []byte("not a folder"), 0o600), "expected a file in place of the reports folder")

	got := e.fileReport(text("look"), page(pageJSON))

	e.requirePathFree500(got)
	require.Equal(t, []logged(nil), e.logged(), "expected nothing logged")
	require.Equal(t, "cannot create the reports folder: mkdir "+e.reports+": not a directory\n", stderr.String(), "expected the public text and its cause on the stderr option")
}

func TestServer_a_report_whose_staging_folder_cannot_be_created_answers_500_without_a_path(t *testing.T) {
	e := fresh(t)
	require.NoError(t, os.MkdirAll(e.reports, 0o500), "expected a reports folder that cannot be written")
	t.Cleanup(func() {
		require.NoError(t, os.Chmod(e.reports, 0o700), "expected the reports folder to be writable again")
	})

	got := e.fileReport(text("look"), page(pageJSON))

	e.requirePathFree500(got)
	require.Equal(t, []logged(nil), e.logged(), "expected nothing logged")
}

// cutOff is a multipart body that ends inside its first part.
func cutOff(name string) string {
	return "--B\r\nContent-Disposition: form-data; name=\"" + name + "\"\r\n\r\nhello"
}

func TestServer_a_body_cut_off_inside_a_part_is_an_invalid_form_not_an_over_size(t *testing.T) {
	for _, name := range []string{"text", "page"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := fresh(t)

			got := e.exec(request{method: "POST", path: "/api/reports", body: cutOff(name), headers: map[string]string{
				"Content-Type": "multipart/form-data; boundary=B", "Docket-Page": "p1"}})

			e.requireRefused(got, 400, "invalid form: ")
			require.NotContains(t, got.body, "is over", "expected no size message for a cut off body")
			require.Equal(t, []logged(nil), e.logged(), "expected nothing logged")
		})
	}
}

func TestServer_an_attachment_that_cannot_be_stored_is_refused_naming_its_base_name_and_no_folder(t *testing.T) {
	t.Parallel()
	stderr := &syncBuffer{}
	e := startWithStderr(t, filepath.Join(t.TempDir(), "log.jsonl"), stderr)
	cutInsideTheAttachment := "--B\r\nContent-Disposition: form-data; name=\"files\"; filename=\"card.png\"\r\n\r\nhello"

	got := e.exec(request{method: "POST", path: "/api/reports", body: cutInsideTheAttachment, headers: map[string]string{
		"Content-Type": "multipart/form-data; boundary=B", "Docket-Page": "p1"}})

	e.requireJSON(`{"error":"cannot store attachment card.png"}`, got, 500)
	require.Contains(t, stderr.String(), "card.png", "expected stderr to name the attachment")
	require.Contains(t, stderr.String(), "unexpected EOF", "expected stderr to name the cause")
	require.Equal(t, []logged(nil), e.logged(), "expected nothing logged")
	require.Equal(t, []string(nil), e.reportFolderNames(), "expected no report folder left")
}

func TestServer_refuses_a_text_over_1_MiB_with_its_size(t *testing.T) {
	e := fresh(t)

	got := e.fileReport(text(strings.Repeat("a", 1<<20+1)), page(pageJSON))

	e.requireRefused(got, 400, "text is over 1048576 bytes")
}
