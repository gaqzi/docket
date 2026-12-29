// Black-box budget: the home folder in the board reply is one rule, a table over
// what HOME holds, run through the binary so that the program's own reading of
// HOME is what is tested. The empty home in the exact board replies is pinned in
// internal/server.

package main_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

// homeReply is the part of a board reply that says whose home it is; a key the
// reply does not have is nil.
type homeReply struct {
	Whole any `json:"whole"`
	Home  any `json:"home"`
}

func getHome(t *testing.T, url string) homeReply {
	t.Helper()
	res, err := http.Get(url)
	require.NoError(t, err, "expected GET %s to be served", url)
	defer func() { _ = res.Body.Close() }()
	var got homeReply
	require.NoError(t, json.NewDecoder(res.Body).Decode(&got), "expected a JSON board from GET %s, got status %d", url, res.StatusCode)
	return got
}

func TestDocket_the_board_carries_its_HOME_as_home(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		env         []string
		wantWhole   homeReply
		wantChanges homeReply
	}{
		{"a home folder", []string{"HOME=/home/ba"},
			homeReply{Whole: true, Home: "/home/ba"}, homeReply{Home: "/home/ba"}},
		{"a home folder ending in a slash, kept", []string{"HOME=/home/ba/"},
			homeReply{Whole: true, Home: "/home/ba/"}, homeReply{Home: "/home/ba/"}},
		{"HOME unset", []string{"XDG_STATE_HOME=/nowhere"},
			homeReply{Whole: true, Home: ""}, homeReply{Home: ""}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logFile := writeLog(t, postedLine(1, "s1", askC1))
			base := startDocketWithEnv(t, tt.env, logFile)

			whole := getHome(t, base+"/api/snapshot")
			changes := getHome(t, base+"/api/snapshot?since=0")

			require.Equal(t, tt.wantWhole, whole, "expected this reply of GET /api/snapshot")
			require.Equal(t, tt.wantChanges, changes, "expected this reply of GET /api/snapshot?since=0")
		})
	}
}
