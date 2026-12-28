package rex_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/rex"
	"docket/internal/testsetup"
)

func TestProgramWithTheStandInRex(t *testing.T) {
	t.Parallel()
	testProgram(t, standInRex)
}

// What follows only a stand-in does: a test must never start claude, or any
// command but a shell of its own.
func TestTheStandInRexRunsNoCommandButSh(t *testing.T) {
	t.Parallel()
	program, ctx := standInRex(t), limited(t)
	require.NoError(t, program.EnsureSession(ctx), "setup: the session")
	dir := t.TempDir()
	script := filepath.Join(dir, "not-a-shell")
	testsetup.WriteScript(t, script, "#!/bin/sh\necho ran >>\"$1\"\n")
	proof, ran := filepath.Join(dir, "proof"), filepath.Join(dir, "ran")
	require.NoError(t, exec.CommandContext(ctx, script, proof).Run(), "setup: run the script")
	require.FileExists(t, proof, "setup: expected the script to write its file when run")

	id, err := program.OpenWindow(ctx, rex.Tab{Label: "other", Dir: dir, Command: []string{script, ran}})
	require.NoError(t, err, "expected OpenWindow to open the tab")
	// A later tab's command has run, so the first had its turn.
	openTab(ctx, t, program, "shell")
	windows, err := program.Windows(ctx)
	require.NoError(t, err, "expected Windows to list the tabs")

	require.Equal(t, "other", labelsByID(windows)[id], "expected the tab to be listed")
	require.NoFileExists(t, ran, "expected the command not to have run")
}

// A tab whose command failed at once stays, and the stand-in has kept the id of
// its process, which the system may since have given to another process.
func TestTheStandInRexSignalsNothingWhenClosingATabWhoseCommandEnded(t *testing.T) {
	t.Parallel()
	program, ctx := standInRex(t), limited(t)
	require.NoError(t, program.EnsureSession(ctx), "setup: the session")
	id := openKept(ctx, t, program)
	pidFile := filepath.Join(filepath.Dir(program.Path), "pid-"+strings.TrimPrefix(id, "window:w"))
	kept, err := os.ReadFile(pidFile)
	require.NoError(t, err, "setup: the process id the stand-in kept for the tab")
	// Once it has ended, the stand-in has done all it does about the tab's end.
	requireProcessEnded(t, string(kept))
	other := startInItsOwnGroup(t)
	testsetup.WriteFile(t, pidFile, strconv.Itoa(other.Process.Pid)+"\n")

	require.NoError(t, program.CloseWindow(ctx, id), "expected CloseWindow to close the tab")
	windows, err := program.Windows(ctx)
	require.NoError(t, err, "expected Windows to list what is left")
	// A kill the close had sent would be what ends it, not this signal.
	require.NoError(t, other.Process.Signal(syscall.SIGTERM), "expected to signal the other process")
	var ended *exec.ExitError
	require.ErrorAs(t, other.Wait(), &ended, "expected the other process to end by a signal")

	require.NotContains(t, labelsByID(windows), id, "expected the closed tab to be gone")
	require.Equal(t, syscall.SIGTERM, endingSignal(t, ended), "expected the other process to run until the test ended it")
}

// endingSignal is the signal that ended the process.
func endingSignal(t *testing.T, ended *exec.ExitError) syscall.Signal {
	t.Helper()
	status, ok := ended.Sys().(syscall.WaitStatus)
	require.True(t, ok, "expected the status of an ended process")
	return status.Signal()
}

// startInItsOwnGroup starts a process of the test's own that leads its own
// process group, so that a signal to the group reaches nothing else.
func startInItsOwnGroup(t *testing.T) *exec.Cmd {
	t.Helper()
	cmd := exec.Command("sleep", "30")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	require.NoError(t, cmd.Start(), "setup: start a process")
	t.Cleanup(func() {
		if cmd.ProcessState != nil {
			return
		}
		require.NoError(t, cmd.Process.Kill(), "cleanup: kill the process")
		var ended *exec.ExitError
		require.ErrorAs(t, cmd.Wait(), &ended, "cleanup: the process's end")
	})
	return cmd
}

// standInRex is a stand-in rex of its own with no session: the "no-session" file
// in its directory says so until "new docket" removes it.
func standInRex(t *testing.T) rex.Program {
	t.Helper()
	dir := t.TempDir()
	program := rex.Program{Path: testsetup.LinkStandInRex(t, dir)}
	testsetup.WriteFile(t, filepath.Join(dir, "no-session"), "")
	// Closing a window ends its command.
	t.Cleanup(func() { closeWindows(t, program) })
	return program
}

func closeWindows(t *testing.T, program rex.Program) {
	t.Helper()
	ctx := context.WithoutCancel(t.Context())
	windows, err := program.Windows(ctx)
	if rex.NotFound(err) {
		return
	}
	require.NoError(t, err, "cleanup: list the windows")
	for _, w := range windows {
		require.NoError(t, program.CloseWindow(ctx, w.ID), "cleanup: close %s", w.ID)
	}
}
