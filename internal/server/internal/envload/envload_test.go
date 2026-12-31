package envload_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/direnv"
	"docket/internal/server/internal/envload"
)

var errStopping = errors.New("stopping")

// taking is a load that takes d, unless its context ends first.
func taking(d time.Duration, failed error) func(context.Context, string) error {
	return func(ctx context.Context, dir string) error {
		select {
		case <-time.After(d):
			return failed
		case <-ctx.Done():
			return &direnv.UnfinishedError{Dir: dir, Cause: context.Cause(ctx)}
		}
	}
}

// loads is Loads of folders that all have an .envrc, loaded by load. The test
// does not end before they have.
func loads(t *testing.T, load func(context.Context, string) error) *envload.Loads {
	t.Helper()
	var running sync.WaitGroup
	t.Cleanup(func() { running.Wait() })
	return &envload.Loads{
		Needed:  func(string) bool { return true },
		Load:    load,
		Stopped: errStopping,
		Start: func(ctx context.Context, work func(context.Context)) bool {
			running.Go(func() { work(context.WithoutCancel(ctx)) })
			return true
		},
	}
}

func TestLoads_waits_5_minutes_for_a_load(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		takes time.Duration
		want  string
	}{
		{"one just under them has loaded", 5*time.Minute - time.Second, ""},
		{"one just over them did not load", 5*time.Minute + time.Second, "the .envrc in /work/tides did not load within 5 minutes"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				ls := loads(t, taking(c.takes, nil))

				err := ls.Begin(t.Context(), "k1", "/work/tides", nil).Wait()

				require.Equal(t, c.want, text(err), "expected this from the load")
			})
		})
	}
}

// text is the text of err, "" for none.
func text(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func TestLoads_loads_once_for_a_key_until_it_is_forgotten(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		failed := errors.New("broken")
		var began []string
		var mu sync.Mutex
		slow := taking(time.Minute, failed)
		ls := loads(t, func(ctx context.Context, dir string) error {
			mu.Lock()
			began = append(began, dir)
			mu.Unlock()
			return slow(ctx, dir)
		})

		first := ls.Begin(t.Context(), "k1", "/a", nil)
		during := ls.Begin(t.Context(), "k1", "/a", nil)
		other := ls.Begin(t.Context(), "k2", "/b", nil)
		require.ErrorIs(t, first.Wait(), failed, "expected the failure from the first try")
		require.ErrorIs(t, during.Wait(), failed, "expected the failure from the try during it")
		require.ErrorIs(t, other.Wait(), failed, "expected the failure of the other key")
		after, found := ls.Find("k1")
		require.True(t, found, "expected the failure kept")
		require.ErrorIs(t, after.Wait(), failed, "expected the failure from a later try")
		ls.Forget("k1")
		_, found = ls.Find("k1")
		require.False(t, found, "expected nothing kept once forgotten")
		require.ErrorIs(t, ls.Begin(t.Context(), "k1", "/a", nil).Wait(), failed, "expected a new load")

		require.ElementsMatch(t, []string{"/a", "/a", "/b"}, began, "expected one load per key until forgotten")
	})
}

func TestLoads_says_when_a_load_it_began_has_ended(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ls := loads(t, taking(time.Minute, nil))
		var mu sync.Mutex
		var told []bool
		load := ls.Begin(t.Context(), "k1", "/a", func() {
			mu.Lock()
			defer mu.Unlock()
			found, _ := ls.Find("k1")
			ended, err := found.Ended()
			told = append(told, ended && err == nil)
		})
		early, earlyErr := load.Ended()

		require.NoError(t, load.Wait(), "expected the load to succeed")
		synctest.Wait()

		require.False(t, early, "expected the load not ended at first")
		require.NoError(t, earlyErr, "expected no failure of a load under way")
		require.Equal(t, []bool{true}, told, "expected to be told once, of an ended load")
	})
}

func TestLoads_Stop_ends_a_load_and_begins_no_other(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ls := loads(t, taking(time.Minute, nil))
		running := ls.Begin(t.Context(), "k1", "/a", nil)
		synctest.Wait()
		start := time.Now()

		ls.Stop()

		require.ErrorIs(t, running.Wait(), errStopping, "expected the running load stopped")
		require.Zero(t, time.Since(start), "expected it ended at once")
		require.ErrorIs(t, ls.Begin(t.Context(), "k2", "/b", nil).Wait(), errStopping, "expected no load begun")
	})
}

func TestLoads_has_nothing_to_load_in_a_folder_with_no_envrc(t *testing.T) {
	t.Parallel()
	ls := &envload.Loads{Needed: func(string) bool { return false }}

	ended, err := ls.Begin(t.Context(), "k1", "/a", nil).Ended()

	require.True(t, ended, "expected a load that has ended")
	require.NoError(t, err, "expected it loaded")
}

func TestLoads_is_stopped_for_a_load_that_cannot_be_started(t *testing.T) {
	t.Parallel()
	ls := &envload.Loads{
		Needed:  func(string) bool { return true },
		Stopped: errStopping,
		Start:   func(context.Context, func(context.Context)) bool { return false },
	}

	err := ls.Begin(t.Context(), "k1", "/a", nil).Wait()

	require.ErrorIs(t, err, errStopping, "expected it taken as a stop")
}
