package main_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// docketBinary is the path of the docket binary, built once for the whole run.
var docketBinary string

func TestMain(m *testing.M) {
	os.Exit(runWithBinary(m))
}

func runWithBinary(m *testing.M) int {
	dir, err := os.MkdirTemp("", "docket-bin-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "expected a directory for the binary:", err)
		return 1
	}
	defer os.RemoveAll(dir)
	docketBinary = filepath.Join(dir, "docket")
	if out, err := exec.Command("go", "build", "-o", docketBinary, ".").CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "expected the binary to build: %v\n%s", err, out)
		return 1
	}
	return m.Run()
}

func TestDocket_refuses_to_start_on_a_log_line_it_cannot_read(t *testing.T) {
	dir := t.TempDir()
	bin := docketBinary
	logFile := filepath.Join(dir, "log.jsonl")
	good := `{"seq":1,"at":"2026-12-17T10:00:00Z","session":"s1","action":"batch.claimed","data":{"batch":"b1"}}`
	if err := os.WriteFile(logFile, []byte(good+"\nnot json\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "-port", "0", "-log", logFile, "-sessions", t.TempDir())
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	err := cmd.Run()

	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 1 {
		t.Fatalf("expected exit status 1, got %v", err)
	}
	if !strings.Contains(stderr.String(), "cannot read log line 2:") {
		t.Fatalf("expected stderr to name line 2, got %q", stderr.String())
	}
}

func TestDocket_without_a_log_flag_keeps_its_log_under_the_state_directory(t *testing.T) {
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
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, bin, "-port", "0")
			cmd.Env = tt.env
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				_ = cmd.Process.Kill()
				_ = cmd.Wait()
			})

			created := func() bool {
				_, err := os.Stat(tt.want)
				return err == nil
			}

			if !waitFor(created, 5*time.Second) {
				t.Fatalf("expected the binary to create %s", tt.want)
			}
		})
	}
}

func TestDocket_exits_2_for_a_usage_error_and_1_for_an_address_it_cannot_listen_on(t *testing.T) {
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
			args:     []string{"-listen", "127.0.0.1:5000", "-log", logFile},
			wantExit: 2,
			wantErr:  "-listen takes a host without a port: 127.0.0.1:5000\n",
			matches:  func(got, want string) bool { return got == want },
		},
		{
			name:     "an address the machine does not have",
			args:     []string{"-listen", "203.0.113.9", "-log", logFile},
			wantExit: 1,
			wantErr:  "cannot listen on 203.0.113.9:4747: ",
			matches:  strings.Contains,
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

			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != tt.wantExit {
				t.Fatalf("expected exit status %d, got %v", tt.wantExit, err)
			}
			if !tt.matches(stderr.String(), tt.wantErr) {
				t.Fatalf("expected stderr to match %q, got %q", tt.wantErr, stderr.String())
			}
		})
	}
}

func TestDocket_exits_for_a_flag_the_story_does_not_name_as_Go_flag_does(t *testing.T) {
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
				"  -host value\n" +
				"    \textra host name to accept as Host and to notify at, without a port; -tailnet covers docket's own .ts.net name; may be repeated\n" +
				"  -listen value\n" +
				"    \thost to listen on instead of the default 127.0.0.1, without a port; may be repeated\n" +
				"  -log string\n" +
				"    \tsession log file (default \"/state/docket/log.jsonl\")\n" +
				"  -port int\n" +
				"    \tport to listen on (default 4747)\n" +
				"  -sessions string\n" +
				"    \tfolder of Claude Code session files (default \"/home/nobody/.claude/sessions\")\n" +
				"  -tailnet\n" +
				"    \talso listen on the Tailscale addresses\n",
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

			var exit *exec.ExitError
			gotExit := 0
			if errors.As(err, &exit) {
				gotExit = exit.ExitCode()
			} else if err != nil {
				t.Fatalf("expected the binary to run, got %v", err)
			}
			if gotExit != tt.wantExit {
				t.Fatalf("expected exit status %d, got %d", tt.wantExit, gotExit)
			}
			if stderr.String() != tt.wantErr {
				t.Fatalf("expected stderr %q, got %q", tt.wantErr, stderr.String())
			}
		})
	}
}

func waitFor(ok func() bool, within time.Duration) bool {
	deadline := time.Now().Add(within)
	for time.Now().Before(deadline) {
		if ok() {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return ok()
}

// startDocket starts the binary on a free port with the log at logFile and
// returns its base URL once GET /api/board is served.
func startDocket(t *testing.T, logFile string) string {
	t.Helper()
	return startDocketWithEnv(t, nil, logFile)
}

// startDocketWithEnv is startDocket with env as the binary's whole environment;
// nil inherits the test's.
func startDocketWithEnv(t *testing.T, env []string, logFile string) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, docketBinary, "-listen", "127.0.0.1", "-port", fmt.Sprint(port), "-log", logFile, "-sessions", t.TempDir())
	cmd.Env = env
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	served := func() bool {
		res, err := http.Get(base + "/api/board")
		if err != nil {
			return false
		}
		res.Body.Close()
		return res.StatusCode == http.StatusOK
	}
	if !waitFor(served, 5*time.Second) {
		t.Fatal("expected the binary to serve GET /api/board")
	}
	return base
}

func TestDocket_counts_a_request_it_served_under_its_route_pattern_at_metrics(t *testing.T) {
	base := startDocket(t, filepath.Join(t.TempDir(), "log.jsonl"))

	res, err := http.Get(base + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}

	want := `docket_http_request_seconds_count{route="GET /api/board",code="200"} 1`
	if !strings.Contains(string(body), want+"\n") {
		t.Fatalf("expected GET /metrics to hold %q, got status %d\n%s", want, res.StatusCode, body)
	}
}

// Withdraw, through the binary over HTTP. The other withdraw cases are in
// internal/server and internal/board.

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
	if err := os.WriteFile(logFile, []byte(strings.Join(lines, "")), 0o600); err != nil {
		t.Fatal(err)
	}
	return logFile
}

type cardState struct {
	ID, Status, Answer string
}

// cardStates is every card of the board, sent and withdrawn included, in the
// board's order: the changes since seq 0.
func cardStates(t *testing.T, base string) []cardState {
	t.Helper()
	res, err := http.Get(base + "/api/board?since=0")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var b struct {
		Sessions []struct {
			Cards []struct {
				ID     string `json:"id"`
				Status string `json:"status"`
				Answer string `json:"answer"`
			} `json:"cards"`
		} `json:"sessions"`
	}
	if err := json.NewDecoder(res.Body).Decode(&b); err != nil {
		t.Fatal(err)
	}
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
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, string(body)
}

// readLogLines is the log's lines as written.
func readLogLines(t *testing.T, logFile string) []string {
	t.Helper()
	raw, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
}

func TestDocket_a_session_withdraws_its_own_card_and_the_board_shows_it_withdrawn(t *testing.T) {
	logFile := writeLog(t, postedLine(1, "s1", askC1+","+askC2))
	base := startDocket(t, logFile)

	status, body := postWithdraw(t, base, "s1", `["c1"]`)

	if status != 200 || strings.TrimSpace(body) != `{"withdrawn":["c1"]}` {
		t.Fatalf("expected 200 with the withdrawn c1, got %d %q", status, body)
	}
	wantCards := []cardState{{"c1", "withdrawn", ""}, {"c2", "open", ""}}
	if got := cardStates(t, base); !reflect.DeepEqual(wantCards, got) {
		t.Fatalf("expected c1 withdrawn and c2 open\nwant %+v\ngot  %+v", wantCards, got)
	}
	lines := readLogLines(t, logFile)
	if len(lines) != 2 {
		t.Fatalf("expected one line added by the withdrawal, got %d lines", len(lines))
	}
	var last struct {
		Seq     int                 `json:"seq"`
		Session string              `json:"session"`
		Action  string              `json:"action"`
		Data    map[string][]string `json:"data"`
	}
	if err := json.Unmarshal([]byte(lines[1]), &last); err != nil {
		t.Fatalf("expected a JSON line, got %q", lines[1])
	}
	want := "2 s1 cards.withdrawn [c1]"
	if got := fmt.Sprint(last.Seq, " ", last.Session, " ", last.Action, " ", last.Data["cards"]); got != want {
		t.Fatalf("expected the logged line %q, got %q", want, got)
	}
}

func TestDocket_a_session_cannot_withdraw_another_sessions_card_and_nothing_changes(t *testing.T) {
	logFile := writeLog(t, postedLine(1, "s1", askC1), postedLine(2, "s2", askC3))
	base := startDocket(t, logFile)
	linesBefore := readLogLines(t, logFile)

	status, body := postWithdraw(t, base, "s1", `["c1","c3"]`)

	if status != 409 || !strings.Contains(body, "card c3 was posted by another session") {
		t.Fatalf("expected 409 naming c3 as another session's, got %d %q", status, body)
	}
	wantCards := []cardState{{"c1", "open", ""}, {"c3", "open", ""}}
	if got := cardStates(t, base); !reflect.DeepEqual(wantCards, got) {
		t.Fatalf("expected both cards still open\nwant %+v\ngot  %+v", wantCards, got)
	}
	if got := readLogLines(t, logFile); !reflect.DeepEqual(linesBefore, got) {
		t.Fatalf("expected no line appended\nwant %q\ngot  %q", linesBefore, got)
	}
}

func TestDocket_starts_on_a_log_holding_lines_from_before_withdrawal_and_a_withdrawal(t *testing.T) {
	logFile := writeLog(t,
		postedLine(1, "s1", askC1+","+askC2),
		`{"seq":2,"at":"2026-12-17T10:00:01Z","session":"p1","action":"card.answered","data":{"card":"c1","answer":"8080"}}`+"\n",
		`{"seq":3,"at":"2026-12-17T10:00:02Z","session":"s1","action":"cards.withdrawn","data":{"cards":["c2"]}}`+"\n",
	)

	base := startDocket(t, logFile)

	wantCards := []cardState{{"c1", "answered", "8080"}, {"c2", "withdrawn", ""}}
	if got := cardStates(t, base); !reflect.DeepEqual(wantCards, got) {
		t.Fatalf("expected c1 answered and c2 withdrawn\nwant %+v\ngot  %+v", wantCards, got)
	}
}
