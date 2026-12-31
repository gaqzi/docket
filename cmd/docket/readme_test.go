// The README's steps to reproduce a report are run here as it words them, on a
// generated log, with docket then started on the copy: a report in FILE, one in
// a closed file, and a target folder that exists already.

package main_test

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/logline"
	"docket/internal/things"
)

// signingKey is what no copy of the log may hold.
const signingKey = "c2VjcmV0LXNpZ25pbmcta2V5LW9mLWRvY2tldC0zMmI"

// reproduceBlock is the sh block under README.md's "Reproduce a report".
func reproduceBlock(t *testing.T) string {
	t.Helper()
	readme, err := os.ReadFile(filepath.Join("..", "..", "README.md"))
	require.NoError(t, err, "expected README.md to be read")
	_, section, found := strings.Cut(string(readme), "\n## Reproduce a report\n")
	require.True(t, found, "expected a \"Reproduce a report\" heading in README.md")
	section, _, _ = strings.Cut(section, "\n## ")
	var block []string
	fence, open := "", false
	for line := range strings.SplitSeq(section, "\n") {
		switch {
		case !open && strings.TrimSpace(line) == "```sh":
			// A block in a list item is indented as its fence is.
			fence, open = line[:strings.Index(line, "`")], true
		case open && strings.TrimSpace(line) == "```":
			return strings.Join(block, "\n") + "\n"
		case open:
			block = append(block, strings.TrimPrefix(line, fence))
		}
	}
	require.FailNow(t, "expected a ```sh block under \"Reproduce a report\" in README.md")
	return ""
}

// startFlags are the flags of the command with which README's "Reproduce a
// report" starts docket, its log in /tmp/r1 replaced by logFile.
func startFlags(t *testing.T, logFile string) []string {
	t.Helper()
	readme, err := os.ReadFile(filepath.Join("..", "..", "README.md"))
	require.NoError(t, err, "expected README.md to be read")
	_, command, found := strings.Cut(string(readme), "`go run ./cmd/docket ")
	require.True(t, found, "expected README.md to say how docket is started on the copy")
	command, _, _ = strings.Cut(command, "`")
	require.Contains(t, command, "/tmp/r1/log.jsonl", "expected the command to start docket on the copy")
	return strings.Fields(strings.ReplaceAll(command, "/tmp/r1/log.jsonl", logFile))
}

// filesUnder is the text of each file under dir, by its path from dir.
func filesUnder(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		text, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		name, err := filepath.Rel(dir, path)
		files[name] = string(text)
		return err
	})
	require.NoError(t, err, "expected the files under %s to be read", dir)
	return files
}

// runReproduce runs the README's block with sh, /tmp/r1 replaced by target, for
// the user with the home.
func runReproduce(t *testing.T, home, target string) ([]byte, error) {
	t.Helper()
	block := reproduceBlock(t)
	require.Contains(t, block, "/tmp/r1", "expected the block to copy to /tmp/r1")
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, "sh", "-c", strings.ReplaceAll(block, "/tmp/r1", target))
	cmd.Dir = t.TempDir()
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home}
	return cmd.CombinedOutput()
}

// logText is a log file whose first line has the seq first; each line is its
// session, action and data.
func logText(first int, lines ...[3]string) string {
	var b strings.Builder
	for i, l := range lines {
		b.WriteString(`{"seq":` + strconv.Itoa(first+i) + `,"at":"2026-03-10T12:00:00Z","session":"` + l[0] + `","action":"` + l[1] + `","data":` + l[2] + "}\n")
	}
	return b.String()
}

// others is n lines that change nothing on the board.
func others(n int) [][3]string {
	lines := make([][3]string, n)
	for i := range lines {
		lines[i] = [3]string{"p1", "file.opened", `{"session":"s1","project":"/work/shop","path":"a.go","status":200}`}
	}
	return lines
}

func keysLine() [3]string {
	return [3]string{"docket", "notifications.keys", `{"private":"` + signingKey + `"}`}
}

func startedLine(data string) [3]string { return [3]string{"", "log.started", "{" + data + "}"} }

func filedLine(id, words string) [3]string {
	return [3]string{"p1", "report.filed", `{"id":"` + id + `","text":"` + words + `","build":"abc123","attachments":[],"page":"folder"}`}
}

// earlierFiles are the two oldest files, seqs 1 to 20: the ask of c1 in the
// first, and in the second its answer and the send, not picked up.
func earlierFiles() map[string]string {
	ask := [3]string{"s1", "asks.posted", `{"project":"/work/shop","source":"story-1","briefing":"b","asks":[{"id":"c1","question":"Which port?","options":["8080","9090"],"recommendation":"r","why":"w","details":[]}]}`}
	return map[string]string{
		"log-2026-03-08.jsonl": logText(1, slices.Concat([][3]string{keysLine(), ask}, others(8))...),
		"log-2026-03-09.jsonl": logText(11, slices.Concat([][3]string{
			startedLine(`"closed":"log-2026-03-08.jsonl","seq":10,"card":"c1","apply":[{"file":"log-2026-03-08.jsonl","seqs":[2]}],"repeats":[]`),
			keysLine(),
			{"p1", "card.answered", `{"card":"c1","answer":"8080","change":"p1:3"}`},
			{"p1", "session.sent", `{"session":"s1","batch":"b1"}`},
		}, others(6))...),
	}
}

// unpicked names the rows of earlierFiles that hold the answer not picked up.
const unpicked = `{"file":"log-2026-03-08.jsonl","seqs":[2]},{"file":"log-2026-03-09.jsonl","seqs":[13,14]}`

// waitingLine is s1 handing in the branch fonts of the repository.
func waitingLine(repository string) [3]string {
	return [3]string{"s1", "merge.requested", `{"project":"` + repository + `","branch":"fonts","commit":"1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a0b"}`}
}

// emptyRepository is a new git repository, with no branch yet.
func emptyRepository(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	out, err := exec.CommandContext(t.Context(), "git", "init", "-q", dir).CombinedOutput()
	require.NoError(t, err, "setup: git init, got: %s", out)
	return dir
}

// requireNothingGivenBack fails once a log file in dir says that a branch did not
// land. Each is read, as docket starts a new one for a log of an earlier day.
func requireNothingGivenBack(t *testing.T, dir string) {
	t.Helper()
	require.Never(t, func() bool {
		logs, err := filepath.Glob(filepath.Join(dir, "*.jsonl"))
		return err != nil || slices.ContainsFunc(logs, func(file string) bool {
			text, err := os.ReadFile(file)
			return err == nil && strings.Contains(string(text), `"action":"merge.returned"`)
		})
	}, 300*time.Millisecond, 20*time.Millisecond, "expected the waiting branch left as it is")
}

// reportInFILE is a log whose FILE starts at seq 41 and holds r1 at seq 44, and
// before it a branch that waits, of the repository, which has no such branch: a
// docket that lands gives it back at once.
func reportInFILE(repository string) map[string]string {
	files := earlierFiles()
	files["log-2026-03-10.jsonl"] = logText(21, slices.Concat([][3]string{
		startedLine(`"closed":"log-2026-03-09.jsonl","seq":20,"card":"c1","batch":"b1","apply":[` + unpicked + `],"repeats":[]`),
		keysLine(),
		{"p1", "notifications.off", `{"endpoint":"https://push.example/a","change":"p1:9"}`},
	}, others(17))...)
	files["log.jsonl"] = logText(41, slices.Concat([][3]string{
		startedLine(`"closed":"log-2026-03-10.jsonl","seq":40,"card":"c1","batch":"b1","apply":[` + unpicked + `],"repeats":[{"file":"log-2026-03-10.jsonl","seqs":[23]}]`),
		keysLine(),
	}, [][3]string{waitingLine(repository), filedLine("r1", "The list jumps"), filedLine("r2", "Filed later")})...)
	return files
}

// reportInAClosedFile is a log with r1 at seq 24 of log-2026-03-10.jsonl, and a
// newer FILE after it.
func reportInAClosedFile() map[string]string {
	files := earlierFiles()
	files["log-2026-03-10.jsonl"] = logText(21, slices.Concat([][3]string{
		startedLine(`"closed":"log-2026-03-09.jsonl","seq":20,"card":"c1","batch":"b1","apply":[` + unpicked + `],"repeats":[{"file":"log-2026-03-09.jsonl","seqs":[13]}]`),
		keysLine(),
	}, others(1), [][3]string{filedLine("r1", "The list jumps"), filedLine("r2", "Filed later")}, others(15))...)
	files["log.jsonl"] = logText(41,
		startedLine(`"closed":"log-2026-03-10.jsonl","seq":40,"card":"c1","batch":"b1","report":"r2","apply":[`+unpicked+`,{"file":"log-2026-03-10.jsonl","seqs":[24,25]}],"repeats":[]`),
		keysLine(),
	)
	return files
}

// withVersion is the log files with their lines as docket writes those of the
// version, v first.
func withVersion(version string, files map[string]string) map[string]string {
	for name, text := range files {
		if strings.HasSuffix(name, ".jsonl") {
			files[name] = strings.ReplaceAll(text, `{"seq":`, `{"v":`+version+`,"seq":`)
		}
	}
	return files
}

// reportAfterStateFiles is a log whose FILE starts at seq 41 from state files, and
// holds r1 at seq 43.
func reportAfterStateFiles(t *testing.T) map[string]string {
	t.Helper()
	earlier := things.New()
	require.NoError(t, earlier.Apply(log.Line{Seq: 40, Session: "docket", Action: logline.ActionKeys, Data: jsontext.Value(keysLine()[2])}), "setup: apply the key")
	files := map[string]string{"log.jsonl": logText(41, [3]string{"", "log.opened", "{}"}, others(1)[0], filedLine("r1", "The list jumps"), filedLine("r2", "Filed later"))}
	for _, file := range earlier.Set().Files() {
		text, err := file.Text()
		require.NoError(t, err, "setup: encode %s", file.Name)
		files["log.from-41/"+file.Name+".json"] = string(text)
		files["projection/"+file.Name+".json"] = "newer than r1"
	}
	return files
}

// homeWith is a home whose docket state folder holds the log's files and the
// folder of report r1, filed at seq. It returns the home and that folder.
func homeWith(t *testing.T, files map[string]string, seq int) (home, state string) {
	t.Helper()
	home = t.TempDir()
	state = filepath.Join(home, ".local", "state", "docket")
	require.NoError(t, os.MkdirAll(filepath.Join(state, "reports", "r1"), 0o700), "setup: make r1's folder")
	for name, text := range files {
		require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(state, name)), 0o700), "setup: make the folder of %s", name)
		require.NoError(t, os.WriteFile(filepath.Join(state, name), []byte(text), 0o600), "setup: write %s", name)
	}
	page := `{"model":{"page":"p1"},"messages":[],"scroll":{"x":0,"y":0}}`
	require.NoError(t, os.WriteFile(filepath.Join(state, "reports", "r1", "page.json"), []byte(page), 0o600), "setup: write the page")
	require.NoError(t, os.WriteFile(filepath.Join(state, "reports", "r1", "seq"), []byte(strconv.Itoa(seq)+"\n"), 0o600), "setup: write the seq")
	require.NoError(t, os.WriteFile(filepath.Join(state, "reports", "r1", "reviewed"), []byte("dk-7\n"), 0o600), "setup: write the review")
	return home, state
}

// namedFiles lists, sorted, the files the first line of the log points to.
func namedFiles(t *testing.T, text string) []string {
	t.Helper()
	first, _, _ := strings.Cut(text, "\n")
	type rows struct {
		File string `json:"file"`
	}
	var line struct {
		Data struct {
			Apply   []rows `json:"apply"`
			Repeats []rows `json:"repeats"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal([]byte(first), &line), "expected the copied log.jsonl to start with a log line, got %q", first)
	var names []string
	for _, r := range slices.Concat(line.Data.Apply, line.Data.Repeats) {
		names = append(names, r.File)
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// requireCopied checks that every named file is among the copied ones, that no
// copied file holds the signing key and that r1's review is not copied.
func requireCopied(t *testing.T, named []string, copied map[string]string) {
	t.Helper()
	for _, name := range named {
		require.Contains(t, copied, name, "expected every file the first line points to to be copied")
	}
	for name, text := range copied {
		require.NotContains(t, text, signingKey, "expected no signing key in the copied %s", name)
		require.NotEqual(t, "reviewed", filepath.Base(name), "expected the review left out")
	}
}

func get(t *testing.T, url string) httpAnswer {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	require.NoError(t, err, "expected a request")
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err, "expected %s to be answered", url)
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	require.NoError(t, err, "expected the answer of %s", url)
	return httpAnswer{res.StatusCode, strings.TrimSpace(string(body))}
}

// noBranchWaits is the check for a log in which no branch waits: none.
func noBranchWaits(*testing.T, string) {}

func TestREADME_steps_reproduce_a_report_of_a_log_file_that_starts_at_any_seq(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		files map[string]string
		seq   int
		named []string
		// left checks what docket, started on the copy, leaves of a branch that waits.
		left func(t *testing.T, target string)
	}{
		{"a report in FILE, which starts at seq 41", reportInFILE(emptyRepository(t)), 44,
			[]string{"log-2026-03-08.jsonl", "log-2026-03-09.jsonl", "log-2026-03-10.jsonl"}, requireNothingGivenBack},
		{"a report in a closed file with a newer FILE after it", reportInAClosedFile(), 24,
			[]string{"log-2026-03-08.jsonl", "log-2026-03-09.jsonl"}, noBranchWaits},
		{"a report in a file that starts from state files", reportAfterStateFiles(t), 43, nil, noBranchWaits},
		{"a report in FILE, of lines of version 2", withVersion("2", reportInFILE(emptyRepository(t))), 44,
			[]string{"log-2026-03-08.jsonl", "log-2026-03-09.jsonl", "log-2026-03-10.jsonl"}, requireNothingGivenBack},
		{"a report after state files, of lines of version 2", withVersion("2", reportAfterStateFiles(t)), 43, nil, noBranchWaits},
		{"a report in FILE, of lines of version 3", withVersion("3", reportInFILE(emptyRepository(t))), 44,
			[]string{"log-2026-03-08.jsonl", "log-2026-03-09.jsonl", "log-2026-03-10.jsonl"}, requireNothingGivenBack},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			home, state := homeWith(t, tt.files, tt.seq)
			source := filesUnder(t, state)
			target := filepath.Join(t.TempDir(), "r1")

			out, err := runReproduce(t, home, target)

			require.NoError(t, err, "expected the README's block to succeed, it printed %q", out)
			require.Equal(t, source, filesUnder(t, state), "expected docket's files to stay as they were")
			copied := filesUnder(t, target)
			require.Equal(t, tt.named, namedFiles(t, copied["log.jsonl"]), "expected log.jsonl to be the file of the report")
			requireCopied(t, tt.named, copied)
			ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
			t.Cleanup(cancel)
			flags := startFlags(t, filepath.Join(target, "log.jsonl"))
			require.Contains(t, flags, "-no-merge", "expected the README to start docket so that nothing is landed")
			base := startListening(t, exec.CommandContext(ctx, docketBinary, append(flags, "-listen", "127.0.0.1", "-port", "0",
				"-sessions", t.TempDir(), "-workspace", t.TempDir())...))
			report := get(t, base+"/api/reports/r1")
			require.Equal(t, http.StatusOK, report.status, "expected the report, got %q", report.body)
			require.JSONEq(t, `{"id":"r1","text":"The list jumps","build":"abc123","attachments":[],"page":"folder",`+
				`"model":{"page":"p1"},"messages":[],"scroll":{"x":0,"y":0}}`, report.body, "expected the report with its page")
			require.Equal(t, http.StatusNotFound, get(t, base+"/api/reports/r2").status, "expected the log to be cut at the report's line")
			tt.left(t, target)
		})
	}
}

func TestREADME_steps_write_nothing_where_the_folder_exists(t *testing.T) {
	t.Parallel()
	home, state := homeWith(t, reportInFILE(emptyRepository(t)), 44)
	source := filesUnder(t, state)
	target := filepath.Join(t.TempDir(), "r1")
	require.NoError(t, os.Mkdir(target, 0o700), "setup: make the target folder")
	require.NoError(t, os.WriteFile(filepath.Join(target, "log.jsonl"), []byte("mine\n"), 0o600), "setup: write a file there")

	out, runErr := runReproduce(t, home, target)

	require.Equal(t, map[string]string{"log.jsonl": "mine\n"}, filesUnder(t, target), "expected the folder to stay as it was, the block printed %q and ended with %v", out, runErr)
	require.Equal(t, source, filesUnder(t, state), "expected docket's files to stay as they were")
}
