// Landing through the binary: a handed-in branch lands with the real
// land-branches beside it, started without the marks of the dev shell, and one
// whose tests fail goes back to its session with neither main moved. A docket
// killed over a run tells of the landing without testing again, and two
// repositories take their turns. These are the black-box tests of the landing.
// The rules are tested in internal/merge, internal/landbranches and
// internal/server.
package main_test

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/logjson"
	"docket/internal/testsetup"
)

// shop is a repository with the branch fonts, checked out in a worktree and one
// commit ahead of main, and the folder that holds everything run on it.
type shop struct{ root, workspace, main, worktree string }

// seenByScript is what the shop's script/test notes of the dev shell's marks.
const seenByScript = "FLAKE_DEV_SHELL=unset DOCKET_DEV_SHELL_ENTERED=unset\n"

func newShop(t *testing.T) shop {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err, "setup: the temporary folder's real path")
	s := shop{root: root, workspace: filepath.Join(root, "workspace"), main: filepath.Join(root, "workspace", "shop"), worktree: filepath.Join(root, "shop-fonts")}
	require.NoError(t, os.MkdirAll(filepath.Join(s.main, "script"), 0o700), "setup: the folder of script/test")
	require.NoError(t, os.WriteFile(filepath.Join(root, "gitconfig"), []byte("[user]\n\tname = Shop\n\temail = shop@example.com\n[commit]\n\tgpgsign = false\n"), 0o600), "setup: the git config")
	s.git(t, root, "init", "-q", "-b", "main", s.main)
	script := "#!/bin/sh\necho \"FLAKE_DEV_SHELL=${FLAKE_DEV_SHELL-unset} DOCKET_DEV_SHELL_ENTERED=${DOCKET_DEV_SHELL_ENTERED-unset}\" >'" + filepath.Join(root, "seen") + "'\n"
	require.NoError(t, os.WriteFile(filepath.Join(s.main, "script", "test"), []byte(script), 0o700), "setup: script/test")
	s.git(t, s.main, "add", ".")
	s.git(t, s.main, "commit", "-q", "-m", "initial")
	s.git(t, s.main, "worktree", "add", "-q", "-b", "fonts", s.worktree)
	require.NoError(t, os.WriteFile(filepath.Join(s.worktree, "fonts.txt"), []byte("serif\n"), 0o600), "setup: the work of fonts")
	s.git(t, s.worktree, "add", ".")
	s.git(t, s.worktree, "commit", "-q", "-m", "fonts")
	return s
}

// addRemote gives the shop a bare remote that has main, and returns it.
func (s shop) addRemote(t *testing.T) string {
	t.Helper()
	remote := filepath.Join(s.root, "shop.git")
	s.git(t, s.root, "init", "-q", "--bare", "-b", "main", remote)
	s.git(t, s.main, "remote", "add", "origin", remote)
	s.git(t, s.main, "push", "-q", "-u", "origin", "main")
	return remote
}

// testFontsWith commits script on fonts as its script/test.
func (s shop) testFontsWith(t *testing.T, script string) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(s.worktree, "script", "test"), []byte(script), 0o700), "setup: the script/test of fonts")
	s.git(t, s.worktree, "commit", "-q", "-am", "change the tests")
}

// env is the environment of docket and git on the shop: no git configuration but
// the shop's, a cache folder of its own and the marks of docket's dev shell.
func (s shop) env() []string {
	return append(os.Environ(),
		"GIT_CONFIG_GLOBAL="+filepath.Join(s.root, "gitconfig"), "GIT_CONFIG_NOSYSTEM=1",
		"XDG_CACHE_HOME="+filepath.Join(s.root, "cache"),
		"FLAKE_DEV_SHELL=docket", "DOCKET_DEV_SHELL_ENTERED=1")
}

func (s shop) git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir, cmd.Env = dir, s.env()
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "setup: git %v, got: %s", args, out)
	return strings.TrimSuffix(string(out), "\n")
}

// tryClaim is the session's claim, for a wait, which asserts nothing: the status,
// 0 when docket did not answer, and the reply.
func tryClaim(ctx context.Context, base, session string) (int, string) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/api/sessions/"+session+"/claim", nil)
	if err != nil {
		return 0, err.Error()
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, err.Error()
	}
	defer func() { _ = res.Body.Close() }()
	got, err := io.ReadAll(res.Body)
	if err != nil {
		return 0, err.Error()
	}
	return res.StatusCode, string(got)
}

// handInFonts has the session hand in the shop's fonts from its worktree.
func handInFonts(t *testing.T, base, session string, s shop) {
	t.Helper()
	body, err := json.Marshal(map[string]string{"dir": s.worktree, "branch": "fonts"})
	require.NoError(t, err, "expected the hand-in to encode")
	got := post(t, base+"/api/sessions/"+session+"/merge", string(body), [2]string{"Docket-Change", session + ":1"})
	require.Equal(t, http.StatusOK, got.status, "expected the hand-in to be taken, got %s", got.body)
	require.JSONEq(t, `{}`, got.body, "expected an empty answer")
}

type mergeLine struct {
	Session string         `json:"session"`
	Action  string         `json:"action"`
	Data    map[string]any `json:"data"`
}

// mergeLines are the lines of the log that are about branches.
func mergeLines(t *testing.T, logFile string) []mergeLine {
	t.Helper()
	var lines []mergeLine
	for _, text := range readLogLines(t, logFile) {
		var l mergeLine
		require.NoError(t, json.Unmarshal([]byte(text), &l, logjson.Reading), "expected a JSON line, got %q", text)
		lines = appendIfMerge(lines, l)
	}
	return lines
}

// appendIfMerge appends l to lines when it is about a branch.
func appendIfMerge(lines []mergeLine, l mergeLine) []mergeLine {
	if strings.HasPrefix(l.Action, "merge.") {
		return append(lines, l)
	}
	return lines
}

func TestDocket_lands_a_branch_a_session_hands_in_and_tells_it(t *testing.T) {
	t.Parallel()
	s := newShop(t)
	base, logFile, _ := startLanding(t, s)
	got := post(t, base+"/api/sessions/start", `{"project":"shop","mode":"auto","prompt":"fonts"}`, [2]string{"Docket-Page", "p1"}, [2]string{"Docket-Change", "p1:1"})
	require.Equal(t, http.StatusOK, got.status, "setup: start a session, got %s", got.body)
	var started struct {
		Token string `json:"token"`
	}
	require.NoError(t, json.Unmarshal([]byte(got.body), &started), "setup: the started tab, got %q", got.body)
	got = post(t, base+"/api/sessions/claude-1/started", `{"tab":"`+started.Token+`"}`)
	require.Equal(t, http.StatusOK, got.status, "setup: link the session, got %s", got.body)
	commit := s.git(t, s.main, "rev-parse", "fonts")

	handInFonts(t, base, "claude-1", s)

	told := claimed(t, base, "claude-1")
	text := "fonts landed on main at " + commit[:8] + ". Finish what is left of the task, such as removing the branch and its worktree and closing its beads, then call the land tool."
	require.JSONEq(t, `{"batch":"b1","text":"`+text+`"}`, told, "expected the outcome, given as answers are")
	got = post(t, base+"/api/sessions/claude-1/claim", "")
	require.Equal(t, http.StatusNoContent, got.status, "expected nothing more to claim, got %s", got.body)
	require.Equal(t, commit, s.git(t, s.main, "rev-parse", "main"), "expected main to have fonts")
	seen, err := os.ReadFile(filepath.Join(s.root, "seen"))
	require.NoError(t, err, "expected script/test to have run")
	require.Equal(t, seenByScript, string(seen), "expected script/test started without the dev shell's marks")
	require.Equal(t, []mergeLine{
		{"claude-1", "merge.requested", map[string]any{"change": "claude-1:1", "format": "change", "project": s.main, "branch": "fonts", "commit": commit}},
		{"claude-1", "merge.landed", map[string]any{"project": s.main, "branch": "fonts", "commit": commit, "tests": 1.0}},
		{"claude-1", "merge.finished", map[string]any{"project": s.main, "branch": "fonts", "push": "none", "batch": "b1", "text": text}},
	}, mergeLines(t, logFile), "expected the three lines of the landing")
}

// startLanding starts a docket on the shop with land-branches beside it, and
// returns its address, its log and the process.
func startLanding(t *testing.T, s shop, flags ...string) (base, logFile string, docket *exec.Cmd) {
	t.Helper()
	bin := t.TempDir()
	require.NoError(t, os.Link(docketBinary, filepath.Join(bin, "docket")), "setup: docket in the folder")
	out, err := exec.CommandContext(t.Context(), "go", "build", "-o", filepath.Join(bin, "land-branches"), "docket/cmd/land-branches").CombinedOutput()
	require.NoError(t, err, "setup: build land-branches, got: %s", out)
	logFile = filepath.Join(s.root, "log.jsonl")
	cmd := exec.CommandContext(t.Context(), filepath.Join(bin, "docket"), testsetup.DocketArgs(t, "-listen", "127.0.0.1", "-port", "0", "-log", logFile, "-workspace", s.workspace)...)
	cmd.Args = append(cmd.Args, flags...)
	cmd.Env = s.env()
	return startListening(t, cmd), logFile, cmd
}

// claimed waits for the session to be told something, and returns it.
func claimed(t *testing.T, base, session string) string {
	t.Helper()
	var body string
	require.Eventually(t, func() bool {
		var status int
		status, body = tryClaim(t.Context(), base, session)
		return status == http.StatusOK
	}, 30*time.Second, 20*time.Millisecond, "expected the session to be told what came of its branch")
	return body
}

func TestDocket_gives_back_a_branch_whose_tests_fail_and_moves_neither_main(t *testing.T) {
	t.Parallel()
	s := newShop(t)
	remote := s.addRemote(t)
	s.testFontsWith(t, "#!/bin/sh\nexit 1\n")
	main := s.git(t, s.main, "rev-parse", "main")
	base, logFile, _ := startLanding(t, s)

	handInFonts(t, base, "claude-1", s)
	got := claimed(t, base, "claude-1")

	lines := mergeLines(t, logFile)
	require.Len(t, lines, 2, "expected the branch handed in and given back, got %v", lines)
	log, _ := lines[1].Data["log"].(string)
	require.FileExists(t, log, "expected the log of the failed tests")
	text := "fonts did not land: script/test failed with it on top of " + main[:8] + ". The log is " + log + ". Fix it and call the merge tool again. " +
		"If your change is not the cause, find out why the test fails and whether it can be rewritten to pass every time without losing what it was meant to prove. " +
		"If it can, do that in a commit of its own on this branch. If you find no reasonable way, ask the owner, with what you found and the solutions you see."
	require.JSONEq(t, `{"batch":"b1","text":"`+text+`"}`, got, "expected to be told why")
	require.Equal(t, mergeLine{"claude-1", "merge.returned", map[string]any{"project": s.main, "branch": "fonts", "outcome": "failed", "onto": main, "log": log, "tests": 1.0, "batch": "b1", "text": text}},
		lines[1], "expected the line that gives fonts back")
	require.Equal(t, main, s.git(t, s.main, "rev-parse", "main"), "expected main not moved")
	require.Equal(t, main, s.git(t, remote, "rev-parse", "main"), "expected the remote's main not moved")
}

// heldTests is a script/test that notes each run of it, and passes once the file
// go is there; the limit ends a test gone wrong.
func heldTests(root string) string {
	return "#!/bin/sh\necho run >>'" + filepath.Join(root, "runs") + "'\ni=0\nwhile [ ! -f '" + filepath.Join(root, "go") +
		"' ] && [ \"$i\" -lt 600 ]; do sleep 0.05; i=$((i+1)); done\n"
}

func TestDocket_killed_before_it_read_the_outcome_tells_the_session_without_testing_again(t *testing.T) {
	t.Parallel()
	s := newShop(t)
	s.testFontsWith(t, heldTests(s.root))
	commit := s.git(t, s.main, "rev-parse", "fonts")
	base, logFile, first := startLanding(t, s)
	handInFonts(t, base, "claude-1", s)
	runs := filepath.Join(s.root, "runs")
	require.Eventually(t, func() bool { _, err := os.Stat(runs); return err == nil }, 30*time.Second, 20*time.Millisecond,
		"expected script/test to be run")

	// Its land-branches goes on, and moves main with nobody to hear of it.
	kill(first)
	require.NoError(t, os.WriteFile(filepath.Join(s.root, "go"), nil, 0o600), "setup: let script/test pass")
	require.Eventually(t, func() bool { return s.git(t, s.main, "rev-parse", "main") == commit }, 30*time.Second, 20*time.Millisecond,
		"expected fonts to be on main")
	require.NotContains(t, strings.Join(readLogLines(t, logFile), "\n"), "merge.landed", "setup: expected no outcome logged")
	base, _, _ = startLanding(t, s)
	told := claimed(t, base, "claude-1")

	require.JSONEq(t, `{"batch":"b1","text":"fonts landed on main at `+commit[:8]+`. Finish what is left of the task, such as removing the branch and its worktree and closing its beads."}`,
		told, "expected to be told it landed")
	got := post(t, base+"/api/sessions/claude-1/claim", "")
	require.Equal(t, http.StatusNotFound, got.status, "expected nothing more to claim, got %s", got.body)
	ran, err := os.ReadFile(runs)
	require.NoError(t, err, "expected the runs noted")
	require.Equal(t, "run\n", string(ran), "expected script/test run before the kill alone")
}

func TestDocket_lands_the_branches_of_two_repositories_one_after_the_other_and_pushes_both(t *testing.T) {
	t.Parallel()
	first, second := newShop(t), newShop(t)
	events, release := filepath.Join(first.root, "events"), filepath.Join(first.root, "go")
	firstRemote, secondRemote := first.addRemote(t), second.addRemote(t)
	first.testFontsWith(t, notedTests(events, release, "first"))
	second.testFontsWith(t, notedTests(events, release, "second"))
	firstCommit, secondCommit := first.git(t, first.main, "rev-parse", "fonts"), second.git(t, second.main, "rev-parse", "fonts")
	base, logFile, _ := startLanding(t, first)

	handInFonts(t, base, "claude-1", first)
	handInFonts(t, base, "claude-2", second)
	require.NoError(t, os.WriteFile(release, nil, 0o600), "setup: let the tests pass")
	claimed(t, base, "claude-1")
	claimed(t, base, "claude-2")

	ran, err := os.ReadFile(events)
	require.NoError(t, err, "expected the runs of script/test noted")
	require.Equal(t, "start first\nend first\nstart second\nend second\n", string(ran), "expected one script/test at a time")
	require.Equal(t, []string{
		"claude-1 merge.requested " + first.main,
		"claude-2 merge.requested " + second.main,
		"claude-1 merge.landed " + first.main,
		"claude-1 merge.finished " + first.main,
		"claude-2 merge.landed " + second.main,
		"claude-2 merge.finished " + second.main,
	}, lineNames(mergeLines(t, logFile)), "expected both hand-ins, then one landing after the other")
	require.Equal(t, firstCommit, first.git(t, firstRemote, "rev-parse", "main"), "expected the first remote's main to have its branch")
	require.Equal(t, secondCommit, second.git(t, secondRemote, "rev-parse", "main"), "expected the second remote's main to have its branch")
}

// notedTests is a script/test that notes in events when it starts and ends as
// name, and passes once release is there. It takes a moment more, so that a run
// beside it would start before it ends. The limit ends a test gone wrong.
func notedTests(events, release, name string) string {
	return "#!/bin/sh\necho 'start " + name + "' >>'" + events + "'\ni=0\nwhile [ ! -f '" + release +
		"' ] && [ \"$i\" -lt 600 ]; do sleep 0.05; i=$((i+1)); done\nsleep 0.3\necho 'end " + name + "' >>'" + events + "'\n"
}

// lineNames says of each line whose it is, what happened, and in which project.
func lineNames(lines []mergeLine) []string {
	names := make([]string, len(lines))
	for i, l := range lines {
		names[i] = fmt.Sprint(l.Session, " ", l.Action, " ", l.Data["project"])
	}
	return names
}
