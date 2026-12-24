package main

import (
	"encoding/json"
	"net/http"
	"regexp"
	"testing"
)

var publicKey = regexp.MustCompile(`^B[A-Za-z0-9_-]{86}$`)

type boardAnswer struct {
	status int
	key    string
}

// boardAt is the status of GET /api/board on address asked at host, and the
// notification key it holds, a well-formed public key shown as "a public key".
func boardAt(t *testing.T, address, host string) boardAnswer {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), "GET", "http://"+address+"/api/board", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = host
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("expected docket to answer on %s: %v", address, err)
	}
	defer res.Body.Close()
	var got struct {
		Notifications struct {
			Key string `json:"key"`
		} `json:"notifications"`
	}
	if err := json.NewDecoder(res.Body).Decode(&got); err != nil {
		t.Fatalf("expected a JSON board for Host %s, got %v (status %d)", host, err, res.StatusCode)
	}
	return boardAnswer{res.StatusCode, publicKey.ReplaceAllString(got.Notifications.Key, "a public key")}
}

// startForPort starts docket like startOnWildcard, but returns the port from
// its start-up line, so that port can be 0.
func startForPort(t *testing.T, port string, flags ...string) string {
	t.Helper()
	r := startNamed(t, tailnetLoopbackAndLan, magicDNS, append([]string{"-listen", "0.0.0.0", "-port", port}, flags...)...)
	r.waitForLines(t, 1)
	lines := r.stderr.lines()
	m := wildcardStartLine.FindStringSubmatch(lines[0])
	if len(lines) != 1 || m == nil {
		t.Fatalf("expected the only output line %q, got %q", "docket on http://0.0.0.0:<port>/", lines)
	}
	return m[1]
}

func TestRun_the_board_holds_the_notification_key_only_at_a_name_that_notifies(t *testing.T) {
	// Only a row on the https port needs four digits; concurrent runs collide
	// on the ports fourDigitPort picks, so the other rows let the system pick.
	anyPort := func(*testing.T) string { return "0" }
	tests := []struct {
		name  string
		port  func(*testing.T) string
		flags []string
		// host ends in a prefix that the listen port completes.
		host string
		want string
	}{
		{name: "a -host name", port: anyPort, flags: []string{"-host", "docket.example.ts.net"}, host: "docket.example.ts.net:", want: "a public key"},
		{name: "the ts.net name on the https port with tailnet", port: fourDigitPort, flags: []string{"-tailnet"}, host: "coder.feist-wage.ts.net:3", want: "a public key"},
		{name: "a -host name beside tailnet", port: anyPort, flags: []string{"-tailnet", "-host", "other.example.ts.net"}, host: "other.example.ts.net:", want: "a public key"},
		{name: "a loopback address with tailnet", port: anyPort, flags: []string{"-tailnet"}, host: "127.0.0.1:", want: ""},
		{name: "the ts.net name without tailnet", port: anyPort, host: "coder.feist-wage.ts.net:", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := startForPort(t, tt.port(t), tt.flags...)

			got := boardAt(t, "127.0.0.1:"+p, tt.host+p)

			if want := (boardAnswer{200, tt.want}); got != want {
				t.Fatalf("expected %+v from the board at %s, got %+v", want, tt.host+p, got)
			}
		})
	}
}
