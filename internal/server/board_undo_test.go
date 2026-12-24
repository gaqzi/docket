// A board reply's "undo" is the card an undo would take back. No black-box case
// of its own: it is one rule, over the whole board and the changes reply.

package server_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
)

// undoOf is the "undo" of a 200 board reply, nil when the reply has none.
func (e *env) undoOf(query string) any {
	e.t.Helper()
	got := e.getBoard(query, "")
	require.Equal(e.t, 200, got.status, "expected status 200 with a board, got %q", got.body)
	var body map[string]any
	require.NoError(e.t, json.Unmarshal([]byte(got.body), &body), "expected a JSON board, got %q", got.body)
	undo, present := body["undo"]
	if present {
		require.NotNil(e.t, undo, "expected no null undo, got %s", got.body)
	}
	return undo
}

func TestServer_every_board_reply_carries_the_card_an_undo_would_take_back(t *testing.T) {
	otherPage := answerRequest("c2", "yes")
	otherPage.headers = map[string]string{"Content-Type": "application/json", "Docket-Page": "p2"}
	tests := []struct {
		name  string
		state []request
		want  any
	}{
		{"nothing picked", nil, nil},
		{"a pick", []request{answerRequest("c1", "yes")}, "c1"},
		{"a card set aside", []request{laterRequest("c1")}, "c1"},
		{"the newest pick, made in another page", []request{answerRequest("c1", "yes"), otherPage}, "c2"},
		{"a pick taken back", []request{answerRequest("c1", "yes"), undoRequest("")}, nil},
		{"a pick that was sent", []request{answerRequest("c1", "yes"), sendRequest("s1")}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := twoCards(t)
			e.given(tt.state...)

			whole := e.undoOf("")
			changes := e.undoOf(fmt.Sprintf("?since=%d", len(e.logged())))

			require.Equal(t, []any{tt.want, tt.want}, []any{whole, changes}, "expected the undo of the whole board and of the changes reply")
		})
	}
}
