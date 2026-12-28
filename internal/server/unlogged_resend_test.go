// A change id used for two changes can be kept both as one that logged no line
// and as the id of a logged line. This is the one case that shows which of the
// two answers a resend.

package server_test

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestServer_a_resend_gets_the_answer_with_no_line_although_a_line_was_later_logged_under_its_id(t *testing.T) {
	t.Parallel()
	b, dir := alpha(t, heldBdLimit)
	b.write(dir, ".holdupdate", "")
	release := b.releaser(".holdupdate", dir)
	held := b.sendLater(priorityRequest("p1:2", "al-1", dir, 1))
	b.awaitUpdates(1)
	require.Equal(t, "2", b.changeSeq(removeRequest("p1:1", "s1")), "setup: expected s1 removed by line 2")
	require.Equal(t, "2", b.changeSeq(removeRequest("p1:2", "s1")), "setup: expected the second remove answered as done by line 2")
	release()
	b.requireJSON(`{}`, b.received(held), 200)
	require.Len(t, b.prioritized(), 1, "setup: expected the priority change logged under the id")

	got := b.changeSeq(removeRequest("p1:2", "s1"))

	require.Equal(t, "2", got, "expected Docket-Seq of the remove's first answer")
}
