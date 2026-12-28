// Black-box budget: these are not new scenarios. A session is only ever started
// in a folder docket offers. The rule is internal/project's; each test here
// proves what the server hands it, which only a running server shows: the
// names the request for a start is checked against, the listing the scheduler
// checks a project's folder against, and why the workspace could not be listed,
// which a start and the list of projects reply and the backlog writes to
// stderr.

package server_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/server"
)

func TestServer_refuses_a_start_in_a_folder_outside_the_workspace_that_has_a_projects_name(t *testing.T) {
	t.Parallel()
	e := startRex(t)
	e.mkdir(filepath.Join(e.home, "elsewhere", "docket"))

	got := e.exec(startRequest("p1:1", "../elsewhere/docket", "auto", "fix it"))

	e.requireJSON(`{"error":"project must be a directory in ~/workspace/"}`, got, 400)
	require.Equal(t, [][]string(nil), e.rexCalls(), "expected no rex call")
	require.Equal(t, []logged(nil), e.logged(), "expected nothing logged")
}

// goneWorkspace gives the server a workspace folder that does not exist.
func goneWorkspace(s *rexSetup) { s.workspace = filepath.Join(s.home, "gone") }

func TestServer_replies_to_a_start_why_the_workspace_cannot_be_listed(t *testing.T) {
	t.Parallel()
	e := startRex(t, goneWorkspace)
	gone := filepath.Join(e.home, "gone")

	got := e.exec(startRequest("p1:1", "docket", "auto", "fix it"))

	require.Equal(t, "cannot list the projects in "+gone+": open "+gone+": no such file or directory", e.errorText(got, 400), "expected the start refused with why the workspace cannot be listed")
	require.Equal(t, [][]string(nil), e.rexCalls(), "expected no rex call")
	require.Equal(t, []logged(nil), e.logged(), "expected nothing logged")
}

func TestServer_replies_to_the_list_of_projects_why_the_workspace_cannot_be_listed(t *testing.T) {
	t.Parallel()
	e := startRex(t, goneWorkspace)
	gone := filepath.Join(e.home, "gone")

	got := e.do("GET", "/api/projects", "", "")

	require.Equal(t, "cannot list the projects in "+gone+": open "+gone+": no such file or directory", e.errorText(got, 500), "expected the list of projects refused with why the workspace cannot be listed")
}

func TestServer_writes_to_stderr_why_the_backlog_cannot_list_the_workspace(t *testing.T) {
	t.Parallel()
	stderr := &syncBuffer{}
	e := startRex(t, goneWorkspace, func(s *rexSetup) { s.stderr = stderr })
	gone := filepath.Join(e.home, "gone")

	got := e.do("GET", "/api/backlog", "", "")

	require.Equal(t, 200, got.status, "expected the backlog answered, got body %s", got.body)
	require.Equal(t, "cannot list the projects in "+gone+": open "+gone+": no such file or directory\n", stderr.String(), "expected why the workspace cannot be listed on stderr")
}

func TestScheduler_opens_no_tab_in_a_hidden_or_linked_folder_of_the_workspace(t *testing.T) {
	t.Parallel()
	// Runs enough for all three, so that none only waits for a slot.
	e := newScheduler(t, "linux", func(s *rexSetup) { s.opts = append(s.opts, server.WithMaxRuns(3)) })
	hidden := e.project(filepath.Join(e.workspace, ".hidden"), "hd")
	target, linked := filepath.Join(e.root, "elsewhere", "linked"), filepath.Join(e.workspace, "linked")
	e.mkdir(target)
	require.NoError(t, os.Symlink(target, linked), "setup: link %s", linked)
	e.project(linked, "ln")
	// Before alpha's bead in the queue.
	e.beads(hidden, epic("hd-e", "Hidden", 0))
	e.beads(linked, epic("ln-e", "Linked", 0))
	e.beads(e.alpha, phone)
	e.knowProjects("al", "hd", "ln")

	e.switchOn()
	e.awaitStarts(1)
	e.settle()
	e.settle()

	require.Equal(t, []opening{dispatched(e.alpha, "al-e")}, e.openings(), "expected a tab for the ordinary project's bead only")
}
