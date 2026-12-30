// A handed-in branch that does not land, given back to its session through the
// server, with a stand-in land-branches. The texts and the order of the steps are
// tested in internal/merge.

package server_test

import (
	"maps"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// fontsSays is a run that prints line for fonts and ends with status 1, and
// lands every other branch.
func fontsSays(line string) string {
	return `
if [ "$branch" = fonts ]; then echo '` + line + `'; exit 1; fi
printf '{"outcome":"landed","branch":"%s","commit":"1a2b3c4d5e6f","tests":1}\n' "$branch"`
}

// returnedData is the data of the latest merge.returned line, and its session.
func (e *env) returnedData() (string, map[string]any) {
	e.t.Helper()
	var session string
	var data map[string]any
	for _, line := range e.logged() {
		if line.Action == "merge.returned" {
			session, data = line.Session, decodeMap(e.t, string(line.Data))
		}
	}
	return session, data
}

// Each row is handed in before docket lands, so that fonts can be removed before
// its turn.
func TestServer_a_branch_that_did_not_land_goes_back_to_its_session(t *testing.T) {
	t.Parallel()
	const onto = "9f8e7d6c5b4a39281706f5e4d3c2b1a098765432"
	const conflict = "fonts did not land: it conflicts with main at 9f8e7d6c in a.txt, docs/b.txt. Rebase it on main, solve the conflict and call the merge tool again."
	const failed = "fonts did not land: script/test failed with it on top of 9f8e7d6c. The log is /c/logs/1.log. Fix it and call the merge tool again. If your change is not the cause, find out why the test fails and whether it can be rewritten to pass every time without losing what it was meant to prove. If it can, do that in a commit of its own on this branch. If you find no reasonable way, ask the owner, with what you found and the solutions you see."
	for _, tc := range []struct {
		name, says string
		// before runs ahead of the landing.
		before func(t *testing.T, repo handedRepository)
		text   string
		data   map[string]any
		// again is the git command ahead of the second hand-in, and runs how many
		// runs land-branches has had after it.
		again []string
		runs  int
	}{
		{name: "one in conflict", says: `{"outcome":"conflict","branch":"fonts","onto":"` + onto + `","files":["a.txt","docs/b.txt"],"tests":0}`,
			before: func(*testing.T, handedRepository) {}, text: conflict,
			data: map[string]any{"outcome": "conflict", "onto": onto, "files": []any{"a.txt", "docs/b.txt"}, "tests": 0.0}, again: []string{"branch", "--list"}, runs: 3},
		{name: "one whose checks failed", says: `{"outcome":"failed","branch":"fonts","onto":"` + onto + `","log":"/c/logs/1.log","tests":1}`,
			before: func(*testing.T, handedRepository) {}, text: failed,
			data: map[string]any{"outcome": "failed", "onto": onto, "log": "/c/logs/1.log", "tests": 1.0}, again: []string{"branch", "--list"}, runs: 3},
		{name: "one that is gone", says: "",
			before: func(t *testing.T, repo handedRepository) {
				t.Helper()
				gitIn(t, repo.main, "worktree", "remove", repo.worktree)
				gitIn(t, repo.main, "branch", "-q", "-D", "fonts")
			},
			text: "fonts did not land: the branch is gone and its changes are not on main.",
			data: map[string]any{"outcome": "gone"}, again: []string{"branch", "fonts", "main"}, runs: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			repo, standIn := newHandedRepository(t), standInLandBranches(t)
			gitIn(t, repo.main, "branch", "cart")
			standIn.Behaves(t, fontsSays(tc.says))
			stderr := &syncBuffer{}
			e := startRex(t, lands(standIn), func(s *rexSetup) { s.stderr = stderr })
			e.given(handIn("s1:1", "s1", repo.main, "fonts"), handIn("s2:1", "s2", repo.main, "cart"))
			tc.before(t, repo)

			e.docket.Watch(t.Context())
			e.awaitLines("merge.finished", 1)

			e.requireJSON(`{"batch":"b1","text":"`+tc.text+`"}`, e.claim("s1"), 200)
			session, data := e.returnedData()
			require.Equal(t, "s1", session, "expected the line to be s1's")
			want := map[string]any{"project": repo.main, "branch": "fonts", "batch": "b1", "text": tc.text}
			maps.Copy(want, tc.data)
			require.Equal(t, want, data, "expected what the outcome holds")
			require.Empty(t, stderr.String(), "expected nothing on stderr")

			gitIn(t, repo.main, tc.again...)
			e.given(handIn("s1:2", "s1", repo.main, "fonts"))

			awaitCalls(t, standIn, tc.runs)
		})
	}
}

func TestServer_says_on_stderr_what_an_ended_session_was_not_told_and_keeps_it_for_it(t *testing.T) {
	t.Parallel()
	repo, standIn := newHandedRepository(t), standInLandBranches(t)
	standIn.Behaves(t, fontsSays(`{"outcome":"failed","branch":"fonts","onto":"c0ffee","log":"/c/1.log","tests":1}`))
	stderr := &syncBuffer{}
	e := startRex(t, lands(standIn), func(s *rexSetup) { s.stderr = stderr })
	e.given(handIn("s1:1", "s1", repo.main, "fonts"))
	e.ends("s1")

	e.docket.Watch(t.Context())
	e.awaitLines("merge.returned", 1)

	const text = "fonts did not land: script/test failed with it on top of c0ffee. The log is /c/1.log."
	require.Eventually(t, func() bool {
		return strings.HasPrefix(stderr.String(), "fonts of "+repo.main+" did not land and its session has ended: "+text)
	}, 10*time.Second, 10*time.Millisecond, "expected the text on stderr, got %q", stderr)
	got := e.claim("s1")
	require.Equal(t, 200, got.status, "expected the text to wait for s1, got %s", got.body)
	require.Contains(t, got.body, text, "expected the text to wait for s1")
}

func TestServer_a_branch_whose_repository_is_gone_is_said_on_stderr_and_waits(t *testing.T) {
	t.Parallel()
	repo, standIn := newHandedRepository(t), standInLandBranches(t)
	stderr := &syncBuffer{}
	e := startRex(t, lands(standIn), func(s *rexSetup) { s.stderr = stderr })
	e.given(handIn("s1:1", "s1", repo.main, "fonts"))
	require.NoError(t, os.RemoveAll(repo.main), "setup: remove the repository")

	e.docket.Watch(t.Context())

	said := "cannot land fonts of " + repo.main + ": chdir " + repo.main + ": no such file or directory\n"
	require.Eventually(t, func() bool { return stderr.String() == said }, 10*time.Second, 10*time.Millisecond,
		"expected the reason said, got %q", stderr)
	require.Empty(t, standIn.Calls(t), "expected land-branches not run")
}
