package testsetup

import (
	"os"
	"syscall"
	"testing"

	"github.com/stretchr/testify/require"
)

// WriteScript writes script to path, with mode 0o755 when it creates the file,
// and fails tb when it cannot. It holds syscall.ForkLock for reading from before
// the file is opened until after it is closed: otherwise another test's fork
// could inherit the open write descriptor, and running the script then fails
// with "text file busy" until that child has called exec. WaitForNoWriters is for
// a file written some other way, as the tests in script/ and tests/ do, and it
// builds only on Linux.
func WriteScript(tb testing.TB, path, script string) {
	tb.Helper()
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()
	require.NoError(tb, os.WriteFile(path, []byte(script), 0o755), "expected to write the script %s", path)
}
