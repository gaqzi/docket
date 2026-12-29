// The four addresses dk-k9s1 renamed are gone: each is not found and logs
// nothing. What the new ones answer is tested beside what they do, so only the
// refusal of the old ones is here.

package server_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRetiredAddressesAnswerNotFound(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, method, path, body string
	}{
		{name: "the board", method: "GET", path: "/api/board", body: ""},
		{name: "a card", method: "GET", path: "/api/cards/c1", body: ""},
		{name: "a card's answer", method: "POST", path: "/api/cards/c1/answer", body: `{"answer":"8080"}`},
		{name: "putting a card off", method: "POST", path: "/api/cards/c2/later", body: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e := fresh(t)
			e.post("s1", "dk-1", "Which port?")
			e.post("s1", "dk-1", "Which name?")
			before := e.logged()

			got := e.do(tc.method, tc.path, "p1", tc.body)

			require.Equal(t, http.StatusNotFound, got.status, "expected %s %s to be not found, got body %q", tc.method, tc.path, got.body)
			require.Equal(t, before, e.logged(), "expected nothing logged by %s %s", tc.method, tc.path)
		})
	}
}
