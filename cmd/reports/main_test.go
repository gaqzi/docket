// The black-box cases of the reports command live here: the listing, the done
// outline, the already-reviewed refusal, the wrapper and the one escaping case,
// each by running the built binary against a log and a reports folder in a
// temp dir. The cut, the window, the filing order, the multi-line text, the
// outcome rules and the escaping of each value are unit tests in
// units_test.go, so this file stays small.

package main_test

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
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
	defer os.RemoveAll(dir)
	reportsBinary = filepath.Join(dir, "reports")
	if out, err := exec.Command("go", "build", "-o", reportsBinary, ".").CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "expected the binary to build: %v\n%s", err, out)
		return 1
	}
	return m.Run()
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
		exit, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatalf("expected the binary to run, got %v", err)
		}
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
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func mkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	mkdir(t, filepath.Dir(path))
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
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
		if !strings.Contains(got, want) {
			t.Errorf("expected %s to contain %q, got:\n%s", what, want, got)
		}
	}
}

func requireOmits(t *testing.T, what, got string, unwanted ...string) {
	t.Helper()
	for _, s := range unwanted {
		if strings.Contains(got, s) {
			t.Errorf("expected %s to omit %q, got:\n%s", what, s, got)
		}
	}
}

func requireLine(t *testing.T, what, got, want string) {
	t.Helper()
	for _, line := range strings.Split(got, "\n") {
		if line == want {
			return
		}
	}
	t.Errorf("expected %s to hold the line %q, got:\n%s", what, want, got)
}

func requireNoLineStartingWith(t *testing.T, stdout, prefix string) {
	t.Helper()
	for _, line := range strings.Split(stdout, "\n") {
		if strings.HasPrefix(line, prefix) {
			t.Errorf("expected no line starting with %q, got %q", prefix, line)
		}
	}
}

// blocks splits a listing at the line holding r2's text: what comes before
// is r1's block, the rest is r2's.
func blocks(t *testing.T, stdout string) (r1, r2 string) {
	t.Helper()
	i := strings.Index(stdout, r2Text)
	if i < 0 {
		t.Fatalf("expected the listing to hold r2's text, got:\n%s", stdout)
	}
	start := strings.LastIndex(stdout[:i], "\n") + 1
	return stdout[:start], stdout[start:]
}

func TestReports_lists_unreviewed_reports_with_what_came_before_them(t *testing.T) {
	t.Parallel()
	logFile, reports := fixture(t)

	got := run(t, bareEnv(t.TempDir()), "--log", logFile)

	if got.status != 0 {
		t.Fatalf("expected exit status 0, got %d, stderr %q", got.status, got.stderr)
	}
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
	if len(lines) != 2 {
		t.Fatalf("expected two lines, got %d:\n%s", len(lines), got.stdout)
	}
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

			if got.status != tt.wantStatus {
				t.Errorf("expected exit status %d, got %d", tt.wantStatus, got.status)
			}
			requireContains(t, "stderr", got.stderr, tt.wantStderr)
			content, err := os.ReadFile(filepath.Join(reports, "r2", "reviewed"))
			if tt.wantExists != (err == nil) {
				t.Fatalf("expected reviewed file existence %v, got error %v", tt.wantExists, err)
			}
			if gotFile := strings.TrimRight(string(content), "\n"); gotFile != tt.wantFile {
				t.Errorf("expected reviewed file %q, got %q", tt.wantFile, gotFile)
			}
		})
	}
}

func TestReports_done_refuses_a_report_already_reviewed(t *testing.T) {
	t.Parallel()
	logFile, reports := fixture(t)
	reviewed := filepath.Join(reports, "r1", "reviewed")
	writeFile(t, reviewed, "dk-5lb.40\n")

	got := run(t, bareEnv(t.TempDir()), "--log", logFile, "done", "r1", "dropped: noise")

	if got.status != 1 {
		t.Errorf("expected exit status 1, got %d", got.status)
	}
	requireContains(t, "stderr", got.stderr, "r1 is already reviewed: dk-5lb.40")
	content, err := os.ReadFile(reviewed)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "dk-5lb.40\n" {
		t.Errorf("expected the reviewed file to stay %q, got %q", "dk-5lb.40\n", content)
	}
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
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	writeLog(t, filepath.Join(dir, "log.jsonl"), fixtureLines()...)
	cmd := exec.CommandContext(t.Context(), script, "--log", "log.jsonl", "--all")
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		t.Fatalf("expected the wrapper to run, got %v, stderr %q", err, stderr.String())
	}

	want := "r1 " + r1At + " unreviewed " + r1Text + "\nr2 2026-12-20T11:10:00Z unreviewed " + r2Text + "\n"
	if stdout.String() != want {
		t.Errorf("expected the listing %q, got %q", want, stdout.String())
	}
}

func TestScriptReports_is_an_executable_wrapper_whose_header_gives_the_usage(t *testing.T) {
	t.Parallel()
	path := filepath.Join("..", "..", "script", "reports")

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("expected script/reports to exist, got %v", err)
	}
	if info.Mode()&0o111 == 0 {
		t.Errorf("expected script/reports to be executable, got mode %v", info.Mode())
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	header := string(content)
	if i := strings.Index(header, "\n\n"); i >= 0 {
		header = header[:i]
	}
	requireContains(t, "the header comment", header, "script/reports [--log FILE]", "--all", "done", "--log")
}

func TestReports_done_refuses_an_id_that_was_never_filed(t *testing.T) {
	t.Parallel()
	logFile, reports := fixture(t)

	got := run(t, bareEnv(t.TempDir()), "--log", logFile, "done", "r9", "dk-5lb.40")

	if got.status != 1 {
		t.Errorf("expected exit status 1, got %d", got.status)
	}
	requireContains(t, "stderr", got.stderr, "no report r9")
	if _, err := os.Stat(filepath.Join(reports, "r9")); err == nil {
		t.Errorf("expected no reports/r9 folder")
	}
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

			if got.status != 2 {
				t.Errorf("expected exit status 2, got %d", got.status)
			}
			requireContains(t, "stderr", got.stderr, tt.wantStderr)
		})
	}
}

func TestReports_h_prints_the_usage_listing_the_flags_and_exits_0(t *testing.T) {
	t.Parallel()

	got := run(t, bareEnv(t.TempDir()), "-h")

	if got.status != 0 {
		t.Errorf("expected exit status 0, got %d", got.status)
	}
	requireContains(t, "stderr", got.stderr, "-log", "-all")
	if got.stdout != "" {
		t.Errorf("expected empty stdout, got %q", got.stdout)
	}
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
	if refused.status != 1 {
		t.Errorf("expected exit status 1, got %d", refused.status)
	}
	requireContains(t, "stderr", refused.stderr, "attachment named reviewed")
	content, err := os.ReadFile(reviewed)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "secret\x1b[2J" {
		t.Errorf("expected the file to stay %q, got %q", "secret\x1b[2J", content)
	}
}
