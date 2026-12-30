// Black-box tests of what script/server builds beside docket: the real script
// and script/lib/dev-shell.sh in a temporary repo, inside the dev shell, with a
// stub elm and a stub go whose docket writes down, in the file ran, whether
// tmp/land-branches was there when it started. That the script enters the dev
// shell and which builds it asks go for are in dev_shell_test.go.

package script_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// serverStubGo writes the binary asked for.
const serverStubGo = `if [ "$4" = ./cmd/docket ]; then
	printf '#!/bin/sh\nif [ -x tmp/land-branches ]; then echo "with land-branches: $*" >ran; else echo "without land-branches: $*" >ran; fi\n' >"$3"
else
	printf '#!/bin/sh\n' >"$3"
fi
chmod 755 "$3"
`

// runServer runs script/server in a temporary repo with goStub as go and returns
// the repo and what the script did.
func runServer(t *testing.T, goStub string) (string, bootstrapRun) {
	t.Helper()
	dir := tempDir(t)
	root := filepath.Join(dir, "repo")
	install(t, root, "server")
	writeStub(t, filepath.Join(root, "node_modules", ".bin", "elm"), "#!/bin/sh\nexit 0\n")
	require.NoError(t, os.MkdirAll(filepath.Join(root, "web", "src"), 0o755), "setup: create web/src")
	require.NoError(t, os.WriteFile(filepath.Join(root, "web", "elm.json"), nil, 0o644), "setup: write web/elm.json")
	require.NoError(t, os.WriteFile(filepath.Join(root, "web", "app.js"), nil, 0o644), "setup: write web/app.js")

	return root, runDevShell(t, filepath.Join(dir, "bin"), filepath.Join(dir, "calls"), devShellRun{
		root: root, caller: dir, name: "server", env: []string{"FLAKE_DEV_SHELL=docket"},
		tools: map[string]string{"go": goStub},
	})
}

func TestScriptServer_HasLandBranchesBuiltWhenDocketStarts(t *testing.T) {
	t.Parallel()

	root, got := runServer(t, serverStubGo)

	require.Equal(t, 0, got.code, "expected script/server to run docket; stderr: %s", got.stderr)
	require.Equal(t, "with land-branches: -tailnet\n", readFile(t, filepath.Join(root, "ran")), "expected docket started with tmp/land-branches beside it")
}

func TestScriptServer_StartsNoDocketWhenLandBranchesDoesNotBuild(t *testing.T) {
	t.Parallel()

	root, got := runServer(t, `[ "$4" = ./cmd/land-branches ] && exit 1`+"\n"+serverStubGo)

	require.Equal(t, 1, got.code, "expected script/server to fail with the build; stderr: %s", got.stderr)
	require.NoFileExists(t, filepath.Join(root, "ran"), "expected no docket started")
}
