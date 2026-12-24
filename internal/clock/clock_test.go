package clock_test

import (
	"testing"
	"testing/synctest"
	"time"

	"docket/internal/clock"

	"github.com/stretchr/testify/require"
)

func TestSystem_Now_returns_the_current_instant_in_UTC(t *testing.T) {
	t.Run("of the real clock", func(t *testing.T) {
		before := time.Now()

		got := clock.System{}.Now()

		require.WithinRange(t, got, before, time.Now(), "expected Now to return the current instant")
		require.Same(t, time.UTC, got.Location(), "expected Now to return a time in UTC")
	})

	t.Run("of a bubble's clock", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			<-time.After(3 * time.Second)

			got := clock.System{}.Now()

			require.Equal(t, time.Date(2000, time.January, 1, 0, 0, 3, 0, time.UTC), got, "expected Now to return the bubble's current instant in UTC")
		})
	})
}

func TestSystem_Since_measures_each_mark_from_its_own_Start(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		system := clock.System{}
		first := system.Start()
		<-time.After(2 * time.Second)
		second := system.Start()
		<-time.After(3*time.Second + time.Nanosecond)

		sinceFirst, sinceSecond := system.Since(first), system.Since(second)

		require.Equal(t, 5*time.Second+time.Nanosecond, sinceFirst, "expected Since the first mark to be the time since its Start")
		require.Equal(t, 3*time.Second+time.Nanosecond, sinceSecond, "expected Since the second mark to be the time since its Start")
	})
}
