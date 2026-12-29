// The four addresses a page opened before dk-k9s1 still asks at: each answers,
// and logs, as its new one does.

package server_test

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestOldAddressesAnswerAsTheNewOnes(t *testing.T) {
	t.Parallel()
	type addresses struct{ snapshot, thread, answer, park string }
	type outcome struct {
		answered, parked, thread, snapshot reply
		logged                             []logged
	}
	use := func(at addresses) outcome {
		e := fresh(t)
		e.post("s1", "dk-1", "Which port?")
		e.post("s1", "dk-1", "Which name?")
		return outcome{
			answered: e.do("POST", at.answer, "p1", `{"answer":"8080"}`),
			parked:   e.do("POST", at.park, "p1", ""),
			thread:   e.do("GET", at.thread, "p1", ""),
			snapshot: e.do("GET", at.snapshot, "p1", ""),
			logged:   e.logged(),
		}
	}
	want := use(addresses{"/api/snapshot", "/api/threads/c1", "/api/threads/c1/answer", "/api/threads/c2/park"})
	require.Equal(t, [4]int{200, 200, 200, 200}, [4]int{want.answered.status, want.parked.status, want.thread.status, want.snapshot.status},
		"expected the new addresses to answer")

	got := use(addresses{"/api/board", "/api/cards/c1", "/api/cards/c1/answer", "/api/cards/c2/later"})

	require.Equal(t, want, got, "expected the old addresses to answer and log as the new ones")
}
