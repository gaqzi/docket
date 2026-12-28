// What GET /api/backlog says about starting a session: the -workspace folder
// and, on each project a session can be started in, the name POST
// /api/sessions/start takes for it. The black-box test of a start from the
// backlog is e2e/backlog/start-on-beads.spec.ts, so these are only the rules of the
// reply.

package server_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/server"
)

// startBeadInWorkspace is startBead on a server whose -workspace is the folder
// b.project makes projects in, and whose home folder is home under the test's
// root.
func startBeadInWorkspace(t *testing.T, home string) *beadEnv {
	t.Helper()
	root := standInBdRoot(t)
	opts := []server.Option{server.WithWorkspace(filepath.Join(root, "projects")), server.WithHome(filepath.Join(root, home))}
	return serveBeadWith(t, root, "", nil, bdLimit, opts)
}

func workspaceBacklogOf(workspace string, projects ...string) string {
	return fmt.Sprintf(`{"workspace":%q,`, workspace) + backlogOf(projects...)[1:]
}

// startableProject is the reply's entry of a project with no beads in which a
// session can be started.
func startableProject(dir string) string {
	return fmt.Sprintf(`{"project":%q,"name":%q,"startAs":%q,"beads":[]}`, dir, filepath.Base(dir), filepath.Base(dir))
}

func TestBacklog_gives_the_workspace_folder_with_a_tilde_for_the_home_folder(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		home string
		want func(root string) string
	}{
		{"under the home folder", ".", func(string) string { return "~/projects" }},
		{"the home folder", "projects", func(string) string { return "~" }},
		{"outside the home folder", "home", func(root string) string { return root + "/projects" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			b := startBeadInWorkspace(t, tt.home)

			got := b.backlog()

			b.requireJSON(workspaceBacklogOf(tt.want(b.root)), got, 200)
		})
	}
}

func TestBacklog_names_the_start_of_only_a_directory_directly_in_the_workspace_that_is_not_hidden(t *testing.T) {
	t.Parallel()
	b := startBeadInWorkspace(t, ".")
	alpha := b.project("alpha", "al")
	dots := b.project(".dots", "do")
	nested := b.project("group/beta", "be")
	gamma := b.project("../elsewhere/gamma", "ga")
	namesake := b.project("../elsewhere/alpha", "na")
	linked := filepath.Join(b.root, "projects", "linked")
	require.NoError(t, os.Symlink(b.project("../elsewhere/linked", "li"), linked), "setup: link a directory into the workspace")
	b.ask("s1", alpha)
	b.ask("s2", dots)
	b.ask("s3", nested)
	b.ask("s4", gamma)
	b.ask("s5", namesake)
	b.ask("s6", linked)
	b.awaitPrefixes("al", "be", "do", "ga", "li", "na")

	got := b.backlog()

	b.requireJSON(workspaceBacklogOf("~/projects",
		listedProject(dots),
		listedProject(namesake),
		startableProject(alpha),
		listedProject(nested),
		listedProject(gamma),
		listedProject(linked),
	), got, 200)
}

func TestBacklog_names_the_start_of_a_project_whose_beads_cannot_be_listed(t *testing.T) {
	t.Parallel()
	b := startBeadInWorkspace(t, ".")
	alpha := b.project("alpha", "al")
	b.write(alpha, ".listfail", lockedDB)
	beta := b.project("beta", "")
	b.write(beta, ".prefixfail", lockedDB)
	b.ask("s1", alpha)
	b.ask("s2", beta)

	failed := func(dir, reason string) string {
		return fmt.Sprintf(`{"project":%q,"name":%q,"startAs":%q,"beads":[],"error":"bd could not list the beads: %s"}`,
			dir, filepath.Base(dir), filepath.Base(dir), reason)
	}

	// The failed lookup is run a second time; its text is final after that.
	b.awaitBacklog(workspaceBacklogOf("~/projects",
		failed(alpha, "Error: database is locked"),
		failed(beta, "Error: database is locked; restart docket to try again"),
	))
}
