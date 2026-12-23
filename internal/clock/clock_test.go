package clock_test

import (
	"testing"
	"time"

	"docket/internal/clock"

	"github.com/stretchr/testify/require"
)

func TestNow_returns_the_current_instant_in_UTC(t *testing.T) {
	before := time.Now()

	got := clock.Now()

	require.WithinRange(t, got, before, time.Now(), "expected Now to return the current instant")
	require.Same(t, time.UTC, got.Location(), "expected Now to return a time in UTC")
}
