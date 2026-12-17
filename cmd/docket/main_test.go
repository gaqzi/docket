package main_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDocket_refuses_to_start_on_a_log_line_it_cannot_read(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "docket")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("expected the binary to build: %v\n%s", err, out)
	}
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
	bin := filepath.Join(t.TempDir(), "docket")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("expected the binary to build: %v\n%s", err, out)
	}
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
