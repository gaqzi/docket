// The black-box tests of the daily log: a new file, a restart and what it still
// answers; a new file that cannot be written; and the deletion of an old file,
// which is here because only cmd/docket hands in the real delete function.
// Which files are old is tested in internal/log. Which lines start a new file,
// which rows it names, what a restart shows of them and which references a
// start cannot follow are tests of internal/log, internal/board and
// internal/server, so this file stays small.

package main_test

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/testsetup"
)

// prefixBd answers the prefix pr, and lists no bead.
const prefixBd = `#!/bin/sh
if [ "$1" = config ]; then echo pr; exit 0; fi
echo '[]'
`

// changeAnswer is an answer to a request with its Docket-Seq header.
type changeAnswer struct {
	status    int
	seq, body string
}

// post sends body as JSON to url, with the headers, each a name and a value.
func post(t *testing.T, url, body string, headers ...[2]string) changeAnswer {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, url, strings.NewReader(body))
	require.NoError(t, err, "expected a request")
	req.Header.Set("Content-Type", "application/json")
	for _, h := range headers {
		req.Header.Set(h[0], h[1])
	}
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err, "expected %s to be answered", url)
	defer func() { _ = res.Body.Close() }()
	got, err := io.ReadAll(res.Body)
	require.NoError(t, err, "expected the answer of %s", url)
	return changeAnswer{res.StatusCode, res.Header.Get("Docket-Seq"), strings.TrimSpace(string(got))}
}

// stopCleanly ends the binary as a Ctrl-C does and returns its stderr.
func (d *groupDocket) stopCleanly(t *testing.T) string {
	t.Helper()
	require.NoError(t, d.cmd.Process.Signal(os.Interrupt), "expected to signal docket")
	return d.awaitEnd(t, 5*time.Second)
}

type boardSession struct {
	Session string `json:"session"`
	Cards   []struct {
		ID string `json:"id"`
	} `json:"cards"`
}

type backlogSection struct {
	Project string   `json:"project"`
	Name    string   `json:"name"`
	Beads   []string `json:"beads"`
}

// awaitBacklog waits until the backlog of docket at base is the sections.
func awaitBacklog(t *testing.T, base string, want []backlogSection) {
	t.Helper()
	var last testsetup.LastSeen
	require.Eventually(t, func() bool {
		res, err := http.Get(base + "/api/backlog")
		if err != nil {
			last.Set("%v", err)
			return false
		}
		defer func() { _ = res.Body.Close() }()
		var got struct {
			Projects []backlogSection `json:"projects"`
		}
		err = json.NewDecoder(res.Body).Decode(&got)
		last.Set("%+v (%v)", got.Projects, err)
		return err == nil && slices.EqualFunc(want, got.Projects, func(a, b backlogSection) bool {
			return a.Project == b.Project && a.Name == b.Name && slices.Equal(a.Beads, b.Beads)
		})
	}, 5*time.Second, 20*time.Millisecond, "expected the backlog %+v, last got %v", want, &last)
}

func TestDocket_after_a_new_file_and_a_restart_hands_out_the_answer_and_knows_the_repeat(t *testing.T) {
	t.Parallel()
	project := t.TempDir()
	logFile := filepath.Join(t.TempDir(), "log.jsonl")
	old := logText(1,
		startedLine(`"closed":"log-2026-03-09.jsonl","seq":0,"card":"c11","batch":"b4","apply":[],"repeats":[]`),
		[3]string{"s1", "asks.posted", `{"project":"/work/shop","source":"story-1","briefing":"b","asks":[{"id":"c12","question":"Which port?","options":["8080","9090"],"recommendation":"r","why":"w","details":[]}]}`},
		[3]string{"p1", "card.answered", `{"card":"c12","answer":"Port 8080","change":"k1","format":"change"}`},
		[3]string{"p1", "session.sent", `{"session":"s1","batch":"b5"}`},
		// s2 has nothing in use once its card is withdrawn.
		[3]string{"s2", "asks.posted", `{"project":"` + project + `","source":"story-2","briefing":"b","asks":[{"id":"c13","question":"Which host?","options":["a","b"],"recommendation":"r","why":"w","details":[]}]}`},
		[3]string{"s2", "cards.withdrawn", `{"cards":["c13"]}`},
	)
	require.NoError(t, os.WriteFile(logFile, []byte(old), 0o600), "setup: write the log")
	// Fourteen hours ahead of UTC, so the old lines are of 03-11 there.
	zone := []string{"TZ=Pacific/Kiritimati"}
	first := startGroupDocketWithEnv(t, zone, logFile, "--default-signal=HUP", prefixBd)
	require.Equal(t, http.StatusOK, post(t, first.base+"/api/sessions/other/off", `{}`).status, "expected a line to be written")
	first.stopCleanly(t)
	d := startGroupDocketWithEnv(t, zone, logFile, "--default-signal=HUP", prefixBd)

	claimed := post(t, d.base+"/api/sessions/s1/claim", "")
	before, err := os.ReadFile(logFile)
	require.NoError(t, err, "expected FILE to be read")
	repeated := post(t, d.base+"/api/cards/c12/answer", `{"answer":"Port 8080"}`,
		[2]string{"Docket-Page", "p1"}, [2]string{"Docket-Change", "k1"})
	board := get(t, d.base+"/api/board")

	closed, err := os.ReadFile(filepath.Join(filepath.Dir(logFile), "log-2026-03-11.jsonl"))
	require.NoError(t, err, "expected a new file to have been started")
	require.True(t, strings.HasPrefix(string(closed), old), "expected the old lines in the closed file, got %q", closed)
	require.Equal(t, http.StatusOK, claimed.status, "expected the claim to be answered 200, got %q", claimed.body)
	require.JSONEq(t, `{"batch":"b5","text":"c12: Port 8080\n"}`, claimed.body, "expected the batch not picked up")
	require.Equal(t, changeAnswer{http.StatusOK, "3", `{}`}, repeated, "expected the first reply to the repeat")
	after, err := os.ReadFile(logFile)
	require.NoError(t, err, "expected FILE to be read")
	require.Equal(t, string(before), string(after), "expected the repeat to write no line")
	var shown struct {
		Sessions []boardSession `json:"sessions"`
	}
	require.NoError(t, json.Unmarshal([]byte(board.body), &shown), "expected a board, got %q", board.body)
	require.Equal(t, []boardSession{{Session: "s1", Cards: []struct {
		ID string `json:"id"`
	}{}}}, shown.Sessions, "expected no card on the board")
	awaitBacklog(t, d.base, []backlogSection{{Project: project, Name: filepath.Base(project), Beads: []string{}}})
}

// skipAsRoot skips a test that needs a folder to refuse a write.
func skipAsRoot(t *testing.T) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("root writes to every folder")
	}
}

func TestDocket_writes_the_ask_to_FILE_when_it_cannot_start_a_new_file(t *testing.T) {
	t.Parallel()
	skipAsRoot(t)
	folder := t.TempDir()
	logFile := filepath.Join(folder, "log.jsonl")
	old := logText(1, others(1)...)
	require.NoError(t, os.WriteFile(logFile, []byte(old), 0o600), "setup: write the log")
	d := startGroupDocketOn(t, logFile, "--default-signal=HUP", prefixBd)
	require.NoError(t, os.Chmod(folder, 0o500), "setup: forbid new files in the log's folder")
	t.Cleanup(func() { require.NoError(t, os.Chmod(folder, 0o700), "cleanup: allow new files") })

	require.Equal(t, http.StatusOK, post(t, d.base+"/api/sessions/other/off", `{}`).status, "expected a line to be written")
	posted := post(t, d.base+"/api/asks", `{"session":"s1","project":"/work/shop","source":"story-1","kind":"story","briefing":"b",`+
		`"asks":[{"question":"Q?","options":["a","b"],"recommendation":"a","why":"w"}]}`)
	stderr := d.stopCleanly(t)

	require.Equal(t, http.StatusOK, posted.status, "expected the ask to be answered 200, got %q", posted.body)
	written, err := os.ReadFile(logFile)
	require.NoError(t, err, "expected FILE to be read")
	ask, kept := strings.CutPrefix(string(written), old)
	require.True(t, kept, "expected the old lines to stay in FILE, got %q", written)
	require.Contains(t, ask, `"action":"asks.posted"`, "expected the ask's line after the old lines")
	require.Contains(t, stderr, "docket could not start a new log file", "expected stderr to say so")
	require.Contains(t, stderr, "permission denied", "expected stderr to say why")
}

// writeClosedFiles writes into folder eight closed files of one line each, seqs
// 1 to 8, named for 1 to 8 March.
func writeClosedFiles(t *testing.T, folder string) {
	t.Helper()
	for i, day := range []string{"01", "02", "03", "04", "05", "06", "07", "08"} {
		name := filepath.Join(folder, "log-2026-03-"+day+".jsonl")
		text := logText(i+1, startedLine(`"seq":`+strconv.Itoa(i)+`,"apply":[],"repeats":[]`))
		require.NoError(t, os.WriteFile(name, []byte(text), 0o600), "setup: write %s", name)
	}
}

func TestDocket_deletes_the_oldest_closed_file_after_starting_a_new_one(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	writeClosedFiles(t, folder)
	logFile := filepath.Join(folder, "log.jsonl")
	text := logText(9, startedLine(`"closed":"log-2026-03-08.jsonl","seq":8,"apply":[],"repeats":[]`))
	require.NoError(t, os.WriteFile(logFile, []byte(text), 0o600), "setup: write the log")
	d := startGroupDocketOn(t, logFile, "--default-signal=HUP", prefixBd)

	require.Equal(t, http.StatusOK, post(t, d.base+"/api/sessions/other/off", `{}`).status, "expected a line to be written")
	d.stopCleanly(t)

	require.NoFileExists(t, filepath.Join(folder, "log-2026-03-01.jsonl"), "expected docket to delete the oldest closed file")
}
