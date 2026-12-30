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
