package testsetup

import (
	"os"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// WaitForNoWriters returns once no process holds path open for writing. A
// parallel test's fork inherits the write descriptor until its own exec, and
// exec of path fails with ETXTBSY while any holder is left. After the writer
// has closed its descriptor no new holder can appear, so the wait only
// shrinks. The probe is a read lease, which the kernel refuses with EAGAIN
// exactly while a writer exists; closing the file releases it, so it blocks
// no one.
func WaitForNoWriters(t *testing.T, path string) {
	t.Helper()
	f, err := os.Open(path)
	require.NoError(t, err, "expected to open %s to wait for its writers", path)
	defer func() { _ = f.Close() }()
	fd := f.Fd()
	var errno syscall.Errno
	require.Eventually(t, func() bool {
		_, _, errno = syscall.Syscall(syscall.SYS_FCNTL, fd, syscall.F_SETLEASE, syscall.F_RDLCK)
		return errno != syscall.EAGAIN
	}, 10*time.Second, time.Millisecond, "expected the writers of %s to close within 10s", path)
	require.Equal(t, syscall.Errno(0), errno, "expected the read lease on %s, got: %v", path, errno)
}
