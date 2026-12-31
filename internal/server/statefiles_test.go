// Docket on its state files: killed between any two writes, and started on files
// it cannot use. What each file holds is a rule of the thing it is about.

package server_test

import (
	"bytes"
	"encoding/json/v2"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/log/projection"
	"docket/internal/logjson"
	"docket/internal/server"
)

// steppedFiles are state files that tell of each step before and after it.
type steppedFiles struct {
	projection.Folder

	step func(name string)
}

func (f steppedFiles) Write(name string, text []byte) error {
	defer f.step("wrote " + name)
	return f.Folder.Write(name, text)
}

func (f steppedFiles) KeepStart(seq int) error {
	defer f.step("kept the start")
	return f.Folder.KeepStart(seq)
}

// copyFolder copies the files under from to the folder to.
func copyFolder(t *testing.T, from, to string) {
	t.Helper()
	require.NoError(t, os.CopyFS(to, os.DirFS(from)), "setup: copy the folder")
}

// copyFiles copies the files of the folder from with the names to the folder to.
func copyFiles(t *testing.T, from, to string, names ...string) {
	t.Helper()
	for _, name := range names {
		writeFile(t, filepath.Join(to, name), readText(t, filepath.Join(from, name)))
	}
}

// seqsOf is the seq of each line of the log's files, the closed ones first, each
// file once whatever names it has.
func seqsOf(t *testing.T, folder string) []int {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(folder, "log*.jsonl"))
	require.NoError(t, err, "expected to list the log files")
	var seen []os.FileInfo
	seqs := []int{}
	for _, path := range files {
		info, err := os.Stat(path)
		require.NoError(t, err, "expected %s to be there", path)
		if slices.ContainsFunc(seen, func(other os.FileInfo) bool { return os.SameFile(info, other) }) {
			continue
		}
		seen = append(seen, info)
		for _, l := range loggedIn(t, path) {
			seqs = append(seqs, l.Seq)
		}
	}
	slices.Sort(seqs)
	return seqs
}

func upTo(n int) []int {
	seqs := make([]int, n)
	for i := range seqs {
		seqs[i] = i + 1
	}
	return seqs
}

// boardAndSeq is the board docket shows and its seq.
func (e *env) boardAndSeq() (map[string]any, int) {
	e.t.Helper()
	shown := e.visible()
	seq, ok := shown["seq"].(float64)
	require.True(e.t, ok, "expected a seq, got %v", shown["seq"])
	delete(shown, "seq")
	return shown, int(seq)
}

// killed is the folder a kill of docket at a step leaves.
type killed struct {
	at, folder string
}

func TestServer_killed_at_any_step_of_a_line_or_a_new_file_starts_again_with_nothing_lost_or_doubled(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	path := filepath.Join(folder, "log.jsonl")
	var kills []killed
	// kill keeps the folder as it is, and with the text, unless it is "", in the new
	// file, and FILE under its closed name when that is not "".
	kill := func(at, newFile, closed string) {
		left := t.TempDir()
		copyFolder(t, folder, left)
		if newFile != "" {
			require.NoError(t, os.WriteFile(filepath.Join(left, "log.jsonl.new"), []byte(newFile), 0o600), "setup: leave half a file")
		}
		if closed != "" {
			require.NoError(t, os.Link(filepath.Join(left, "log.jsonl"), filepath.Join(left, closed)), "setup: link the closed name")
		}
		kills = append(kills, killed{at: strconv.Itoa(len(kills)) + " " + at, folder: left})
	}
	record := false
	step := func(at string) {
		if record {
			kill(at, "", "")
		}
	}
	files := steppedFiles{projection.Beside(path), step}
	e := startDaily(t, path, &testClock{}, server.WithDailyLog(time.UTC, files))
	e.log.onAppend = func() { step("wrote the line") }
	e.log.onStart = func() {
		if !record {
			return
		}
		step("read the start back")
		kill("half the new file", `{"seq":`, "")
		kill("linked the closed name", "", e.closedNow())
	}
	e.post("s1", "story-1", "Which port?")
	e.requireOK(e.answer("c1", "Port 8080"))
	e.requireOK(e.send("s1"))
	e.requireOK(e.state("s2", askedRed))
	e.requireJSON(`{"id":"r1"}`, e.fileReport(text("cards jump"), page(pageJSON)), 200)
	e.startNewFile()
	boards := map[int]map[string]any{}
	note := func() {
		shown, seq := e.boardAndSeq()
		boards[seq] = shown
		// Nothing leaves the page with the new file, so the line before it showed
		// the same.
		if boards[seq-1] == nil {
			boards[seq-1] = shown
		}
	}
	note()

	record = true
	e.ask("s1", "story-1", "Which host?", "Which name?")
	note()
	e.requireOK(e.answer("c2", "Port 9090"))
	note()
	e.requireOK(e.withdraw("s1", `["c3"]`))
	note()
	e.requireOK(e.send("s1"))
	note()
	e.requireOK(e.state("s2", askedBlue))
	note()
	e.startNewFile()
	record = false
	note()

	require.Greater(t, len(kills), 20, "expected a kill after each write")
	for _, k := range kills {
		t.Run(k.at, func(t *testing.T) {
			t.Parallel()
			left := filepath.Join(t.TempDir(), "docket")
			require.NoError(t, os.Rename(k.folder, left), "setup: take the folder with its second names")
			lines := seqsOf(t, left)
			next := idsAfter(t, left)
			got := startDaily(t, filepath.Join(left, "log.jsonl"), heldAt(e.clock.Now().Add(aDayOn)))
			shown, seq := got.boardAndSeq()
			report := got.do("GET", "/api/reports/r1", "p1", "")
			posted := got.post("s1", "story-1", "Which socket?")
			got.requireOK(got.answer(next.card, "Port 7070"))
			sent := got.send("s1")
			filed := got.fileReport(text("cards vanish"), page(pageJSON))
			got.clearBoard()
			got.trigger()

			require.Equal(t, upTo(seq), lines, "expected each line once, and docket to go on from the last")
			require.Equal(t, boards[seq], shown, "expected the board the killed docket had")
			require.Equal(t, 200, report.status, "expected r1 kept")
			got.requireJSON(`{"ids":["`+next.card+`"],"url":"`+docketURL+`"}`, posted, 200)
			got.requireJSON(`{"batch":"`+next.batch+`"}`, sent, 200)
			got.requireJSON(`{"id":"`+next.report+`"}`, filed, 200)
			got.requireNewFile()
			after := seqsOf(t, left)
			require.Equal(t, upTo(after[len(after)-1]), after, "expected each line once after another new file")
		})
	}
}

// ids are a card, a batch and a report id.
type ids struct {
	card, batch, report string
}

// idsAfter is the ids that follow the last ones in the lines of the folder's log
// files.
func idsAfter(t *testing.T, folder string) ids {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(folder, "log*.jsonl"))
	require.NoError(t, err, "expected to list the log files")
	var cards, batches, reports []string
	for _, path := range files {
		for _, l := range loggedIn(t, path) {
			var data struct {
				ID    string `json:"id"`
				Batch string `json:"batch"`
				Asks  []struct {
					ID string `json:"id"`
				} `json:"asks"`
			}
			require.NoError(t, json.Unmarshal(l.Data, &data, logjson.Reading), "expected the data of line %d to decode", l.Seq)
			for _, a := range data.Asks {
				cards = append(cards, a.ID)
			}
			batches = append(batches, data.Batch)
			if l.Action == "report.filed" {
				reports = append(reports, data.ID)
			}
		}
	}
	return ids{idAfter("c", cards), idAfter("b", batches), idAfter("r", reports)}
}

// idAfter is the id with the prefix that follows the highest of the used ones.
func idAfter(prefix string, used []string) string {
	last := 0
	for _, id := range used {
		if n, err := strconv.Atoi(strings.TrimPrefix(id, prefix)); err == nil {
			last = max(last, n)
		}
	}
	return prefix + strconv.Itoa(last+1)
}

// clearBoard has every card on the board withdrawn or sent.
func (e *env) clearBoard() {
	e.t.Helper()
	e.send("s1")
	for id, status := range e.statuses() {
		if status == "open" {
			e.requireOK(e.withdraw("s1", mustJSONString([]string{id})))
		}
	}
}

// madeState leaves in the folder a docket whose state files hold an answer not
// picked up, a report, and a card that is open, and returns the sessions the page
// shows.
func madeState(t *testing.T, folder string) (shown map[string]any) {
	t.Helper()
	e := startDaily(t, filepath.Join(folder, "log.jsonl"), &testClock{})
	e.post("s1", "story-1", "Which port?")
	e.requireOK(e.answer("c1", "Port 8080"))
	e.requireOK(e.send("s1"))
	e.requireJSON(`{"id":"r1"}`, e.fileReport(text("cards jump"), page(pageJSON)), 200)
	e.startNewFile()
	e.post("s2", "story-2", "Which host?")
	shown, _ = e.boardAndSeq()
	return shown
}

// tryStart starts a server on the log of the folder and returns what it writes to
// stderr and why it does not start.
func tryStart(t *testing.T, folder string) (*env, string, error) {
	t.Helper()
	path := filepath.Join(folder, "log.jsonl")
	l, err := log.Open(path, func(int, int) {})
	require.NoError(t, err, "expected the log to open")
	var stderr bytes.Buffer
	h, err := server.New(l, &testClock{}, docketURL, filepath.Join(folder, "reports"), pathBd, pathGit, noRex, http.DefaultClient,
		server.WithBuild(reportBuild), server.WithStderr(&stderr), daily(path))
	if err != nil {
		return nil, stderr.String(), err
	}
	h.Close()
	return startDaily(t, path, &testClock{}), stderr.String(), nil
}

// replaceState puts the text in place of the state file, whose former text a copy
// may share.
func replaceState(t *testing.T, folder, name, content string) {
	t.Helper()
	path := filepath.Join(folder, "projection", name)
	require.NoError(t, os.Remove(path), "setup: remove the state file")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600), "setup: write the state file")
}

func TestServer_builds_a_state_file_it_cannot_use_again_from_the_log(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// file is the state file, text what is in it, and gone whether it is not there.
		file, text string
		gone       bool
		stderr     string
	}{
		{"missing", "answers.json", "", true, "docket built its state files again from the log: answers.json is missing or empty\n"},
		{"of zero bytes", "answers.json", "", false, "docket built its state files again from the log: answers.json is missing or empty\n"},
		{"cut off in the middle", "sessions.json", `{"format":2,"se`, false, "docket built its state files again from the log: sessions.json is not whole JSON\n"},
		{"the scheduler's missing, with the copy holding it", "scheduler.json", "", true, "docket built its state files again from the log: scheduler.json is missing or empty\n"},
		{"the scheduler's of zero bytes", "scheduler.json", "", false, "docket built its state files again from the log: scheduler.json is missing or empty\n"},
		{"the scheduler's cut off", "scheduler.json", `{"format":2,"se`, false, "docket built its state files again from the log: scheduler.json is not whole JSON\n"},
		{"with a kept change's line that is not JSON", "resends.json", `{"format":2,"seq":7,"state":{"This":{"k1":not a line},"Last":{}}}`, false, "docket built its state files again from the log: resends.json is not whole JSON\n"},
		{"with a report's line that is not JSON", "reports.json", `{"format":3,"seq":7,"state":{"Open":{"r1":not a line}}}`, false, "docket built its state files again from the log: reports.json is not whole JSON\n"},
		// As a kill at the start of a log file leaves it.
		{"from before the log file", "units.json", `{"format":2,"seq":2,"state":{"Statuses":{}}}`, false, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			folder := t.TempDir()
			want := madeState(t, folder)
			before := projectionOf(t, folder)
			replaceState(t, folder, tt.file, tt.text)
			removeState(t, folder, tt.file, tt.gone)

			e, stderr, err := tryStart(t, folder)
			require.NoError(t, err, "expected docket to start")
			shown, _ := e.boardAndSeq()
			after := projectionOf(t, folder)
			claimed := e.claim("s1")

			require.Equal(t, tt.stderr, stderr, "expected stderr to say which damaged one and why")
			require.Equal(t, want, shown, "expected the board as before")
			require.Equal(t, before, after, "expected every state file as it was")
			e.requireJSON(`{"batch":"b1","text":"c1: Port 8080\n"}`, claimed, 200)
			require.Equal(t, 200, e.do("GET", "/api/reports/r1", "p1", "").status, "expected r1 kept")
		})
	}
}

// removeState removes the state file when it is to be gone.
func removeState(t *testing.T, folder, name string, gone bool) {
	t.Helper()
	if gone {
		remove(t, folder, []string{"projection/" + name})
	}
}

// keptIn is the text of each file under the folder, by its path from it. A log
// that is not there is left empty by opening it, so empty files are left out.
func keptIn(t *testing.T, folder string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := fs.WalkDir(os.DirFS(folder), ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		if text := readText(t, filepath.Join(folder, path)); text != "" {
			files[path] = text
		}
		return nil
	})
	require.NoError(t, err, "expected the files under %s to be read", folder)
	return files
}

// lineWithALaterField is a log line as a state file keeps one, with a field
// docket does not know.
const lineWithALaterField = `{"seq":1,"at":"2026-03-10T10:00:00Z","session":"p1","action":"report.filed","data":{"id":"r1"},"later":1}`

func TestServer_refuses_to_start_on_a_state_file_it_does_not_know(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, file, text, want string
	}{
		{"of a later docket", "reports.json", `{"format":4,"seq":7,"state":{}}`, "cannot read the state files: reports.json has the unknown format 4"},
		{"with a field of a later docket", "units.json", `{"format":2,"seq":7,"state":{"Later":1}}`, "cannot read the state files: units.json does not hold what docket keeps in it"},
		{"with a field of a later docket beside its state", "units.json", `{"format":2,"seq":7,"later":1,"state":{"Statuses":{}}}`, "cannot read the state files: units.json does not hold what docket keeps in it"},
		{"with a field of a later docket in a kept change's line", "resends.json", `{"format":2,"seq":7,"state":{"This":{"k1":` + lineWithALaterField + `},"Last":{}}}`, "cannot read the state files: resends.json does not hold what docket keeps in it"},
		{"with a field of a later docket in a report's line", "reports.json", `{"format":3,"seq":7,"state":{"Open":{"r1":` + lineWithALaterField + `}}}`, "cannot read the state files: reports.json does not hold what docket keeps in it"},
		{"ahead of the log", "units.json", `{"format":2,"seq":70,"state":{"Statuses":{}}}`, "cannot read the state files: units.json covers line 70 and the log stops at line 7"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			folder := t.TempDir()
			madeState(t, folder)
			replaceState(t, folder, tt.file, tt.text)
			before := keptIn(t, folder)

			_, _, err := tryStart(t, folder)

			require.ErrorContains(t, err, tt.want, "expected docket to say what it does not know")
			require.Equal(t, before, keptIn(t, folder), "expected no log line and no state file changed")
		})
	}
}

// remove removes from the folder what the patterns match.
func remove(t *testing.T, folder string, patterns []string) {
	t.Helper()
	for _, pattern := range patterns {
		found, err := filepath.Glob(filepath.Join(folder, pattern))
		require.NoError(t, err, "setup: list %s", pattern)
		require.NotEmpty(t, found, "setup: expected %s to be there", pattern)
		for _, path := range found {
			require.NoError(t, os.RemoveAll(path), "setup: remove %s", path)
		}
	}
}

// startsOf are the copies madeState leaves; the one of FILE is the last.
func startsOf(t *testing.T, folder string) []string {
	t.Helper()
	starts := startNames(t, folder)
	require.NotEmpty(t, starts, "setup: expected a copy")
	return starts
}

func TestServer_refuses_to_start_when_open_things_would_be_lost(t *testing.T) {
	t.Parallel()
	const empty = "the log is empty, but there are state files beside it: put the log back, or move the state files away to start afresh"
	tests := []struct {
		name string
		// gone is what is missing from the log's folder.
		gone []string
		want []string
	}{
		{"with no state files, no copy and no older log file", []string{"projection", "log.from-6", "log-*.jsonl"}, []string{
			"cannot build the state files again, as no log file kept leads up to line 6: in the copy from the start of the log file at line 6, ",
			"reports.json is missing or empty", "answers.json is missing or empty", "sessions.json is missing or empty",
			"units.json is missing or empty", "notifications.json is missing or empty", "resends.json is missing or empty",
			"scheduler.json is missing or empty", "feed.json is missing or empty", "costs.json is missing or empty",
			"transcripts.json is missing or empty",
		}},
		{"with the log gone and its state files left", []string{"log.jsonl"}, []string{empty}},
		{"with the log gone and only a copy left", []string{"log.jsonl", "projection"}, []string{empty}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			folder := t.TempDir()
			madeState(t, folder)
			require.Equal(t, []string{"log.from-6"}, startsOf(t, folder), "setup: expected the names below")
			remove(t, folder, tt.gone)
			before := keptIn(t, folder)

			_, _, err := tryStart(t, folder)

			requireErrorTells(t, err, tt.want)
			require.Equal(t, before, keptIn(t, folder), "expected no log line and no state file changed")
		})
	}
}

func requireErrorTells(t *testing.T, err error, facts []string) {
	t.Helper()
	for _, fact := range facts {
		require.ErrorContains(t, err, fact, "expected docket to say what is missing")
	}
}

// gapFolder is the folder of a docket with three log files, the second of which,
// the one that filed report r1, is gone with the state files and their copies.
// FILE starts at line 7.
func gapFolder(t *testing.T) string {
	t.Helper()
	folder := t.TempDir()
	e := startDaily(t, filepath.Join(folder, "log.jsonl"), &testClock{})
	e.post("s1", "story-1", "Which port?")
	e.requireOK(e.withdraw("s1", `["c1"]`))
	e.startNewFile()
	e.requireJSON(`{"id":"r1"}`, e.fileReport(text("cards jump"), page(pageJSON)), 200)
	e.startNewFile()
	files := e.logFiles()
	require.Len(t, files, 3, "setup: expected three log files")
	require.Contains(t, readText(t, filepath.Join(folder, files[1])), `"report.filed"`, "setup: expected r1 in the second")
	remove(t, folder, []string{"projection", "log.from-*", files[1]})
	return folder
}

func TestServer_refuses_to_start_when_no_log_file_kept_leads_up_to_the_one_it_must_build_from(t *testing.T) {
	t.Parallel()
	folder := gapFolder(t)
	before := keptIn(t, folder)

	_, _, err := tryStart(t, folder)

	require.ErrorContains(t, err, "cannot build the state files again, as no log file kept leads up to line 7", "expected docket to say what is missing")
	require.Equal(t, before, keptIn(t, folder), "expected no log line and no state file changed")
}

func TestServer_names_the_closed_file_that_holds_a_line_it_refuses(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	opened := row{"", "log.opened", `{}`}
	refused := row{"p1", "card.answered", `{"card":"c9","answer":"8080"}`}
	writeFile(t, filepath.Join(folder, "log-2026-03-08.jsonl"), logText(1, "2026-03-08", otherRows(1)))
	writeFile(t, filepath.Join(folder, "log-2026-03-09.jsonl"), logText(2, "2026-03-09", []row{opened, refused}))
	writeFile(t, filepath.Join(folder, "log.jsonl"), logText(4, "2026-03-10", []row{opened}))

	_, _, err := tryStart(t, folder)

	require.ErrorContains(t, err, "in the closed file log-2026-03-09.jsonl: cannot read log line 2: ", "expected the file of the line named")
	require.NotContains(t, err.Error(), "log-2026-03-08.jsonl", "expected the other file not named")
}

// Everything in the folder projection can be made again.
func TestServer_builds_the_whole_folder_again_from_the_newest_log_file_it_can(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// starts is how many copies are gone, the newest first.
		starts int
	}{
		{"from FILE and its copy", 0},
		{"from the file before it and its copy", 1},
		{"from the first log file, which starts from nothing", 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			folder := t.TempDir()
			e := startDaily(t, filepath.Join(folder, "log.jsonl"), &testClock{})
			e.post("s1", "story-1", "Which port?")
			e.requireOK(e.answer("c1", "Port 8080"))
			e.requireOK(e.send("s1"))
			e.startNewFile()
			e.requireJSON(`{"id":"r1"}`, e.fileReport(text("cards jump"), page(pageJSON)), 200)
			e.startNewFile()
			e.post("s2", "story-2", "Which host?")
			want, _ := e.boardAndSeq()
			before := projectionOf(t, folder)
			starts := startsOf(t, folder)
			require.Len(t, starts, 2, "setup: expected a copy for each new file")
			remove(t, folder, append(starts[2-tt.starts:], "projection"))

			got, stderr, err := tryStart(t, folder)

			require.NoError(t, err, "expected docket to start")
			shown, _ := got.boardAndSeq()
			require.Equal(t, "docket built its state files again from the log: there were none\n", stderr, "expected stderr to say so")
			require.Equal(t, want, shown, "expected the board as before")
			require.Equal(t, before, projectionOf(t, folder), "expected every state file as it was")
			got.requireOK(got.withdraw("s2", `["c2"]`))
			got.clock.advance(2 * aDayOn)
			got.startNewFile()
			require.Equal(t, 200, got.do("GET", "/api/reports/r1", "p1", "").status, "expected r1 kept in the next file")
		})
	}
}

// projectionOf is the text of each state file.
func projectionOf(t *testing.T, folder string) map[string]string {
	t.Helper()
	files, err := projection.Beside(filepath.Join(folder, "log.jsonl")).Read()
	require.NoError(t, err, "expected the state files read")
	got := map[string]string{}
	for name, content := range files {
		got[name] = string(content)
	}
	return got
}

func TestServer_writes_a_state_file_deleted_while_it_runs_again_for_the_next_new_file(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	madeState(t, folder)
	e, _, err := tryStart(t, folder)
	require.NoError(t, err, "expected docket to start")
	e.requireOK(e.withdraw("s2", `["c2"]`))
	remove(t, folder, []string{"projection"})
	e.clock.advance(aDayOn)

	e.startNewFile()

	require.Len(t, projectionOf(t, folder), 11, "expected all eleven files again")
}

func TestServer_stopped_before_its_first_line_starts_again(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	_, _, first := tryStart(t, folder)

	_, stderr, second := tryStart(t, folder)

	require.NoError(t, first, "expected docket to start with no log")
	require.NoError(t, second, "expected docket to start again")
	require.Empty(t, stderr, "expected nothing to tell")
}

// losingFiles are state files that lose something of what they are given until
// mended.
type losingFiles struct {
	projection.Folder

	old, now string
	mended   *atomic.Bool
}

func (f losingFiles) Write(name string, text []byte) error {
	if f.mended.Load() {
		return f.Folder.Write(name, text)
	}
	return f.Folder.Write(name, []byte(strings.Replace(string(text), f.old, f.now, 1)))
}

func TestServer_a_file_that_cannot_be_written_costs_no_request(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// folder is the one docket may not create files in, from the log's folder.
		folder string
		// line is how a line on stderr starts.
		line string
	}{
		{"in projection/", "projection", "docket could not write its state files:"},
		{"in FILE's folder", ".", "docket could not start a new log file:"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			skipAsRoot(t)
			stderr := &syncBuffer{}
			e := startDaily(t, datedLog(t, otherRows(1)...), heldAt(dayAfter), server.WithStderr(stderr))
			forbidden := filepath.Join(filepath.Dir(e.path), tt.folder)
			old := readText(t, e.path)
			readOnly(t, forbidden)

			posted := e.state("s1", idleState)
			shown := e.shownSessions()
			written := readText(t, e.path)
			require.NoError(t, os.Chmod(forbidden, 0o700), "setup: allow new files")
			e = e.restartDaily()

			e.requireJSON(`{}`, posted, 200)
			require.True(t, strings.HasPrefix(written, old), "expected the old lines to stay in FILE, got %q", written)
			require.Contains(t, written, "session.state", "expected the line in FILE")
			require.Regexp(t, "(?m)^"+tt.line, stderr.String(), "expected stderr to say so")
			require.Len(t, shown, 1, "expected the stack of s1")
			require.Equal(t, shown, e.shownSessions(), "expected the same after a restart")
		})
	}
}

func TestServer_a_new_file_that_cannot_be_used_leaves_nothing_behind_and_is_tried_again_after_each_line(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// spoil makes a new file unusable until the returned func is called.
		spoil func(t *testing.T, path string, mended *atomic.Bool) (mend func())
		why   string
	}{
		{"the state files would lose a session's name", func(_ *testing.T, _ string, mended *atomic.Bool) func() {
			mended.Store(false)
			return func() { mended.Store(true) }
		}, "the state files would lose or change what is in [sessions.json]"},
		{"FILE cannot be replaced", func(t *testing.T, path string, _ *atomic.Bool) func() {
			t.Helper()
			// A folder that is not empty is where the new file is written.
			writeFile(t, filepath.Join(path+".new", "in the way"), "")
			return func() { require.NoError(t, os.RemoveAll(path+".new"), "setup: clear the way") }
		}, "log.jsonl"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			stderr, mended := &syncBuffer{}, &atomic.Bool{}
			mended.Store(true)
			sessions := t.TempDir()
			namedFile(t, sessions, "s1", "Fix fonts")
			path := filepath.Join(t.TempDir(), "log.jsonl")
			e := startDaily(t, path, &testClock{}, server.WithStderr(stderr), server.WithSessionsDir(sessions),
				server.WithDailyLog(time.UTC, losingFiles{projection.Beside(path), `"Fix fonts"`, `""`, mended}))
			e.requireOK(e.state("s1", askedRed))
			e.startNewFile()
			mend := tt.spoil(t, path, mended)
			files, starts, lines := e.logFiles(), startNames(t, filepath.Dir(path)), e.fileActions()
			e.clock.advance(aDayOn)

			e.trigger()
			e.trigger()

			require.Equal(t, append(lines, "session.docket-off", "session.docket-off"), e.fileActions(), "expected FILE to go on")
			require.Equal(t, files, e.logFiles(), "expected no file closed")
			require.Equal(t, starts, startNames(t, filepath.Dir(path)), "expected nothing kept for the files not started")
			require.Equal(t, 2, strings.Count(stderr.String(), "docket could not start a new log file: "), "expected each try told of, got %q", stderr.String())
			require.Contains(t, stderr.String(), tt.why, "expected stderr to say why")
			mend()
			e.trigger()
			e.requireNewFile()
		})
	}
}

// startNames is the folders with the state files from the start of a log file.
func startNames(t *testing.T, folder string) []string {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(folder, "log.from-*"))
	require.NoError(t, err, "expected to list the starts")
	for i := range found {
		found[i] = filepath.Base(found[i])
	}
	return found
}

func TestServer_docket_starts_on_a_copy_of_the_log_file_of_an_old_report(t *testing.T) {
	t.Parallel()
	e := freshDaily(t)
	e.startNewFile()
	e.requireJSON(`{"id":"r1"}`, e.fileReport(text("cards jump"), page(pageJSON)), 200)
	e.post("s1", "story-1", "Which port?")
	e.requireOK(e.withdraw("s1", `["c1"]`))
	e.startNewFiles(12)
	folder := filepath.Dir(e.path)
	files := e.logFiles()
	ofReport := slices.DeleteFunc(slices.Clone(files), func(name string) bool {
		return !strings.Contains(readText(t, filepath.Join(folder, name)), `"report.filed"`)
	})
	require.Len(t, ofReport, 1, "expected the report's file kept, of %v", files)
	first := loggedIn(t, filepath.Join(folder, ofReport[0]))[0]

	copied := t.TempDir()
	start := "log.from-" + strconv.Itoa(first.Seq)
	require.NoError(t, os.WriteFile(filepath.Join(copied, "log.jsonl"), []byte(readText(t, filepath.Join(folder, ofReport[0]))), 0o600), "setup: copy the file")
	require.NoError(t, os.CopyFS(filepath.Join(copied, start), os.DirFS(filepath.Join(folder, start))), "setup: copy the state files")
	_, stderr, err := tryStart(t, copied)

	require.NoError(t, err, "expected docket to start on the copy")
	require.Equal(t, "docket built its state files again from the log: there were none\n", stderr, "expected stderr to say so")
}

func TestServer_logs_that_a_report_is_reviewed_at_the_next_look(t *testing.T) {
	t.Parallel()
	e := freshDaily(t, server.WithSessionsDir(t.TempDir()))
	e.requireJSON(`{"id":"r1"}`, e.fileReport(text("cards jump"), page(pageJSON)), 200)
	e.board()
	writeFile(t, filepath.Join(e.reports, "r1", "reviewed"), "dk-7\n")
	e.clock.advance(2 * time.Second)

	e.board()
	early, servedEarly := e.fileActions(), e.do("GET", "/api/reports/r1", "p1", "")
	e.clock.advance(2 * time.Second)
	e.board()
	served := e.do("GET", "/api/reports/r1", "p1", "")

	require.Equal(t, []string{"report.filed"}, early, "expected no look within 3 s of the last")
	require.Equal(t, 200, servedEarly.status, "expected r1 served until the look, got %s", servedEarly.body)
	require.Equal(t, []string{"report.filed", "report.reviewed"}, e.fileActions(), "expected the line logged")
	require.JSONEq(t, `{"id":"r1","format":"outcome","bead":"dk-7"}`, string(e.logged()[1].Data), "expected the line to name r1 and its bead")
	require.Equal(t, 404, served.status, "expected r1 no longer served, got %s", served.body)
}

func TestServer_a_session_whose_restart_failed_stays_until_the_owner_removes_it(t *testing.T) {
	t.Parallel()
	rows := []row{
		{"p1", "session.started", `{"token":"dk-5","window":"window:w1","project":"shop","dir":"/work/shop","mode":"auto","prompt":"Build it"}`},
		{"s5", "session.linked", `{"tab":"dk-5"}`}, {"s5", "land.requested", `{}`}, {"s5", "land.typed", `{}`},
		{"s5", "handoff.complete", `{"handoff":"go on"}`}, {"s5", "restart.opening", `{"tab":"dk-55"}`}, {"s5", "restart.failed", `{"error":"no tab"}`},
	}
	e := startDaily(t, datedLog(t, rows...), &testClock{}, server.WithSessionsDir(t.TempDir()))
	before := e.shownSessions()
	e.startNewFiles(2)

	kept := e.shownSessions()
	e.requireOK(e.exec(removeRequest(removeChange, "s5")))
	e.startNewFile()

	require.Len(t, before, 1, "expected s5 shown")
	require.Equal(t, before, kept, "expected s5 as before after two new files")
	require.Contains(t, sessionsThatLeft(e.logged()), "s5", "expected s5 to leave once removed")
}

// sessionsThatLeft is the session of each session.left line.
func sessionsThatLeft(lines []logged) []string {
	left := []string{}
	for _, l := range lines {
		if l.Action == "session.left" {
			left = append(left, l.Session)
		}
	}
	return left
}

func TestServer_starts_on_a_log_holding_sends_with_and_without_their_answers(t *testing.T) {
	t.Parallel()
	path := datedLog(t,
		askRow("c1"),
		row{"p1", "card.answered", `{"card":"c1","answer":"Port 8080"}`},
		row{"p1", "session.sent", `{"session":"s1","batch":"b1"}`},
		askRow("c2"),
		row{"p1", "card.answered", `{"card":"c2","answer":"Port 9090"}`},
	)
	e := startDaily(t, path, heldAt(time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)))
	e.requireJSON(`{"batch":"b2"}`, e.send("s1"), 200)
	remove(t, filepath.Dir(path), []string{"projection"})

	got := e.restartDaily()
	claimed := got.claim("s1")

	require.Contains(t, readText(t, path), `"answers":[{"card":"c2"`, "setup: expected the new send to hold its answers")
	got.requireJSON(`{"batch":"b1","text":"c1: Port 8080\n"}`, claimed, 200)
	got.requireJSON(`{"batch":"b2","text":"c2: Port 9090\n"}`, got.claim("s1"), 200)
}

func TestServer_a_follow_up_to_an_answer_of_an_earlier_day_quotes_it(t *testing.T) {
	t.Parallel()
	e := freshDaily(t)
	e.post("s1", "story-1", "Which port?")
	e.requireOK(e.answer("c1", "Port 8080"))
	e.requireOK(e.send("s1"))
	e.requireOK(e.claim("s1"))
	e.startNewFiles(2)
	e = e.restartDaily()

	posted := e.do("POST", "/api/asks", "", `{"session":"s1","project":"/work/shop","source":"story-1","kind":"story","briefing":"b","asks":[`+
		`{"question":"Which host?","options":["a","b"],"recommendation":"a","why":"w","follows":"c1"}]}`)

	e.requireJSON(`{"ids":["c2"],"url":"`+docketURL+`"}`, posted, 200)
	require.Equal(t, map[string]*cardQuote{"c2": {Card: "c1", Question: "Which port?", Answer: "Port 8080"}}, e.quotes(),
		"expected the earlier question and answer quoted")
}

func TestServer_starts_on_a_log_from_before_the_state_files_and_keeps_what_it_holds(t *testing.T) {
	t.Parallel()
	const ofReport, ofAnswer = "log-2026-03-08.jsonl", "log-2026-03-09.jsonl"
	folder := t.TempDir()
	started := func(closed string, seq int, apply string) row {
		return row{"", "log.started", fmt.Sprintf(`{"closed":%q,"seq":%d,"card":"c12","batch":"b5","report":"r3","apply":%s,"repeats":[]}`, closed, seq, apply)}
	}
	named := `{"file":"` + ofReport + `","seqs":[1]}`
	writeFile(t, filepath.Join(folder, ofReport), logText(1, "2026-03-08", []row{reportRow("r3", "The list jumps")}))
	writeFile(t, filepath.Join(folder, ofAnswer), logText(2, "2026-03-09", []row{
		started(ofReport, 1, "["+named+"]"), askRow("c12"),
		{"p1", "card.answered", `{"card":"c12","answer":"Port 8080"}`},
		{"p1", "session.sent", `{"session":"s1","batch":"b5"}`},
	}))
	writeFile(t, filepath.Join(folder, "log.jsonl"), logText(6, "2026-03-10", []row{
		started(ofAnswer, 5, "["+named+`,{"file":"`+ofAnswer+`","seqs":[3,4,5]}]`),
	}))
	stderr := &syncBuffer{}
	e := startDaily(t, filepath.Join(folder, "log.jsonl"), heldAt(dayAfter), server.WithStderr(stderr))
	atStart, told := projectionOf(t, folder), stderr.String()
	e.trigger()
	e.requireNewFile()
	kept := t.TempDir()
	copyFiles(t, folder, kept, "log.jsonl", ofReport)
	copyFolder(t, filepath.Join(folder, "projection"), filepath.Join(kept, "projection"))

	got, again, err := tryStart(t, kept)

	require.NoError(t, err, "expected docket to start on FILE, projection/ and the report's file alone")
	require.Equal(t, "docket built its state files again from the log: there were none\n", told, "expected the first start to say so")
	require.Len(t, atStart, 11, "expected the state files written at the first start")
	require.Empty(t, again, "expected nothing to tell")
	require.Equal(t, 200, got.do("GET", "/api/reports/r3", "p1", "").status, "expected r3")
	got.requireJSON(`{"batch":"b5","text":"c12: Port 8080\n"}`, got.claim("s1"), 200)
}

// scheduledFolder is the folder of a docket that was switched on and started
// al-e, with its state files written, and the board it showed. With newFile it
// has gone on in a second log file, else it is still in its first.
func scheduledFolder(t *testing.T, newFile bool) (folder string, shown map[string]any) {
	t.Helper()
	path := datedLog(t,
		row{"p1", "scheduler.switched", `{"on":true}`},
		row{"scheduler", "scheduler.started", `{"epic":"al-e","title":"Phone app","project":"/work/alpha","token":"dk-0a1b2c3d","window":"window:w9"}`})
	at := time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)
	if newFile {
		at = dayAfter
	}
	e := startDaily(t, path, heldAt(at))
	e.trigger()
	shown, _ = e.boardAndSeq()
	return filepath.Dir(path), shown
}

// Only a copy that is there and whole but for scheduler.json tells of a docket
// from before the scheduler.
func TestServer_builds_a_missing_scheduler_json_again_from_the_log(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		newFile bool
		// gone is what is missing from the log's folder.
		gone []string
	}{
		{"with the copy gone and an older log file kept", true, []string{"projection/scheduler.json", "log.from-*"}},
		{"with the copy lacking another file too and an older log file kept", true, []string{"projection/scheduler.json", "log.from-*/scheduler.json", "log.from-*/units.json"}},
		{"in the first log file, which never had a copy", false, []string{"projection/scheduler.json"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			folder, want := scheduledFolder(t, tt.newFile)
			before := projectionOf(t, folder)
			remove(t, folder, tt.gone)

			e, stderr, err := tryStart(t, folder)
			require.NoError(t, err, "expected docket to start")
			shown, _ := e.boardAndSeq()

			require.Equal(t, "docket built its state files again from the log: scheduler.json is missing or empty\n", stderr, "expected stderr to say so")
			require.Equal(t, want, shown, "expected the scheduler as before")
			require.Equal(t, before, projectionOf(t, folder), "expected every state file as it was, with what the scheduler remembers")
		})
	}
}

func TestServer_refuses_to_start_when_what_the_scheduler_remembers_would_be_lost(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// gone is what is missing from the log's folder.
		gone []string
	}{
		{"with the copy gone and no older log file", []string{"projection/scheduler.json", "log.from-*", "log-*.jsonl"}},
		{"with the copy lacking another file too and no older log file", []string{"projection/scheduler.json", "log.from-*/scheduler.json", "log.from-*/units.json", "log-*.jsonl"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			folder, _ := scheduledFolder(t, true)
			remove(t, folder, tt.gone)
			before := keptIn(t, folder)

			_, _, err := tryStart(t, folder)

			require.ErrorContains(t, err, "cannot build the state files again, as no log file kept leads up to line 4", "expected docket to say what is missing")
			require.Equal(t, before, keptIn(t, folder), "expected no log line and no state file changed")
		})
	}
}

// The state files a new log file starts with, scheduler.json among them, are
// enough to start docket on it.
func TestServer_starts_on_a_new_log_file_with_the_scheduler_as_it_was_with_no_older_file(t *testing.T) {
	t.Parallel()
	folder, want := scheduledFolder(t, true)
	before := projectionOf(t, folder)
	remove(t, folder, []string{"log.from-*", "log-*.jsonl"})

	requireStartsAsItWas(t, folder, want, before)
}

func TestServer_starts_on_a_new_log_file_with_the_scheduler_as_it_was_written_under_format_1(t *testing.T) {
	t.Parallel()
	folder, want := scheduledFolder(t, true)
	before := projectionOf(t, folder)
	asFirstSchedulerFormat(t, folder)

	requireStartsAsItWas(t, folder, want, before)
}

// requireStartsAsItWas requires docket to start on the folder with nothing told,
// the board it showed and the state files it had.
func requireStartsAsItWas(t *testing.T, folder string, want map[string]any, files map[string]string) {
	t.Helper()
	e, stderr, err := tryStart(t, folder)
	require.NoError(t, err, "expected docket to start")
	shown, _ := e.boardAndSeq()

	require.Empty(t, stderr, "expected nothing told")
	require.Equal(t, want, shown, "expected the scheduler still on")
	require.Equal(t, files, projectionOf(t, folder), "expected every state file as it was, with the run")
}

// asFirstSchedulerFormat rewrites projection/scheduler.json of the log's folder
// as one of format 1.
func asFirstSchedulerFormat(t *testing.T, folder string) {
	t.Helper()
	text := readText(t, filepath.Join(folder, "projection", "scheduler.json"))
	_, rest, found := strings.Cut(text, ",")
	require.True(t, found, "setup: expected a format in scheduler.json")
	replaceState(t, folder, "scheduler.json", `{"format":1,`+rest)
}

// A docket from before the scheduler, still in its first log file, leaves no
// copy and no scheduler.json.
func TestServer_starts_silently_on_a_first_log_file_from_before_the_scheduler(t *testing.T) {
	t.Parallel()
	path := datedLog(t, otherRows(1)...)
	folder := filepath.Dir(path)
	startDaily(t, path, heldAt(time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC))).trigger()
	remove(t, folder, []string{"projection/scheduler.json"})

	e, stderr, err := tryStart(t, folder)
	require.NoError(t, err, "expected docket to start")
	shown := e.visible()["scheduler"]

	require.Empty(t, stderr, "expected nothing told")
	require.Equal(t, map[string]any{"on": false, "runs": []any{}, "slots": unsetSlots()}, shown, "expected the scheduler off")
}

// A docket from before the scheduler wrote no scheduler.json, neither in
// projection/ nor in the copy from the start of a log file. No older log file is
// kept here, so docket can go on only from that copy.
func TestServer_takes_a_copy_without_scheduler_json_as_whole_and_starts_a_new_log_file_on_it(t *testing.T) {
	t.Parallel()
	nothing := func(*env) {}
	switchOn := func(e *env) {
		e.t.Helper()
		e.requireOK(e.exec(changed("p1:s1", pageRequest("/api/scheduler", `{"on":true}`))))
	}
	tests := []struct {
		name string
		// since is what is done in the log file of the copy.
		since func(e *env)
		gone  []string
		on    bool
	}{
		{"nor does projection/ hold one", nothing, []string{"projection/scheduler.json", "log.from-*/scheduler.json"}, false},
		{"though projection/ holds one", nothing, []string{"log.from-*/scheduler.json"}, false},
		{"with a switch logged since the copy", switchOn, []string{"projection/scheduler.json", "log.from-*/scheduler.json"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := freshDaily(t)
			e.post("s1", "story-1", "Which port?")
			e.requireOK(e.withdraw("s1", `["c1"]`))
			e.startNewFile()
			folder := filepath.Dir(e.path)
			tt.since(e)
			e.srv.Close()
			removeAny(t, folder, append(tt.gone, "log-*.jsonl"))
			stderr := &syncBuffer{}

			got := e.restartDaily(server.WithStderr(stderr))
			shown := got.visible()["scheduler"]
			got.startNewFile()

			require.Equal(t, map[string]any{"on": tt.on, "runs": []any{}, "slots": unsetSlots()}, shown, "expected the scheduler as the log says")
			require.Contains(t, projectionOf(t, folder)["scheduler"], `"On":`+strconv.FormatBool(tt.on), "expected scheduler.json written")
			require.Empty(t, stderr.String(), "expected nothing told")
		})
	}
}

// removeAny removes from the folder what the patterns match, if anything.
func removeAny(t *testing.T, folder string, patterns []string) {
	t.Helper()
	for _, pattern := range patterns {
		found, err := filepath.Glob(filepath.Join(folder, pattern))
		require.NoError(t, err, "setup: list %s", pattern)
		for _, path := range found {
			require.NoError(t, os.RemoveAll(path), "setup: remove %s", path)
		}
	}
}

// closedNow is the name FILE gets when it is closed, in UTC.
func (e *env) closedNow() string {
	e.t.Helper()
	var first log.Line
	line, _, _ := strings.Cut(readText(e.t, e.path), "\n")
	require.NoError(e.t, json.Unmarshal([]byte(line), &first, logjson.Reading), "expected a first line")
	return fmt.Sprintf("log-%s.jsonl", first.At.UTC().Format("2006-01-02"))
}
