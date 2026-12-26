// The black-box cases of the reports command live here: the listing, the done
// outline, the already-reviewed refusal, the wrapper, the one escaping case and
// the listing onto a full disk, each by running the built binary against a log
// and a reports folder in a temp dir. The cut, the window, the filing order, the
// multi-line text, the outcome rules, the escaping of each value and the rest of
// what a failed write of the listing does are unit tests in units_test.go, so
// this file stays small.

package main_test

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// reportsBinary is the path of the reports binary, built once for the whole run.
var reportsBinary string

func TestMain(m *testing.M) {
	os.Exit(runWithBinary(m))
}

func runWithBinary(m *testing.M) int {
	dir, err := os.MkdirTemp("", "reports-bin-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "expected a directory for the binary:", err)
		return 1
	}
	defer removeBinaryDir(dir)
	reportsBinary = filepath.Join(dir, "reports")
	if out, err := exec.Command("go", "build", "-o", reportsBinary, ".").CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "expected the binary to build: %v\n%s", err, out)
		return 1
	}
	return m.Run()
}

func removeBinaryDir(dir string) {
	_ = os.RemoveAll(dir) //nolint:errcheck // the tests are over, only the built binary is left (agreed cleanup-failure-dropped)
}

type result struct {
	stdout string
	stderr string
	status int
}

// run starts the binary with the given environment and returns what it wrote.
func run(t *testing.T, env []string, args ...string) result {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), reportsBinary, args...)
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	status := 0
	if err != nil {
		exit, ok := errors.AsType[*exec.ExitError](err)
		require.True(t, ok, "expected the binary to run, got %v", err)
		status = exit.ExitCode()
	}
	return result{stdout: stdout.String(), stderr: stderr.String(), status: status}
}

// bareEnv is an environment with no XDG_STATE_HOME and the given home.
func bareEnv(home string) []string {
	return []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home}
}

func logLine(seq int, at, action, data string) string {
	return fmt.Sprintf(`{"seq":%d,"at":%q,"session":"s1","action":%q,"data":%s}`, seq, at, action, data)
}

func writeLog(t *testing.T, path string, lines ...string) {
	t.Helper()
	err := os.MkdirAll(filepath.Dir(path), 0o700)
	require.NoError(t, err, "expected the folder of the log %s", path)
	err = os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600)
	require.NoError(t, err, "expected the log %s to be written", path)
}

func mkdir(t *testing.T, path string) {
	t.Helper()
	err := os.MkdirAll(path, 0o700)
	require.NoError(t, err, "expected the folder %s", path)
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	mkdir(t, filepath.Dir(path))
	err := os.WriteFile(path, []byte(content), 0o600)
	require.NoError(t, err, "expected the file %s to be written", path)
}

const (
	r1At   = "2026-12-20T11:09:51Z"
	r1Text = "The File button looks odd"
	r2Text = "cards grow when I answer"
)

// fixtureLines are lines 1 to 8 of the background log: six actions, then
// reports r1 and r2, each report line carrying the page snapshot.
func fixtureLines() []string {
	snapshot := `"model":{"a":1},"messages":["m"],"scroll":{"y":3}`
	return []string{
		logLine(1, "2026-12-20T11:00:01Z", "step.one", `{"n":1}`),
		logLine(2, "2026-12-20T11:00:02Z", "step.two", `{"n":2}`),
		logLine(3, "2026-12-20T11:00:03Z", "card.answered", `{"card":"c1","answer":"8080"}`),
		logLine(4, "2026-12-20T11:00:04Z", "step.four", `{"n":4}`),
		logLine(5, "2026-12-20T11:00:05Z", "step.five", `{"n":5}`),
		logLine(6, "2026-12-20T11:00:06Z", "step.six", `{"n":6}`),
		logLine(7, r1At, "report.filed", `{"id":"r1","build":"abc123","text":"`+r1Text+`","attachments":["shot.png"],`+snapshot+`}`),
		logLine(8, "2026-12-20T11:10:00Z", "report.filed", `{"id":"r2","build":"abc123","text":"`+r2Text+`","attachments":[],`+snapshot+`}`),
	}
}

// fixture writes the background: the log, an empty reports/r2 and reports/r1
// holding shot.png. It returns the log path and the reports folder.
func fixture(t *testing.T) (logFile, reports string) {
	t.Helper()
	dir := t.TempDir()
	logFile = filepath.Join(dir, "log.jsonl")
	reports = filepath.Join(dir, "reports")
	writeLog(t, logFile, fixtureLines()...)
	mkdir(t, filepath.Join(reports, "r2"))
	writeFile(t, filepath.Join(reports, "r1", "shot.png"), "png")
	return logFile, reports
}

func requireContains(t *testing.T, what, got string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		require.Contains(t, got, want, "expected %s to contain %q", what, want)
	}
}

func requireOmits(t *testing.T, what, got string, unwanted ...string) {
	t.Helper()
	for _, s := range unwanted {
		require.NotContains(t, got, s, "expected %s to omit %q", what, s)
	}
}

func requireLine(t *testing.T, what, got, want string) {
	t.Helper()
	require.Contains(t, strings.Split(got, "\n"), want, "expected %s to hold the line %q", what, want)
}

func requireNoLineStartingWith(t *testing.T, stdout, prefix string) {
	t.Helper()
	for line := range strings.SplitSeq(stdout, "\n") {
		require.False(t, strings.HasPrefix(line, prefix), "expected no line starting with %q, got %q", prefix, line)
	}
}

// blocks splits a listing at the line holding r2's text: what comes before
// is r1's block, the rest is r2's.
func blocks(t *testing.T, stdout string) (r1, r2 string) {
	t.Helper()
	i := strings.Index(stdout, r2Text)
	require.GreaterOrEqual(t, i, 0, "expected the listing to hold r2's text, got:\n%s", stdout)
	start := strings.LastIndex(stdout[:i], "\n") + 1
	return stdout[:start], stdout[start:]
}

func TestReports_lists_unreviewed_reports_with_what_came_before_them(t *testing.T) {
	t.Parallel()
	logFile, reports := fixture(t)

	got := run(t, bareEnv(t.TempDir()), "--log", logFile)

	require.Equal(t, 0, got.status, "expected exit status 0, stderr %q", got.stderr)
	requireOmits(t, "stdout", got.stdout, `"model"`, `"messages"`, `"scroll"`)
	r1, r2 := blocks(t, got.stdout)
	requireContains(t, "r1's block", r1,
		"r1", r1At, "abc123", r1Text,
		filepath.Join(reports, "r1", "shot.png"),
		"step.two", "card.answered", `{"card":"c1","answer":"8080"}`, "step.six",
	)
	requireOmits(t, "r1's block", r1, "step.one")
	requireLine(t, "r1's block", r1, "r1 "+r1At+" abc123 "+r1Text)
	requireLine(t, "r1's block", r1, `  3 2026-12-20T11:00:03Z card.answered s1 {"card":"c1","answer":"8080"}`)
	requireContains(t, "r2's block", r2, "r2", "report.filed", `{"id":"r1"`)
	requireLine(t, "r2's block", r2, `  7 `+r1At+` report.filed s1 {"id":"r1","build":"abc123","text":"`+r1Text+`","attachments":["shot.png"]}`)
	requireOmits(t, "r2's block", r2, filepath.Join(reports, "r2"))
}

func TestReports_exits_1_saying_why_when_the_listing_goes_to_a_full_disk(t *testing.T) {
	t.Parallel()
	logFile, _ := fixture(t)

	// The shell opens /dev/full, which refuses every write for want of space.
	cmd := exec.CommandContext(t.Context(), "sh", "-c", `exec "$0" "$@" >/dev/full`, reportsBinary, "--log", logFile)
	cmd.Env = bareEnv(t.TempDir())
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	err := cmd.Run()

	exit, ok := errors.AsType[*exec.ExitError](err)
	require.True(t, ok, "expected the binary to run and fail, got %v, stderr %q", err, stderr.String())
	require.Equal(t, 1, exit.ExitCode(), "expected exit status 1, stderr %q", stderr.String())
	require.Regexp(t, `\Acannot write the listing: [^\n]*no space left on device\n\z`, stderr.String(), "expected one line on stderr saying why")
}

func TestReports_leaves_out_a_reviewed_report(t *testing.T) {
	t.Parallel()
	logFile, reports := fixture(t)
	writeFile(t, filepath.Join(reports, "r1", "reviewed"), "dk-5lb.40\n")

	got := run(t, bareEnv(t.TempDir()), "--log", logFile)

	requireContains(t, "stdout", got.stdout, r2Text)
	requireNoLineStartingWith(t, got.stdout, "r1 ")
	requireOmits(t, "stdout", got.stdout, filepath.Join(reports, "r1", "shot.png"), "step.two")
}

func TestReports_all_lists_every_report_with_its_outcome(t *testing.T) {
	t.Parallel()
	logFile, reports := fixture(t)
	writeFile(t, filepath.Join(reports, "r1", "reviewed"), "dk-5lb.40\n")

	got := run(t, bareEnv(t.TempDir()), "--log", logFile, "--all")

	lines := strings.Split(strings.TrimSpace(got.stdout), "\n")
	require.Len(t, lines, 2, "expected two lines, got:\n%s", got.stdout)
	requireContains(t, "first line", lines[0], "r1", "dk-5lb.40", r1Text)
	requireContains(t, "second line", lines[1], "r2", "unreviewed", r2Text)
}

func TestReports_done_records_an_outcome_or_refuses_it(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		outcome    string
		wantStatus int
		wantFile   string
		wantExists bool
		wantStderr string
	}{
		{name: "a bead id", outcome: "dk-5lb.40", wantStatus: 0, wantFile: "dk-5lb.40", wantExists: true, wantStderr: ""},
		{name: "dropped with a why", outcome: "dropped: duplicate of r1", wantStatus: 0, wantFile: "dropped: duplicate of r1", wantExists: true, wantStderr: ""},
		{name: "dropped without a why", outcome: "dropped:", wantStatus: 1, wantFile: "", wantExists: false, wantStderr: "dropped needs a why"},
		{name: "neither a bead id nor dropped", outcome: "maybe later", wantStatus: 1, wantFile: "", wantExists: false, wantStderr: "an outcome is a bead id or dropped: why"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			logFile, reports := fixture(t)

			got := run(t, bareEnv(t.TempDir()), "--log", logFile, "done", "r2", tt.outcome)

			require.Equal(t, tt.wantStatus, got.status, "expected the exit status of done r2 %q", tt.outcome)
			requireContains(t, "stderr", got.stderr, tt.wantStderr)
			content, err := os.ReadFile(filepath.Join(reports, "r2", "reviewed"))
			require.Equal(t, tt.wantExists, err == nil, "expected reviewed file existence %v, got error %v", tt.wantExists, err)
			require.Equal(t, tt.wantFile, strings.TrimRight(string(content), "\n"), "expected the content of the reviewed file")
		})
	}
}

func TestReports_done_refuses_a_report_already_reviewed(t *testing.T) {
	t.Parallel()
	logFile, reports := fixture(t)
	reviewed := filepath.Join(reports, "r1", "reviewed")
	writeFile(t, reviewed, "dk-5lb.40\n")

	got := run(t, bareEnv(t.TempDir()), "--log", logFile, "done", "r1", "dropped: noise")

	require.Equal(t, 1, got.status, "expected done on a reviewed report to exit 1")
	requireContains(t, "stderr", got.stderr, "r1 is already reviewed: dk-5lb.40")
	content, err := os.ReadFile(reviewed)
	require.NoError(t, err, "expected the reviewed file to be read")
	require.Equal(t, "dk-5lb.40\n", string(content), "expected the reviewed file to stay as it was")
}

func TestReports_reads_the_log_under_XDG_STATE_HOME_without_log(t *testing.T) {
	t.Parallel()
	state := t.TempDir()
	writeLog(t, filepath.Join(state, "docket", "log.jsonl"), fixtureLines()...)
	env := append(bareEnv(t.TempDir()), "XDG_STATE_HOME="+state)

	got := run(t, env)

	requireContains(t, "stdout", got.stdout, r1Text, r2Text)
}

func TestReports_reads_the_log_under_home_local_state_without_log_or_XDG_STATE_HOME(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	writeLog(t, filepath.Join(home, ".local", "state", "docket", "log.jsonl"), fixtureLines()...)

	got := run(t, bareEnv(home))

	requireContains(t, "stdout", got.stdout, r1Text, r2Text)
}

func TestReports_prints_no_escape_byte_and_no_forged_header_from_a_report_text(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	logFile := filepath.Join(dir, "log.jsonl")
	writeLog(t, logFile,
		logLine(1, r1At, "report.filed", `{"id":"r1","build":"abc123","text":"hi\u001b[2J\nr9 2026-12-20T11:11:00Z abc123 forged","attachments":[]}`),
	)

	got := run(t, bareEnv(t.TempDir()), "--log", logFile)

	requireOmits(t, "stdout", got.stdout, "\x1b")
	requireNoLineStartingWith(t, got.stdout, "r9 ")
}

func TestScriptReports_lists_with_a_relative_log_from_another_directory(t *testing.T) {
	t.Parallel()
	script, err := filepath.Abs(filepath.Join("..", "..", "script", "reports"))
	require.NoError(t, err, "expected the path of script/reports")
	dir := t.TempDir()
	writeLog(t, filepath.Join(dir, "log.jsonl"), fixtureLines()...)
	cmd := exec.CommandContext(t.Context(), script, "--log", "log.jsonl", "--all")
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err = cmd.Run()

	require.NoError(t, err, "expected the wrapper to run, stderr %q", stderr.String())
	want := "r1 " + r1At + " unreviewed " + r1Text + "\nr2 2026-12-20T11:10:00Z unreviewed " + r2Text + "\n"
	require.Equal(t, want, stdout.String(), "expected the listing from the wrapper")
}

func TestScriptReports_is_an_executable_wrapper_whose_header_gives_the_usage(t *testing.T) {
	t.Parallel()
	path := filepath.Join("..", "..", "script", "reports")

	info, err := os.Stat(path)
	require.NoError(t, err, "expected script/reports to exist")
	require.NotZero(t, info.Mode()&0o111, "expected script/reports to be executable, got mode %v", info.Mode())
	content, err := os.ReadFile(path)
	require.NoError(t, err, "expected script/reports to be read")
	header, _, _ := strings.Cut(string(content), "\n\n")
	requireContains(t, "the header comment", header, "script/reports [--log FILE]", "--all", "done", "--log")
}

func TestReports_done_refuses_an_id_that_was_never_filed(t *testing.T) {
	t.Parallel()
	logFile, reports := fixture(t)

	got := run(t, bareEnv(t.TempDir()), "--log", logFile, "done", "r9", "dk-5lb.40")

	require.Equal(t, 1, got.status, "expected done on an id never filed to exit 1")
	requireContains(t, "stderr", got.stderr, "no report r9")
	_, err := os.Stat(filepath.Join(reports, "r9"))
	require.Error(t, err, "expected no reports/r9 folder")
}

func TestReports_usage_mistakes_exit_2(t *testing.T) {
	t.Parallel()
	logFile, _ := fixture(t)
	tests := []struct {
		name       string
		args       []string
		wantStderr string
	}{
		{name: "done one argument short", args: []string{"--log", logFile, "done", "r1"}, wantStderr: "usage:"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := run(t, bareEnv(t.TempDir()), tt.args...)

			require.Equal(t, 2, got.status, "expected a usage mistake to exit 2")
			requireContains(t, "stderr", got.stderr, tt.wantStderr)
		})
	}
}

func TestReports_h_prints_the_usage_listing_the_flags_and_exits_0(t *testing.T) {
	t.Parallel()

	got := run(t, bareEnv(t.TempDir()), "-h")

	require.Equal(t, 0, got.status, "expected -h to exit 0")
	requireContains(t, "stderr", got.stderr, "-log", "-all")
	require.Empty(t, got.stdout, "expected empty stdout for -h")
}

func TestReports_does_not_take_an_attachment_named_reviewed_for_the_review_record(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	logFile := filepath.Join(dir, "log.jsonl")
	reports := filepath.Join(dir, "reports")
	writeLog(t, logFile,
		logLine(1, r1At, "report.filed", `{"id":"r1","build":"abc123","text":"`+r1Text+`","attachments":["reviewed"]}`),
	)
	reviewed := filepath.Join(reports, "r1", "reviewed")
	writeFile(t, reviewed, "secret\x1b[2J")
	env := bareEnv(t.TempDir())

	listed := run(t, env, "--log", logFile)
	all := run(t, env, "--log", logFile, "--all")
	refused := run(t, env, "--log", logFile, "done", "r1", "dk-5lb.40")

	requireContains(t, "the listing", listed.stdout, r1Text, reviewed)
	requireOmits(t, "the listing", listed.stdout, "\x1b")
	requireContains(t, "the --all line", all.stdout, "unreviewed")
	requireOmits(t, "the --all line", all.stdout, "secret", "\x1b")
	require.Equal(t, 1, refused.status, "expected done to refuse with exit status 1")
	requireContains(t, "stderr", refused.stderr, "attachment named reviewed")
	content, err := os.ReadFile(reviewed)
	require.NoError(t, err, "expected the attachment to be read")
	require.Equal(t, "secret\x1b[2J", string(content), "expected the file to stay as it was")
}
