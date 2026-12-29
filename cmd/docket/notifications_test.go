package main

import (
	"encoding/json"
	"net/http"
	"regexp"
	"testing"

	"github.com/stretchr/testify/require"
)

var publicKey = regexp.MustCompile(`^B[A-Za-z0-9_-]{86}$`)

type boardAnswer struct {
	status int
	key    string
}

// boardAt is the status of GET /api/snapshot on address asked at host, and the
// notification key it holds, a well-formed public key shown as "a public key".
func boardAt(t *testing.T, address, host string) boardAnswer {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), "GET", "http://"+address+"/api/snapshot", nil)
	require.NoError(t, err, "expected a request for %s", address)
	req.Host = host
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err, "expected docket to answer on %s", address)
	defer func() { _ = res.Body.Close() }()
	var got struct {
		Notifications struct {
			Key string `json:"key"`
		} `json:"notifications"`
	}
	require.NoError(t, json.NewDecoder(res.Body).Decode(&got), "expected a JSON board for Host %s, got status %d", host, res.StatusCode)
	return boardAnswer{res.StatusCode, publicKey.ReplaceAllString(got.Notifications.Key, "a public key")}
}

// startForPort starts docket like startOnFourDigitPort, but with net.Listen on a
// port the system picks, which it returns from the start-up line.
func startForPort(t *testing.T, flags ...string) (address, port string) {
	t.Helper()
	r := startNamed(t, tailnetLoopbackAndLan, magicDNS, append([]string{"-listen", "0.0.0.0", "-port", "0"}, flags...)...)
	port = r.waitForPort(t)
	require.Equal(t, []string{"docket on http://0.0.0.0:" + port + "/"}, r.stderr.lines(), "expected only this output line")
	return "127.0.0.1:" + port, port
}

func TestRun_the_board_holds_the_notification_key_only_at_a_name_that_notifies(t *testing.T) {
	t.Parallel()
	// Only a row on the https port needs four digits, which the system does not
	// promise, so that row asks a stand-in for them; the others let it pick.
	tests := []struct {
		name  string
		start func(*testing.T, ...string) (address, port string)
		flags []string
		// host ends in a prefix that the listen port completes.
		host string
		want string
	}{
		{name: "a -host name", start: startForPort, flags: []string{"-host", "docket.example.ts.net"}, host: "docket.example.ts.net:", want: "a public key"},
		{name: "the ts.net name on the https port with tailnet", start: startOnFourDigitPort, flags: []string{"-tailnet"}, host: "coder.feist-wage.ts.net:3", want: "a public key"},
		{name: "a -host name beside tailnet", start: startForPort, flags: []string{"-tailnet", "-host", "other.example.ts.net"}, host: "other.example.ts.net:", want: "a public key"},
		{name: "a loopback address with tailnet", start: startForPort, flags: []string{"-tailnet"}, host: "127.0.0.1:", want: ""},
		{name: "the ts.net name without tailnet", start: startForPort, host: "coder.feist-wage.ts.net:", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			address, p := tt.start(t, tt.flags...)

			got := boardAt(t, address, tt.host+p)

			require.Equal(t, boardAnswer{200, tt.want}, got, "expected this answer from the board at %s", tt.host+p)
		})
	}
}
