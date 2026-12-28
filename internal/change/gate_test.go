package change_test

import (
	"sync"
	"testing"
	"testing/synctest"

	"docket/internal/change"

	"github.com/stretchr/testify/require"
)

// releaseOne gives back the claim of one of those that hold, waits until no
// goroutine can go on, and returns how many hold then.
func releaseOne(held <-chan func()) int {
	release := <-held
	release()
	synctest.Wait()
	return len(held)
}

func TestGate_Claim_of_a_held_id_waits_until_it_is_released(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var g change.Gate
		var claims sync.WaitGroup
		release := g.Claim("k1")
		held := make(chan func(), 1)

		claims.Go(func() { held <- g.Claim("k1") })
		synctest.Wait()
		before := len(held)
		release()
		synctest.Wait()
		after := len(held)

		require.Equal(t, []int{0, 1}, []int{before, after}, "expected the second Claim to hold k1 only once it is released")
		releaseOne(held)
		claims.Wait()
	})
}

func TestGate_Claim_lets_one_of_several_waiting_hold_the_id_at_a_time(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var g change.Gate
		var claims sync.WaitGroup
		release := g.Claim("k1")
		// One place for each of the three claims, so that none blocks on its send
		// and len counts all that hold, also when more than one does.
		held := make(chan func(), 3)
		claims.Go(func() { held <- g.Claim("k1") })
		claims.Go(func() { held <- g.Claim("k1") })
		claims.Go(func() { held <- g.Claim("k1") })
		synctest.Wait()

		release()
		synctest.Wait()
		first := len(held)
		second := releaseOne(held)
		third := releaseOne(held)
		none := releaseOne(held)

		require.Equal(t, []int{1, 1, 1, 0}, []int{first, second, third, none}, "expected one holder after each release, until none waits")
		claims.Wait()
	})
}

func TestGate_Claim_of_another_id_does_not_wait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var g change.Gate
		var claims sync.WaitGroup
		release := g.Claim("k1")
		held := make(chan func(), 1)

		claims.Go(func() { held <- g.Claim("k2") })
		synctest.Wait()
		got := len(held)

		require.Equal(t, 1, got, "expected k2 to be held beside k1")
		releaseOne(held)
		release()
		claims.Wait()
	})
}

func TestGate_Claim_of_a_released_id_does_not_wait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var g change.Gate
		var claims sync.WaitGroup
		g.Claim("k1")()
		held := make(chan func(), 1)

		claims.Go(func() { held <- g.Claim("k1") })
		synctest.Wait()
		got := len(held)

		require.Equal(t, 1, got, "expected k1 to be free again")
		releaseOne(held)
		claims.Wait()
	})
}

func TestGate_Claim_never_holds_the_empty_id(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var g change.Gate
		var claims sync.WaitGroup
		release := g.Claim("")
		held := make(chan func(), 1)

		claims.Go(func() { held <- g.Claim("") })
		synctest.Wait()
		got := len(held)

		require.Equal(t, 1, got, "expected a second Claim of \"\" not to wait")
		releaseOne(held)
		release()
		claims.Wait()
	})
}
