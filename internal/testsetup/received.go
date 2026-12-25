package testsetup

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// RequireReceived waits for n values on ch.
func RequireReceived(t *testing.T, ch <-chan struct{}, n int, what string) {
	t.Helper()

	for i := range n {
		select {
		case <-ch:
		case <-time.After(10 * time.Second):
			require.FailNowf(t, "waited too long", "expected %d %s, got %d within 10s", n, what, i)
		}
	}
}
