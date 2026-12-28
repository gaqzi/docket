package change_test

import (
	"testing"

	"docket/internal/change"

	"github.com/stretchr/testify/require"
)

func TestUnlogged_Seq_gives_the_seq_a_change_was_done_with(t *testing.T) {
	var u change.Unlogged
	u.Done("k1", 7)

	seq, done := u.Seq("k1")

	require.True(t, done, "expected k1 to be done")
	require.Equal(t, 7, seq, "expected the seq of k1")
}

func TestUnlogged_Seq_of_a_change_never_done_is_not_done(t *testing.T) {
	var u change.Unlogged
	u.Done("k1", 7)

	_, done := u.Seq("k2")

	require.False(t, done, "expected k2 not to be done")
}

func TestUnlogged_the_zero_value_holds_no_change(t *testing.T) {
	var u change.Unlogged

	_, done := u.Seq("k1")

	require.False(t, done, "expected k1 not to be done")
}

func TestUnlogged_Done_never_keeps_the_empty_id(t *testing.T) {
	var u change.Unlogged
	u.Done("", 7)

	_, done := u.Seq("")

	require.False(t, done, "expected the id \"\" not to be done")
}

func TestUnlogged_a_later_Done_of_a_change_replaces_its_seq(t *testing.T) {
	var u change.Unlogged
	u.Done("k1", 7)
	u.Done("k1", 9)

	seq, done := u.Seq("k1")

	require.True(t, done, "expected k1 to be done")
	require.Equal(t, 9, seq, "expected the seq of the later Done")
}
