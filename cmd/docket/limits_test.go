package main

// These tests are in package main because no test waits these limits out: they
// are read where docket sets them.

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestDocket_ends_a_push_after_1_minute(t *testing.T) {
	t.Parallel()

	got := gitProgram()

	require.Equal(t, time.Minute, got.PushLimit, "expected the limit of a push")
}

// What follows from it is exec.Cmd's: a run that ends within that of its SIGTERM
// is not killed, and one that does not is.
func TestDocket_gives_a_run_of_land_branches_10_seconds_after_SIGTERM(t *testing.T) {
	t.Parallel()

	got := landProgram()

	require.Equal(t, 10*time.Second, got.Grace, "expected how long a run has to end")
}
