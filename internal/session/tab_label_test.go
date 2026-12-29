package session_test

import (
	"regexp"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/session"
)

// tabLabelForm is two words and 4 hex digits.
var tabLabelForm = regexp.MustCompile(`^[a-z]+-[a-z]+-[0-9a-f]{4}$`)

// misnamed is the labels of n change ids that are not of tabLabelForm.
func misnamed(n int) []string {
	var labels []string
	for i := range n {
		if label := session.TabLabelOf("p1:" + strconv.Itoa(i)); !tabLabelForm.MatchString(label) {
			labels = append(labels, label)
		}
	}
	return labels
}

func TestTabLabelOf_gives_two_words_and_four_hex_digits_for_every_text(t *testing.T) {
	require.Empty(t, misnamed(10_000), "expected two lower-case words and 4 hex digits")
}

func TestTabLabelOf_gives_the_same_label_for_the_same_text(t *testing.T) {
	first := session.TabLabelOf("k1")

	again := session.TabLabelOf("k1")

	require.Equal(t, first, again, "expected TabLabelOf to give the same label for the same text")
}

func TestTabLabelOf_gives_another_label_for_another_text(t *testing.T) {
	first := session.TabLabelOf("k1")

	other := session.TabLabelOf("k2")

	require.NotEqual(t, first, other, "expected TabLabelOf to give another label for another text")
}

func TestNewID_begins_with_the_digits_that_end_the_tab_label(t *testing.T) {
	const rest = `-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`
	tests := []struct{ name, tabLabel, want string }{
		{"two words and four digits", "shy-savanna-3f2a", `^3f2a[0-9a-f]{4}` + rest},
		{"a label from before the words", "dk-b59ae005", `^b59ae005` + rest},
		{"no digits at the end", "shy-savanna", `^[0-9a-f]{8}` + rest},
		{"more digits than the id's first part holds", "dk-b59ae005b5", `^[0-9a-f]{8}` + rest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Regexp(t, tt.want, session.NewID(tt.tabLabel), "expected a version 4 UUID")
		})
	}
}

func TestNewID_gives_another_id_each_time(t *testing.T) {
	first := session.NewID("shy-savanna-3f2a")

	again := session.NewID("shy-savanna-3f2a")

	require.NotEqual(t, first, again, "expected an id claude has not seen")
}
