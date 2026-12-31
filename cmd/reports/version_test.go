package main_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRun_prints_older_and_new_lines_before_a_report_as_they_stand(t *testing.T) {
	logFile := filepath.Join(t.TempDir(), "log.jsonl")
	writeLog(t, logFile,
		`{"seq":1,"at":"2026-12-20T11:00:01Z","session":"s1","action":"card.answered","data":{"format":"change","answer":"a","answer":"b"}}`,
		`{"v":2,"seq":2,"at":"2026-12-20T11:00:02Z","session":"s1","action":"card.answered","data":{"answer":"c"}}`,
		`{"seq":3,"at":"2026-12-20T11:09:51Z","session":"s1","action":"report.filed","data":{"id":"r0","id":"r1","text":"odd","build":"abc123"}}`)

	got := run(t, bareEnv(t.TempDir()), "--log", logFile)

	require.Equal(t, "r1 2026-12-20T11:09:51Z abc123 odd\npage commit: unknown\nconnection: not recorded\nactions before it:\n"+
		`  1 2026-12-20T11:00:01Z card.answered s1 {"format":"change","answer":"a","answer":"b"}`+"\n"+
		`  2 2026-12-20T11:00:02Z card.answered s1 {"answer":"c"}`+"\n", got.stdout, "expected the last id and the lines as in the log")
}

func TestRun_fails_on_a_line_of_an_unknown_version_and_names_it(t *testing.T) {
	logFile := filepath.Join(t.TempDir(), "log.jsonl")
	writeLog(t, logFile, `{"v":3,"seq":1,"at":"2026-12-20T11:00:01Z","session":"s1","action":"step","data":{}}`)

	got := run(t, bareEnv(t.TempDir()), "--log", logFile)

	require.NotEqual(t, 0, got.status, "expected it to fail")
	requireContains(t, "stderr", got.stderr, "line 1", "unknown version 3")
}
