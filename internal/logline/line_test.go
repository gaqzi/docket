package logline_test

import (
	"encoding/json/v2"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/logjson"
	"docket/internal/logline"
)

func TestRemoved_keeps_no_cards_and_an_empty_list_of_them_apart(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, written string
		cards         []string
	}{
		{"one that names every card", `{"session":"s1"}`, nil},
		{"one that names none", `{"session":"s1","cards":[]}`, []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var read logline.Removed
			require.NoError(t, json.Unmarshal([]byte(tt.written), &read), "expected the line to be read")

			got, err := json.Marshal(read, logjson.Writing)

			require.NoError(t, err, "expected the line to be written")
			require.Equal(t, tt.cards, read.Threads, "expected the cards read")
			require.Equal(t, tt.written, string(got), "expected it written as it was")
		})
	}
}
