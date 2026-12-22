// Black-box budget: the home folder in the board reply is one rule, a table over
// what HOME holds, run through the binary so that the program's own reading of
// HOME is what is tested. The empty home in the exact board replies is pinned in
// internal/server.

package main_test

import (
	"encoding/json"
	"net/http"
	"testing"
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
	if err != nil {
		t.Fatalf("expected GET %s to be served: %v", url, err)
	}
	defer res.Body.Close()
	var got homeReply
	if err := json.NewDecoder(res.Body).Decode(&got); err != nil {
		t.Fatalf("expected a JSON board from GET %s, got status %d: %v", url, res.StatusCode, err)
	}
	return got
}

func requireHome(t *testing.T, want, got homeReply, call string) {
	t.Helper()
	if want != got {
		t.Fatalf("expected the reply of %s to be %#v, got %#v", call, want, got)
	}
}

func TestDocket_the_board_carries_its_HOME_as_home(t *testing.T) {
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

			whole := getHome(t, base+"/api/board")
			changes := getHome(t, base+"/api/board?since=0")

			requireHome(t, tt.wantWhole, whole, "GET /api/board")
			requireHome(t, tt.wantChanges, changes, "GET /api/board?since=0")
		})
	}
}
