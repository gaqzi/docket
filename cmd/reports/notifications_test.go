package main_test

import (
	"path/filepath"
	"testing"
)

func TestReports_shows_the_line_that_holds_the_keys_with_its_keys_left_out(t *testing.T) {
	const at = "2026-01-02T03:04:05Z"
	const key = "c2VjcmV0LXNpZ25pbmcta2V5LW9mLWRvY2tldC0zMmI"
	logFile := filepath.Join(t.TempDir(), "log.jsonl")
	writeLog(t, logFile,
		logLine(1, at, "notifications.keys", `{"private":"`+key+`"}`),
		logLine(2, at, "report.filed", `{"id":"r1","text":"look","build":"abc123","attachments":[]}`))

	got := run(t, bareEnv(t.TempDir()), "--log", logFile)

	requireContains(t, "stdout", got.stdout, "notifications.keys s1 (keys left out)")
	requireOmits(t, "stdout", got.stdout, key[:16])
	requireOmits(t, "stderr", got.stderr, key[:16])
}
