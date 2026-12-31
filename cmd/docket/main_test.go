// The black-box tests of the command's basics: a start refused on a log line it
// cannot read, the default log path, the exit status and stderr of -h, a flag
// mistake and an address it cannot listen on, a served request counted at
// /metrics, and a session's withdrawal over HTTP, also in a log read at start.
//
// The command's other cases are in these files of cmd/docket:
//   - close_test.go: a cancel ends a bd lookup that never answers
//   - home_test.go: the board's home, taken from HOME
//   - look_test.go: the transcripts found through CLAUDE_CONFIG_DIR
//   - listen_test.go: no tests, only a stand-in for net.Listen
//   - machine_interfaces_test.go: IPv4 addresses are reported as IPv4
//   - newfile_test.go: the daily log's new file and restart
//   - notifications_test.go: at which Host names the board has the key
//   - programs_test.go: the 5-second limit on a run of bd and of git
//   - push_test.go: posted asks reach a device's push service
//   - readme_test.go: the README's steps to reproduce a report
//   - rex_default_test.go: the rex docket runs when a test names none, started
//     in the test's own process
//   - resolver_test.go: MagicDNS lookups and Tailscale's resolver
//   - rex_stop_test.go: a stop while rex is in a step, and the start after it
//   - run_test.go: the addresses, Host names, origins and URL of a run, a
//     cut-off log line and a landed session's hand-off
//   - serve_test.go: how serve ends on a cancel or a failing listener
//   - sessions_test.go: the work-status records found through -sessions
//   - stop_test.go: what the binary finishes and cuts at a stop signal
//   - unreadable_test.go: a folder it cannot read
//
// internal/cmdline tests the flags: what each sets, the usage text and which
// command lines are mistakes. internal/listen tests the addresses to listen on,
// the Host names to accept and the page's URL. internal/server tests what
// docket serves, logs and runs.

package main_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/goleak"

	"docket/internal/logjson"
	"docket/internal/testsetup"
)

// docketBinary is the path of the docket binary, built once for the whole run.
var docketBinary string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "docket-bin-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "expected a directory for the binary:", err)
		os.Exit(1)
	}
	docketBinary = filepath.Join(dir, "docket")
	if out, err := exec.Command("go", "build", "-o", docketBinary, ".").CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "expected the binary to build: %v\n%s", err, out)
		removeBinaryDir(dir)
		os.Exit(1)
	}
	// The tests in package main, which run the binary too, read its path here.
	if err := os.Setenv("DOCKET_TEST_BINARY", docketBinary); err != nil {
		fmt.Fprintln(os.Stderr, "expected to hand on the path of the binary:", err)
		removeBinaryDir(dir)
		os.Exit(1)
	}
	// No test's docket lands a branch with the owner's land-branches: the stand-in
	// comes first on PATH, and none lies beside the binary.
	if err := standInOnPath(dir); err != nil {
		fmt.Fprintln(os.Stderr, "expected the stand-in land-branches on PATH:", err)
		removeBinaryDir(dir)
		os.Exit(1)
	}
	// No test's docket reads the owner's transcripts. The projects folder is
	// there and empty, so that docket has nothing to say of it.
	if err := makeProjectsDir(filepath.Join(dir, "claude")); err != nil {
		fmt.Fprintln(os.Stderr, "expected to make the projects folder of Claude Code:", err)
		removeBinaryDir(dir)
		os.Exit(1)
	}
	if err := os.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(dir, "claude")); err != nil {
		fmt.Fprintln(os.Stderr, "expected to set the folder of Claude Code:", err)
		removeBinaryDir(dir)
		os.Exit(1)
	}
	// goleak exits the process itself, so the folder is removed in its cleanup.
	goleak.VerifyTestMain(closingIdle{m}, goleak.Cleanup(func(code int) {
		removeBinaryDir(dir)
		os.Exit(code)
	}))
}

// standInOnPath links the stand-in land-branches into a folder of its own below
// dir and puts that first on PATH.
func standInOnPath(dir string) error {
	script, err := filepath.Abs(filepath.Join("..", "..", "internal", "server", "testdata", "land-branches"))
	if err != nil {
		return err
	}
	folder := filepath.Join(dir, "path")
	if err := os.Mkdir(folder, 0o700); err != nil {
		return err
	}
	if err := os.Symlink(script, filepath.Join(folder, "land-branches")); err != nil {
		return err
	}
	return os.Setenv("PATH", folder+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// makeProjectsDir makes configDir and in it the folder of Claude Code's
// transcripts, empty.
func makeProjectsDir(configDir string) error {
	if err := os.Mkdir(configDir, 0o700); err != nil {
		return err
	}
	return os.Mkdir(filepath.Join(configDir, "projects"), 0o700)
}

func removeBinaryDir(dir string) {
	_ = os.RemoveAll(dir) //nolint:errcheck // the tests are over, only the built binary is left (agreed cleanup-failure-dropped)
}

// closingIdle runs the tests and then closes their idle HTTP connections,
// whose goroutines goleak would report.
type closingIdle struct{ m *testing.M }

func (c closingIdle) Run() int {
	code := c.m.Run()
	http.DefaultClient.CloseIdleConnections()
	return code
}

// kill ends a started binary.
func kill(cmd *exec.Cmd) {
	_ = cmd.Process.Kill() //nolint:errcheck // the process may have exited already (agreed cleanup-failure-dropped)
}

// wait releases a killed binary, once nothing reads its pipes any more.
func wait(cmd *exec.Cmd) {
	_ = cmd.Wait() //nolint:errcheck // a killed process always reports an error (agreed cleanup-failure-dropped)
}

var startUpLine = regexp.MustCompile(`^docket on (http://[0-9.]+:[1-9]\d*)/\n$`)

// startListening starts cmd, which is to listen, and returns the base URL from
// the start-up line it prints first. The binary is killed when the test ends.
func startListening(t *testing.T, cmd *exec.Cmd) string {
	t.Helper()
	stderr, err := cmd.StderrPipe()
	require.NoError(t, err, "expected a pipe for the binary's stderr")
	require.NoError(t, cmd.Start(), "expected the binary to start")
	// One place for the one send, so it does not block when nobody receives.
	first := make(chan string, 1)
	var reading sync.WaitGroup
	reading.Go(func() {
		out := bufio.NewReader(stderr)
		line, err := out.ReadString('\n')
		if strings.HasPrefix(line, "docket built its state files again") {
			line, err = out.ReadString('\n')
		}
		if err != nil && !errors.Is(err, io.EOF) {
			t.Errorf("expected to read the binary's first line: %v", err)
		}
		first <- line
		if _, err := io.Copy(io.Discard, out); err != nil {
			t.Errorf("expected to read the rest of the binary's stderr: %v", err)
		}
	})
	t.Cleanup(func() {
		kill(cmd)
		reading.Wait()
		wait(cmd)
	})
	select {
	case line := <-first:
		m := startUpLine.FindStringSubmatch(line)
		require.NotNil(t, m, "expected a start-up line first, the binary printed %q", line)
		return m[1]
	case <-time.After(30 * time.Second):
		require.FailNow(t, "expected a start-up line within 30s")
		return ""
	}
}

// requireExit requires err to be a run that ended with the exit status code.
func requireExit(t *testing.T, code int, err error) {
	t.Helper()
	var exit *exec.ExitError
	require.ErrorAs(t, err, &exit, "expected exit status %d", code)
	require.Equal(t, code, exit.ExitCode(), "expected exit status %d, got %v", code, err)
}

// exitStatus is the exit status of a run that returned err; it requires that
// the binary ran.
func exitStatus(t *testing.T, err error) int {
	t.Helper()
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		return exit.ExitCode()
	}
	require.NoError(t, err, "expected the binary to run")
	return 0
}

func TestDocket_refuses_to_start_on_a_log_line_it_cannot_read(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	bin := docketBinary
	logFile := filepath.Join(dir, "log.jsonl")
	good := `{"seq":1,"at":"2026-12-17T10:00:00Z","session":"s1","action":"batch.claimed","data":{"batch":"b1"}}`
	require.NoError(t, os.WriteFile(logFile, []byte(good+"\nnot json\n"), 0o600), "expected to write the log")
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "-port", "0", "-log", logFile, "-sessions", t.TempDir(), "-workspace", t.TempDir())
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	err := cmd.Run()

	requireExit(t, 1, err)
	require.Contains(t, stderr.String(), "cannot read log line 2:", "expected stderr to name line 2")
}

func TestDocket_without_a_log_flag_keeps_its_log_under_the_state_directory(t *testing.T) {
	t.Parallel()
	bin := docketBinary
	stateHome := t.TempDir()
	home := t.TempDir()
	tests := []struct {
		name string
		env  []string
		want string
	}{
		{
			name: "XDG_STATE_HOME set",
			env:  []string{"XDG_STATE_HOME=" + stateHome, "HOME=" + home},
			want: filepath.Join(stateHome, "docket", "log.jsonl"),
		},
		{
			name: "XDG_STATE_HOME unset",
			env:  []string{"HOME=" + home},
			want: filepath.Join(home, ".local", "state", "docket", "log.jsonl"),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, bin, testsetup.DocketArgs(t, "-port", "0")...)
			cmd.Env = tt.env
			startListening(t, cmd)

			created := func() bool {
				_, err := os.Stat(tt.want)
				return err == nil
			}

			require.Eventually(t, created, 5*time.Second, 20*time.Millisecond, "expected the binary to create %s", tt.want)
		})
	}
}

func TestDocket_exits_2_for_a_usage_error_and_1_for_an_address_it_cannot_listen_on(t *testing.T) {
	t.Parallel()
	bin := docketBinary
	logFile := filepath.Join(t.TempDir(), "log.jsonl")
	tests := []struct {
		name     string
		args     []string
		wantExit int
		wantErr  string
		matches  func(got, want string) bool
	}{
		{
			name:     "a listen flag with a port",
			args:     []string{"-listen", "127.0.0.1:5000", "-log", logFile, "-sessions", t.TempDir(), "-workspace", t.TempDir()},
			wantExit: 2,
			wantErr:  "-listen takes a host without a port: 127.0.0.1:5000\n",
			matches:  func(got, want string) bool { return got == want },
		},
		{
			name:     "an address the machine does not have",
			args:     []string{"-listen", "203.0.113.9", "-log", logFile, "-sessions", t.TempDir(), "-workspace", t.TempDir()},
			wantExit: 1,
			wantErr:  "cannot listen on 203.0.113.9:4747: ",
			matches: func(got, want string) bool {
				reason, found := strings.CutPrefix(got, want)
				return found && strings.Contains(reason, syscall.EADDRNOTAVAIL.Error())
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, bin, tt.args...)
			var stderr bytes.Buffer
			cmd.Stderr = &stderr

			err := cmd.Run()

			requireExit(t, tt.wantExit, err)
			require.True(t, tt.matches(stderr.String(), tt.wantErr), "expected stderr to match %q, got %q", tt.wantErr, stderr.String())
		})
	}
}

func TestDocket_exits_for_a_flag_the_story_does_not_name_as_Go_flag_does(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		args     []string
		wantExit int
		wantErr  string
	}{
		{
			name:     "help prints the usage and succeeds",
			args:     []string{"-h"},
			wantExit: 0,
			wantErr: "Usage of docket:\n" +
				"  -direnv string\n" +
				"    \tdirenv program that loads the environment of a started session's project (default \"direnv\")\n" +
				"  -host value\n" +
				"    \textra host name to accept as Host and to notify at, without a port; -tailnet covers docket's own .ts.net name; may be repeated\n" +
				"  -listen value\n" +
				"    \thost to listen on instead of the default 127.0.0.1, without a port; may be repeated\n" +
				"  -log string\n" +
				"    \tsession log file (default \"/state/docket/log.jsonl\")\n" +
				"  -no-merge\n" +
				"    \tland and push none of the branches that wait\n" +
				"  -port int\n" +
				"    \tport to listen on (default 4747)\n" +
				"  -rex string\n" +
				"    \trex program that opens the tab of a started session (default \"rex\")\n" +
				"  -sessions string\n" +
				"    \tfolder of Claude Code session files (default \"/home/nobody/.claude/sessions\")\n" +
				"  -tailnet\n" +
				"    \talso listen on the Tailscale addresses\n" +
				"  -workspace string\n" +
				"    \tfolder of the projects a session can be started in (default \"/home/nobody/workspace\")\n",
		},
		{
			name:     "an unknown flag",
			args:     []string{"-nope"},
			wantExit: 2,
			wantErr:  "flag provided but not defined: -nope\n",
		},
		{
			name:     "a port that is not a number",
			args:     []string{"-port", "abc"},
			wantExit: 2,
			wantErr:  "invalid value \"abc\" for flag -port: parse error\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, docketBinary, tt.args...)
			cmd.Env = []string{"XDG_STATE_HOME=/state", "HOME=/home/nobody"}
			var stderr bytes.Buffer
			cmd.Stderr = &stderr

			err := cmd.Run()

			require.Equal(t, tt.wantExit, exitStatus(t, err), "expected this exit status")
			require.Equal(t, tt.wantErr, stderr.String(), "expected this stderr")
		})
	}
}

// standInRex links the stand-in rex into a directory of its own.
func standInRex(t *testing.T) (dir, rex string) {
	t.Helper()
	dir = t.TempDir()
	return dir, testsetup.LinkStandInRex(t, dir)
}

// startDocket starts the binary on a port the system picks with the log at
// logFile and returns its base URL once GET /api/snapshot is served.
func startDocket(t *testing.T, logFile string) string {
	t.Helper()
	return startDocketWithEnv(t, nil, logFile)
}

// startDocketWithEnv is startDocket with env as the binary's whole environment;
// nil inherits the test's. Its -sessions, -workspace and -rex are those of
// testsetup.DocketArgs.
func startDocketWithEnv(t *testing.T, env []string, logFile string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, docketBinary, testsetup.DocketArgs(t, "-listen", "127.0.0.1", "-port", "0", "-log", logFile)...)
	cmd.Env = env
	base := startListening(t, cmd)
	served := func() bool {
		res, err := http.Get(base + "/api/snapshot")
		if err != nil {
			return false
		}
		defer func() { _ = res.Body.Close() }()
		return res.StatusCode == http.StatusOK
	}
	require.Eventually(t, served, 5*time.Second, 20*time.Millisecond, "expected the binary to serve GET /api/snapshot")
	return base
}

func TestDocket_counts_a_request_it_served_under_its_route_pattern_at_metrics(t *testing.T) {
	t.Parallel()
	base := startDocket(t, filepath.Join(t.TempDir(), "log.jsonl"))

	res, err := http.Get(base + "/metrics")
	require.NoError(t, err, "expected GET /metrics to be served")
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	require.NoError(t, err, "expected to read the answer of GET /metrics")

	want := `docket_http_request_seconds_count{route="GET /api/snapshot",code="200"} 1`
	require.Contains(t, string(body), want+"\n", "expected GET /metrics to hold %q, got status %d", want, res.StatusCode)
}

// Withdraw, through the binary over HTTP. The other withdraw cases are in
// internal/server, internal/thread and internal/things.

const (
	askC1 = `{"id":"c1","question":"Which port?","options":["8080","9090"],"recommendation":"Use 8080","why":"It is free on every machine.","details":[{"title":"Today","body":"We log everything at info."}]}`
	askC2 = `{"id":"c2","question":"Which host?","options":["8080","9090"],"recommendation":"Use 8080","why":"It is free on every machine.","details":[{"title":"Today","body":"We log everything at info."}]}`
	askC3 = `{"id":"c3","question":"Which disk?","options":["8080","9090"],"recommendation":"Use 8080","why":"It is free on every machine.","details":[{"title":"Today","body":"We log everything at info."}]}`
)

func postedLine(seq int, session, asks string) string {
	return fmt.Sprintf(`{"seq":%d,"at":"2026-12-17T10:00:00Z","session":%q,"action":"asks.posted","data":{"project":"/work/shop","source":"story-1","briefing":"the server story","asks":[%s]}}`, seq, session, asks) + "\n"
}

func writeLog(t *testing.T, lines ...string) string {
	t.Helper()
	logFile := filepath.Join(t.TempDir(), "log.jsonl")
	require.NoError(t, os.WriteFile(logFile, []byte(strings.Join(lines, "")), 0o600), "expected to write the log")
	return logFile
}

type cardState struct {
	ID, Status, Answer string
}

// cardStates is every card of the board, sent and withdrawn included, in the
// board's order: the changes since seq 0.
func cardStates(t *testing.T, base string) []cardState {
	t.Helper()
	res, err := http.Get(base + "/api/snapshot?since=0")
	require.NoError(t, err, "expected GET /api/snapshot?since=0 to be served")
	defer func() { _ = res.Body.Close() }()
	var b struct {
		Sessions []struct {
			Cards []struct {
				ID     string `json:"id"`
				Status string `json:"status"`
				Answer string `json:"answer"`
			} `json:"cards"`
		} `json:"sessions"`
	}
	require.NoError(t, json.UnmarshalRead(res.Body, &b), "expected a JSON board")
	var got []cardState
	for _, s := range b.Sessions {
		for _, c := range s.Cards {
			got = append(got, cardState{c.ID, c.Status, c.Answer})
		}
	}
	return got
}

func postWithdraw(t *testing.T, base, session, cards string) (int, string) {
	t.Helper()
	res, err := http.Post(base+"/api/sessions/"+session+"/withdraw", "application/json", strings.NewReader(`{"cards":`+cards+`}`))
	require.NoError(t, err, "expected the withdrawal to be answered")
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	require.NoError(t, err, "expected to read the answer to the withdrawal")
	return res.StatusCode, string(body)
}

// readLogLines is the log's lines as written.
func readLogLines(t *testing.T, logFile string) []string {
	t.Helper()
	raw, err := os.ReadFile(logFile)
	require.NoError(t, err, "expected to read the log")
	return strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
}

func TestDocket_a_session_withdraws_its_own_card_and_the_board_shows_it_withdrawn(t *testing.T) {
	t.Parallel()
	logFile := writeLog(t, postedLine(1, "s1", askC1+","+askC2))
	base := startDocket(t, logFile)

	status, body := postWithdraw(t, base, "s1", `["c1"]`)

	require.Equal(t, 200, status, "expected 200 with the withdrawn c1, got %q", body)
	wantBody := `{"withdrawn":["c1"]}`
	require.Equal(t, wantBody, strings.TrimSpace(body), "expected 200 with the withdrawn c1")
	wantCards := []cardState{{"c1", "withdrawn", ""}, {"c2", "open", ""}}
	require.Equal(t, wantCards, cardStates(t, base), "expected c1 withdrawn and c2 open")
	lines := readLogLines(t, logFile)
	require.Len(t, lines, 2, "expected one line added by the withdrawal")
	var last struct {
		Seq     int                 `json:"seq"`
		Session string              `json:"session"`
		Action  string              `json:"action"`
		Data    map[string][]string `json:"data"`
	}
	require.NoError(t, json.Unmarshal([]byte(lines[1]), &last, logjson.Reading), "expected a JSON line, got %q", lines[1])
	require.Equal(t, "2 s1 cards.withdrawn [c1]", fmt.Sprint(last.Seq, " ", last.Session, " ", last.Action, " ", last.Data["cards"]), "expected this logged line")
}

func TestDocket_a_session_cannot_withdraw_another_sessions_card_and_nothing_changes(t *testing.T) {
	t.Parallel()
	logFile := writeLog(t, postedLine(1, "s1", askC1), postedLine(2, "s2", askC3))
	base := startDocket(t, logFile)
	linesBefore := readLogLines(t, logFile)

	status, body := postWithdraw(t, base, "s1", `["c1","c3"]`)

	require.Equal(t, 409, status, "expected 409 naming c3 as another session's, got %q", body)
	require.Contains(t, body, "thread c3 was posted by another session", "expected 409 naming c3 as another session's")
	wantCards := []cardState{{"c1", "open", ""}, {"c3", "open", ""}}
	require.Equal(t, wantCards, cardStates(t, base), "expected both cards still open")
	require.Equal(t, linesBefore, readLogLines(t, logFile), "expected no line appended")
}

func TestDocket_starts_on_a_log_holding_lines_from_before_withdrawal_and_a_withdrawal(t *testing.T) {
	t.Parallel()
	logFile := writeLog(t,
		postedLine(1, "s1", askC1+","+askC2),
		`{"seq":2,"at":"2026-12-17T10:00:01Z","session":"p1","action":"card.answered","data":{"card":"c1","answer":"8080"}}`+"\n",
		`{"seq":3,"at":"2026-12-17T10:00:02Z","session":"s1","action":"cards.withdrawn","data":{"cards":["c2"]}}`+"\n",
	)

	base := startDocket(t, logFile)

	wantCards := []cardState{{"c1", "answered", "8080"}, {"c2", "withdrawn", ""}}
	require.Equal(t, wantCards, cardStates(t, base), "expected c1 answered and c2 withdrawn")
}
