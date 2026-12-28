package rex_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"docket/internal/rex"
	"docket/internal/testsetup"
)

func TestProgramWithARealRex(t *testing.T) {
	t.Parallel()
	// A case's folder is the whole test's: its name is short enough for a
	// socket's path, and it is removed once every case has stopped its server.
	suiteDir := t.TempDir
	testProgram(t, func(t *testing.T) rex.Program {
		t.Helper()
		return realRex(t, suiteDir())
	})
}

// realRex starts a rex server of its own, with no session, and returns a rex
// that names it, with its socket, its runtime folder and its files in dir: with
// no runtime folder of its own, rex uses the one of the owner's server. Nothing
// of this process's environment but PATH reaches either, so that neither finds
// the server of a Rex tab the tests run in. The server is stopped when the case
// ends.
func realRex(t *testing.T, dir string) rex.Program {
	t.Helper()
	installed, err := exec.LookPath("rex")
	require.NoError(t, err, "expected an installed rex")

	path := filepath.Join(dir, "s.sock")
	require.Less(t, len(path), 104, "setup: a socket path this long is refused, so set a shorter TMPDIR: %s", path)
	socket := "unix://" + path
	// Named short, as rex makes paths under it.
	runtimeDir := filepath.Join(dir, "r")
	require.NoError(t, os.Mkdir(runtimeDir, 0o700), "setup: the server's runtime folder")
	env := []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + dir,
		"SHELL=/bin/sh",
		"LANG=C.UTF-8",
		"XDG_CONFIG_HOME=" + filepath.Join(dir, "config"),
		"XDG_STATE_HOME=" + filepath.Join(dir, "state-home"),
		"XDG_RUNTIME_DIR=" + runtimeDir,
	}
	wrapper := filepath.Join(dir, "rex")
	words := append([]string{"env", "-i"}, env...)
	words = append(words, installed, "-S", socket, "--autostart=false")
	testsetup.WriteScript(t, wrapper, "#!/bin/sh\nexec "+quoted(words)+" \"$@\"\n")

	server := exec.Command(installed, "server", "run", "--listen", socket, "--state-dir", filepath.Join(dir, "state"), "--restore=false")
	server.Env, server.Dir = env, dir
	require.NoError(t, server.Start(), "setup: start a rex server")
	exited := make(chan error, 1)
	var waiter sync.WaitGroup
	waiter.Go(func() { exited <- server.Wait() })
	t.Cleanup(func() {
		defer waiter.Wait()
		stopServer(t, server, exited)
	})

	require.EventuallyWithT(t, func(c *assert.CollectT) {
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, wrapper, "ls").CombinedOutput()
		require.NoError(c, err, "expected the server to answer: %s", out)
	}, 10*time.Second, 10*time.Millisecond)
	return rex.Program{Path: wrapper}
}

// stopServer stops the server and waits for it, killing it when it does not end.
func stopServer(t *testing.T, server *exec.Cmd, exited <-chan error) {
	t.Helper()
	require.NoError(t, server.Process.Signal(syscall.SIGTERM), "cleanup: stop the rex server")
	select {
	case err := <-exited:
		require.NoError(t, err, "cleanup: the rex server's end")
	case <-time.After(10 * time.Second):
		require.NoError(t, server.Process.Kill(), "cleanup: kill the rex server")
		ended := <-exited
		require.FailNow(t, "cleanup: the rex server did not stop when told to", "killed, it ended with: %v", ended)
	}
}

// quoted is the words as sh reads them back.
func quoted(words []string) string {
	q := make([]string, len(words))
	for i, w := range words {
		q[i] = "'" + strings.ReplaceAll(w, "'", `'\''`) + "'"
	}
	return strings.Join(q, " ")
}
