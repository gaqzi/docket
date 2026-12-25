package testsetup_test

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/testsetup"
)

func TestWriteScript_writes_a_script_that_can_be_run(t *testing.T) {
	path := filepath.Join(t.TempDir(), "stand-in")

	testsetup.WriteScript(t, path, "#!/bin/sh\necho ran\n")

	written, err := os.ReadFile(path)
	require.NoError(t, err, "expected to read the script")
	require.Equal(t, "#!/bin/sh\necho ran\n", string(written), "expected the file to hold the script")
	out, err := exec.CommandContext(t.Context(), path).Output()
	require.NoError(t, err, "expected the script to run")
	require.Equal(t, "ran\n", string(out), "expected the output of the script")
}

// recordingTB keeps what a helper reports to its test. Its FailNow returns, so
// the helper is called on the test's goroutine.
type recordingTB struct {
	testing.TB

	errors []string
	failed bool
}

func (r *recordingTB) Helper() {}

func (r *recordingTB) Name() string { return "recording" }

func (r *recordingTB) Errorf(format string, args ...any) {
	r.errors = append(r.errors, fmt.Sprintf(format, args...))
}

func (r *recordingTB) FailNow() { r.failed = true }

func TestWriteScript_fails_the_test_when_it_cannot_write(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing", "stand-in")
	recorded := &recordingTB{}

	testsetup.WriteScript(recorded, path, "#!/bin/sh\n")

	require.True(t, recorded.failed, "expected WriteScript to fail the test for a folder that does not exist")
	require.Contains(t, strings.Join(recorded.errors, "\n"), "expected to write the script "+path,
		"expected WriteScript to say which script it could not write")
}

// forkLockIsFree reports whether a fork could take syscall.ForkLock now.
func forkLockIsFree() bool {
	free := syscall.ForkLock.TryLock()
	if free {
		syscall.ForkLock.Unlock()
	}
	return free
}

type seenWriting struct {
	heldBeforeOpen, heldAfterAByte bool
	written                        string
	err                            error
}

// watchWriting opens the named pipe at path once the fork lock is held, or after
// 10 seconds without it, and looks at the lock again after the first byte.
func watchWriting(path string, watched chan<- seenWriting) {
	var seen seenWriting
	defer func() { watched <- seen }()
	for deadline := time.Now().Add(10 * time.Second); !seen.heldBeforeOpen && time.Now().Before(deadline); {
		<-time.After(time.Millisecond)
		seen.heldBeforeOpen = !forkLockIsFree()
	}
	pipe, err := os.Open(path)
	if err != nil {
		seen.err = err
		return
	}
	defer func() { _ = pipe.Close() }()
	first := make([]byte, 1)
	_, firstErr := io.ReadFull(pipe, first)
	seen.heldAfterAByte = !forkLockIsFree()
	rest, restErr := io.ReadAll(pipe)
	seen.written, seen.err = string(first)+string(rest), errors.Join(firstErr, restErr)
}

// A named pipe opens for writing only once a reader opens it, and holds less
// than the script. So WriteScript is still in the open when the reader first
// looks at the lock, and still writing when it looks again.
func TestWriteScript_holds_the_fork_lock_from_before_the_open_until_it_has_written(t *testing.T) {
	script := strings.Repeat("#", 4<<20)
	path := filepath.Join(t.TempDir(), "stand-in")
	require.NoError(t, syscall.Mkfifo(path, 0o600), "setup: make the named pipe")
	watched := make(chan seenWriting, 1)
	var watching sync.WaitGroup
	watching.Go(func() { watchWriting(path, watched) })

	testsetup.WriteScript(t, path, script)

	watching.Wait()
	seen := <-watched
	require.True(t, seen.heldBeforeOpen, "expected the fork lock to be held before the file is open")
	require.NoError(t, seen.err, "expected to read the script from the pipe")
	require.True(t, seen.heldAfterAByte, "expected the fork lock to be held while the script is being written")
	require.Equal(t, script, seen.written, "expected the whole script to be written")
}
