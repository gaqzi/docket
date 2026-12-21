package main_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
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
	cmd := exec.CommandContext(ctx, bin, "-port", "0", "-log", logFile)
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
				"    \textra host name to accept as Host, without a port; may be repeated\n" +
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
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, docketBinary, "-listen", "127.0.0.1", "-port", fmt.Sprint(port), "-log", logFile)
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
