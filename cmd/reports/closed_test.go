// The black-box cases of the reports command over closed log files live here:
// the listing from every file there is, and the listing around each folder a
// crash leaves while a new file is started. Which files count as closed, and
// their order, is the unit test of ClosedFiles in internal/log, so this file
// stays small.

package main_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const closedName = "log-2026-03-10.jsonl"

func reportData(id, words string) string {
	return `{"id":"` + id + `","build":"abc123","text":"` + words + `","attachments":[]}`
}

// committedReportData is reportData in a format that names the page's commit;
// more is what else that format holds.
func committedReportData(id, words, pageCommit, more string) string {
	return strings.TrimSuffix(reportData(id, words), "}") + `,"pageCommit":"` + pageCommit + `",` + more + `}`
}

// requireStdout requires got to be a run that succeeded and printed the lines.
func requireStdout(t *testing.T, got result, lines ...string) {
	t.Helper()
	require.Equal(t, result{stdout: strings.Join(lines, "\n") + "\n"}, got, "expected this listing")
}

func TestReports_lists_the_reports_of_every_log_file_there_is(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	logFile := filepath.Join(dir, "log.jsonl")
	writeLog(t, filepath.Join(dir, closedName),
		logLine(1, "2026-03-10T09:00:01Z", "step.one", `{"n":1}`),
		logLine(2, "2026-03-10T09:00:02Z", "step.two", `{"n":2}`),
		logLine(3, "2026-03-10T09:00:03Z", "step.three", `{"n":3}`),
		logLine(4, "2026-03-10T09:00:04Z", "notifications.keys", `{"private":"c2VjcmV0LXNpZ25pbmcta2V5"}`),
		logLine(5, "2026-03-10T09:00:05Z", "report.filed", reportData("r2", "The total is off")),
		logLine(6, "2026-03-10T09:00:06Z", "step.six", `{"n":6}`),
		logLine(7, "2026-03-10T09:00:07Z", "report.filed", committedReportData("r3", "The list jumps", "def456", `"change":"p1:r3","format":"page-commit-change"`)),
	)
	writeLog(t, logFile,
		logLine(8, "2026-03-11T09:00:08Z", "log.opened", `{}`),
		logLine(9, "2026-03-11T09:00:09Z", "session.left", `{}`),
		logLine(10, "2026-03-11T09:00:10Z", "unit.left", `{"project":"/work/shop","unit":"dk-1"}`),
		logLine(11, "2026-03-11T09:00:11Z", "project.known", `{"dir":"/work/shop"}`),
		logLine(12, "2026-03-11T09:00:12Z", "report.reviewed", `{"id":"r2"}`),
		logLine(13, "2026-03-11T09:00:13Z", "report.filed", committedReportData("r4", "The tab is blank", "abc123", `"format":"page-commit"`)),
	)
	writeFile(t, filepath.Join(dir, "reports", "r2", "reviewed"), "dk-7\n")
	pagePath := filepath.Join(dir, "reports", "r3", "page.json")
	writeFile(t, pagePath, `{"connection":[{"page":"p1","at":1773133200000,"how":"navigate","served":"worker","answered":1773133201000,"entries":[]}]}`)
	env := bareEnv(t.TempDir())

	listed := run(t, env, "--log", logFile)
	all := run(t, env, "--log", logFile, "--all")
	done := run(t, env, "--log", logFile, "done", "r3", "dk-8")

	requireStdout(t, listed,
		"r3 2026-03-10T09:00:07Z abc123 The list jumps",
		"page commit: def456 (differs from the server's abc123)",
		"connection: no failed check in the last page load",
		"files:",
		"  "+pagePath,
		"actions before it:",
		`  2 2026-03-10T09:00:02Z step.two s1 {"n":2}`,
		`  3 2026-03-10T09:00:03Z step.three s1 {"n":3}`,
		"  4 2026-03-10T09:00:04Z notifications.keys s1 (keys left out)",
		"  5 2026-03-10T09:00:05Z report.filed s1 "+reportData("r2", "The total is off"),
		`  6 2026-03-10T09:00:06Z step.six s1 {"n":6}`,
		"r4 2026-03-11T09:00:13Z abc123 The tab is blank",
		"page commit: abc123 (same as the server's)",
		"connection: not recorded",
		"actions before it:",
		`  8 2026-03-11T09:00:08Z log.opened s1 {}`,
		`  9 2026-03-11T09:00:09Z session.left s1 {}`,
		`  10 2026-03-11T09:00:10Z unit.left s1 {"project":"/work/shop","unit":"dk-1"}`,
		`  11 2026-03-11T09:00:11Z project.known s1 {"dir":"/work/shop"}`,
		`  12 2026-03-11T09:00:12Z report.reviewed s1 {"id":"r2"}`,
	)
	requireStdout(t, all,
		"r2 2026-03-10T09:00:05Z dk-7 The total is off",
		"r3 2026-03-10T09:00:07Z unreviewed The list jumps",
		"r4 2026-03-11T09:00:13Z unreviewed The tab is blank",
	)
	require.Equal(t, result{}, done, "expected done on a report of a closed file to succeed")
	reviewed, err := os.ReadFile(filepath.Join(dir, "reports", "r3", "reviewed"))
	require.NoError(t, err, "expected r3's reviewed file")
	require.Equal(t, "dk-8\n", string(reviewed), "expected r3 to be marked reviewed")
}

// oldLog is the log before a new file is started, and newLog the new file that
// follows it.
var (
	oldLog = strings.Join([]string{
		logLine(1, "2026-03-10T09:00:01Z", "step.one", `{"n":1}`),
		logLine(2, "2026-03-10T09:00:02Z", "report.filed", reportData("r1", "The total is off")),
		logLine(3, "2026-03-10T09:00:03Z", "report.filed", reportData("r2", "The list jumps")),
	}, "\n") + "\n"
	newLog = logLine(4, "2026-03-11T09:00:04Z", "log.started", `{"closed":"`+closedName+`","seq":3,"report":"r2","apply":[],"repeats":[]}`) + "\n"
)

// postTheAsk leaves the folder of the log as a docket does that has started
// after a crash and written an ask to the new file.
func postTheAsk(t *testing.T, logFile string) {
	t.Helper()
	closed := filepath.Join(filepath.Dir(logFile), closedName)
	for _, path := range []string{logFile + ".new", closed, logFile} {
		require.NoError(t, os.RemoveAll(path), "setup: remove %s", path)
	}
	writeFile(t, closed, oldLog)
	writeFile(t, logFile, newLog+logLine(5, "2026-03-11T09:00:05Z", "asks.posted", `{}`)+"\n")
}

// A crash is shown by the folder it leaves.
func TestReports_lists_each_report_once_around_a_crash_while_a_new_file_was_started(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		crash func(t *testing.T, logFile, closed string)
	}{
		{"with the new file half written", func(t *testing.T, logFile, _ string) {
			t.Helper()
			writeFile(t, logFile, oldLog)
			writeFile(t, logFile+".new", newLog[:40])
		}},
		{"with the new file whole and FILE still the old one", func(t *testing.T, logFile, _ string) {
			t.Helper()
			writeFile(t, logFile, oldLog)
			writeFile(t, logFile+".new", newLog)
		}},
		{"with the old lines under both names", func(t *testing.T, logFile, closed string) {
			t.Helper()
			writeFile(t, logFile, oldLog)
			writeFile(t, logFile+".new", newLog)
			require.NoError(t, os.Link(logFile, closed), "setup: link the closed name")
		}},
		{"with the new file in place and the ask not written", func(t *testing.T, logFile, closed string) {
			t.Helper()
			writeFile(t, closed, oldLog)
			writeFile(t, logFile, newLog)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			logFile := filepath.Join(dir, "log.jsonl")
			tt.crash(t, logFile, filepath.Join(dir, closedName))
			env := bareEnv(t.TempDir())

			before := run(t, env, "--log", logFile, "--all")
			postTheAsk(t, logFile)
			after := run(t, env, "--log", logFile, "--all")

			want := result{stdout: "r1 2026-03-10T09:00:02Z unreviewed The total is off\n" +
				"r2 2026-03-10T09:00:03Z unreviewed The list jumps\n"}
			require.Equal(t, []result{want, want}, []result{before, after}, "expected each report once, before the ask and after it")
		})
	}
}
