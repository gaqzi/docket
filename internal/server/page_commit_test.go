// The commit of the page a report is filed from: the shell hands it to the
// page, the page sends it back with a report, and the report's line holds it.
// Which values are refused is a case of the refusal table in server_test.go.
// That the page keeps the commit with a report and sends it is tested on the
// page.

package server_test

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/server"
)

// startAtCommit starts a server on the log at path whose build label is commit.
func startAtCommit(t *testing.T, path, commit string) *env {
	t.Helper()
	l, err := log.Open(path, func(int, int) {})
	require.NoError(t, err, "expected the log to open")
	fl := &failingLog{Log: l}
	reports := filepath.Join(filepath.Dir(path), "reports")
	srv := httptest.NewUnstartedServer(nil)
	h, err := server.New(fl, &testClock{}, docketURL, reports, pathBd, pathGit, noRex, http.DefaultClient,
		server.WithBuild(commit), server.WithAddresses([]string{srv.Listener.Addr().String()}))
	require.NoError(t, err, "expected the server to start")
	srv.Config.Handler = h
	srv.Start()
	t.Cleanup(h.Close)
	t.Cleanup(srv.Close)
	return &env{t: t, path: path, reports: reports, log: fl, srv: srv}
}

func freshAtCommit(t *testing.T, commit string) *env {
	t.Helper()
	return startAtCommit(t, filepath.Join(t.TempDir(), "log.jsonl"), commit)
}

// pageCommitFlag is the JSON string of the page's commit in the shell's flags,
// after the page id.
var pageCommitFlag = regexp.MustCompile(`flags: \{page: "[^"]*",[^}]*\bpageCommit: ("(?:[^"\\]|\\.)*")`)

func pageCommitIn(t *testing.T, shell string) string {
	t.Helper()
	m := pageCommitFlag.FindStringSubmatch(shell)
	require.NotNil(t, m, "expected the shell to carry pageCommit after page in its flags")
	return m[1]
}

func TestServer_a_served_page_names_the_commit_of_the_docket_that_serves_it(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		commit  string
		address string
		want    string
	}{
		{"the board page", "abc123", "/", `"abc123"`},
		{"the work page", "abc123", "/work", `"abc123"`},
		{"the backlog page", "abc123", "/backlog", `"abc123"`},
		{"the style guide", "abc123", "/_internal/style-guide/", `"abc123"`},
		{"a modified build", "abc123-modified", "/", `"abc123-modified"`},
		{"an unknown build", "unknown", "/", `"unknown"`},
		{"a label that would close the script", "</script>", "/", `"\u003c/script\u003e"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := freshAtCommit(t, tt.commit)

			got := e.do("GET", tt.address, "", "")

			require.Equal(t, tt.want, pageCommitIn(t, got.body), "expected the JSON of the server's commit as pageCommit")
		})
	}
}

func TestServer_a_new_commit_with_the_same_page_files_is_not_a_new_page_build(t *testing.T) {
	t.Parallel()
	before := freshAtCommit(t, "abc123")
	after := freshAtCommit(t, "def456")

	_, first := before.get("/")
	_, second := after.get("/")

	require.Equal(t, first.Get("Docket-Page-Build"), second.Get("Docket-Page-Build"), "expected one page build id for both commits")
}

func TestServer_a_report_from_a_page_older_than_the_server_names_both_commits(t *testing.T) {
	t.Parallel()
	ref := `{"cardRef":"c1","status":"open","answer":""}`
	held := shopCard("c1", "Which port?", "open", "")
	tests := []struct {
		name string
		// sent is the page part, given the board's tag.
		sent func(t *testing.T, tag string) string
		want string
	}{
		{
			name: "a page sent whole",
			sent: func(t *testing.T, _ string) string {
				t.Helper()
				return `{"model":{"page":"p1"},"restoreFrom":"model","messages":[],"scroll":{"x":0,"y":0},"commit":"abc123"}`
			},
			want: `{"model":{"page":"p1"},"restoreFrom":"model","messages":[],"scroll":{"x":0,"y":0}}`,
		},
		{
			name: "a page sent by reference",
			sent: func(t *testing.T, tag string) string {
				t.Helper()
				return strings.TrimSuffix(modelPage(t, tag, boardOf(1, ref), ""), "}") + `,"commit":"abc123"}`
			},
			want: `{"model":{"page":"p1","board":` + boardOf(1, held) + `},"restoreFrom":"model","messages":[],"scroll":{"x":0,"y":0}}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := freshAtCommit(t, "def456")
			e.post("s1", "story-1", "Which port?")

			got := e.fileReport(text("cards jump"), page(tt.sent(t, e.getBoard("", "").etag)))

			e.requireJSON(`{"id":"r1"}`, got, 200)
			want := map[string]any{"id": "r1", "text": "cards jump", "build": "def456", "pageCommit": "abc123", "attachments": []any{}, "page": "folder", "format": "page-commit"}
			require.Equal(t, want, e.lastData(), "expected the line to hold the page's commit beside the server's")
			require.Equal(t, decodeMap(t, tt.want), e.storedPage("r1"), "expected page.json to hold no commit")
		})
	}
}

func TestServer_a_report_resent_after_its_reply_was_lost_is_recorded_once_with_its_pages_commit(t *testing.T) {
	t.Parallel()
	e := freshAtCommit(t, "def456")
	report := changed("p1:r1", multipartReport(t, text("cards jump"), page(`{"model":{},"messages":[],"scroll":{},"commit":"abc123"}`)))
	e.given(report)
	e.srv.Close()
	e = startAtCommit(t, e.path, "def456")

	got := e.exec(report)

	e.requireJSON(`{"id":"r1"}`, got, 200)
	require.Len(t, e.logged(), 1, "expected one report line")
	want := map[string]any{"id": "r1", "text": "cards jump", "build": "def456", "pageCommit": "abc123", "attachments": []any{}, "page": "folder", "change": "p1:r1", "format": "page-commit-change"}
	require.Equal(t, want, e.lastData(), "expected the line with its change and the page's commit")
}

func TestServer_records_a_reports_page_commit_as_sent_or_as_unknown(t *testing.T) {
	t.Parallel()
	hex64 := strings.Repeat("a", 64)
	tests := []struct {
		name string
		// member is what the page part holds after its scroll.
		member string
		want   string
	}{
		{"one digit", `,"commit":"a"`, "a"},
		{"a modified commit", `,"commit":"abc123-modified"`, "abc123-modified"},
		{"unknown", `,"commit":"unknown"`, "unknown"},
		{"64 digits", `,"commit":"` + hex64 + `"`, hex64},
		{"64 digits of a modified commit", `,"commit":"` + hex64 + `-modified"`, hex64 + "-modified"},
		{"no commit", ``, "unknown"},
		{"a null commit", `,"commit":null`, "unknown"},
		{"an empty commit", `,"commit":""`, "unknown"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := freshAtCommit(t, "def456")

			got := e.fileReport(text("cards jump"), page(`{"model":{},"messages":[],"scroll":{}`+tt.member+`}`))

			e.requireJSON(`{"id":"r1"}`, got, 200)
			require.Equal(t, tt.want, e.lastData()["pageCommit"], "expected the line's pageCommit")
		})
	}
}

// reportLine is a report.filed line of a page kept in the report's folder, with
// more appended to its data.
func reportLine(seq, id, words, more string) string {
	return `{"seq":` + seq + `,"at":"2026-12-17T10:00:00Z","session":"p1","action":"report.filed","data":{"id":"` + id + `","text":"` + words + `","build":"abc123","attachments":[],"page":"folder"` + more + `}}` + "\n"
}

// reportTexts is the text of each report as GET /api/reports/{id} serves it.
func (e *env) reportTexts(ids ...string) []string {
	e.t.Helper()
	texts := []string{}
	for _, id := range ids {
		texts = append(texts, decodeFiled(e.t, e.do("GET", "/api/reports/"+id, "p1", "").body).Text)
	}
	return texts
}

func TestServer_starts_on_a_log_holding_reports_of_every_format(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "log.jsonl")
	writeFile(t, path, oldLine(1, "r1", "first")+
		reportLine("2", "r2", "second", `,"change":"p1:r2","format":"change"`)+
		reportLine("3", "r3", "third", `,"pageCommit":"abc123","change":"p1:r3","format":"page-commit-change"`)+
		reportLine("4", "r4", "fourth", `,"pageCommit":"abc123","format":"page-commit"`))
	writeFile(t, filepath.Join(dir, "reports", "r2", "page.json"), pageJSON)
	writeFile(t, filepath.Join(dir, "reports", "r3", "page.json"), pageJSON)
	writeFile(t, filepath.Join(dir, "reports", "r4", "page.json"), pageJSON)

	e := start(t, path)

	got := e.reportTexts("r1", "r2", "r3", "r4")

	require.Equal(t, []string{"first", "second", "third", "fourth"}, got, "expected each report served with its text")
}
