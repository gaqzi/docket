package session_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/session"
)

// tabLabelForm is "dk-" and 8 hex digits.
const tabLabelForm = `^dk-[0-9a-f]{8}$`

func TestTabLabelOf_gives_the_same_label_for_the_same_text(t *testing.T) {
	first := session.TabLabelOf("k1")

	again := session.TabLabelOf("k1")

	require.Regexp(t, tabLabelForm, first, `expected TabLabelOf to give "dk-" and 8 hex digits`)
	require.Equal(t, first, again, "expected TabLabelOf to give the same label for the same text")
}

func TestTabLabelOf_gives_another_label_for_another_text(t *testing.T) {
	first := session.TabLabelOf("k1")

	other := session.TabLabelOf("k2")

	require.Regexp(t, tabLabelForm, other, `expected TabLabelOf to give "dk-" and 8 hex digits`)
	require.NotEqual(t, first, other, "expected TabLabelOf to give another label for another text")
}
