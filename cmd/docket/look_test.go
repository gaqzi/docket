package main

// That docket is given Claude Code's transcripts, run through run with a
// stand-in bd. What it logs of them is tested in internal/server.

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/testsetup"
)

func TestRun_logs_the_cost_of_a_closed_bead_from_the_transcripts_in_CLAUDE_CONFIG_DIR(t *testing.T) {
	bin, config, project, sessions := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
	testsetup.WriteScript(t, filepath.Join(bin, "bd"), "#!/bin/sh\nif [ \"$1\" = list ]; then exec cat .list.json; fi\necho al\n")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("CLAUDE_CONFIG_DIR", config)
	write := func(path, content string) {
		t.Helper()
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700), "setup: make the folder of %s", path)
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600), "setup: write %s", path)
	}
	write(filepath.Join(project, ".list.json"), `[{"id":"al-1","title":"Count","issue_type":"task","status":"closed","closed_at":"2026-12-20T10:00:00Z"}]`)
	write(filepath.Join(sessions, "1.json"), `{"pid":`+strconv.Itoa(os.Getpid())+`,"sessionId":"s1","cwd":"`+project+`"}`)
	write(filepath.Join(project, ".dispatch", "run1", "work-status", "u1"), "version: 1\nunit: u1\nproject: "+project+
		"\ntitle: A unit\nstanding: working\nsession: s1\nsession pid: "+strconv.Itoa(os.Getpid())+"\n")
	folder := regexp.MustCompile(`[^a-zA-Z0-9]`).ReplaceAllString(project+"/.claude/worktrees/al-1", "-")
	write(filepath.Join(config, "projects", folder, "s.jsonl"), `{"type":"user","timestamp":"2026-12-20T09:00:00Z"}`+"\n")
	logFile := filepath.Join(t.TempDir(), "log.jsonl")

	startOnLog(t, logFile, "-sessions", sessions)

	var last testsetup.LastSeen
	require.Eventually(t, func() bool {
		raw, err := os.ReadFile(logFile)
		last.Set("%s (%v)", raw, err)
		return regexp.MustCompile(`"action":"bead\.cost","data":\{[^\n]*"bead":"al-1"`).Match(raw)
	}, 5*time.Second, 20*time.Millisecond, "expected a bead.cost line for al-1, last got %v", &last)
}
