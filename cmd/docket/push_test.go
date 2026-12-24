package main

// This test is in package main to run docket through run, in process, with a
// push service that only this machine has.

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// pushService listens as a device's push service: it hangs up on every
// connection and signals the first on the channel it returns.
func pushService(t *testing.T) (string, <-chan struct{}) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err, "expected to listen as the push service")
	// One place for the one signal, so no send blocks.
	reached := make(chan struct{}, 1)
	var accepting sync.WaitGroup
	accepting.Go(func() {
		for {
			conn, err := ln.Accept()
			if errors.Is(err, net.ErrClosed) {
				return
			}
			if err != nil {
				t.Errorf("expected to accept as the push service: %v", err)
				return
			}
			select {
			case reached <- struct{}{}:
			default:
			}
			_ = conn.Close()
		}
	})
	t.Cleanup(func() {
		_ = ln.Close()
		accepting.Wait()
	})
	return "https://" + ln.Addr().String() + "/push", reached
}

// turnOnDevice turns notifications on at host for a device of the endpoint.
func turnOnDevice(t *testing.T, base, host, endpoint string) {
	t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	require.NoError(t, err, "expected to make the device's key")
	encode := base64.RawURLEncoding.EncodeToString
	body, err := json.Marshal(map[string]any{"on": true, "subscription": map[string]any{"endpoint": endpoint,
		"keys": map[string]string{"p256dh": encode(key.PublicKey().Bytes()), "auth": encode(make([]byte, 16))}}})
	require.NoError(t, err, "expected the subscription to marshal")
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, base+"/api/notifications", strings.NewReader(string(body)))
	require.NoError(t, err, "expected a request to turn notifications on")
	req.Host = host
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Docket-Page", "p1")
	got := doAnswer(req)
	require.Equal(t, httpAnswer{http.StatusOK, `{}`}, got, "expected notifications to be turned on at %s", host)
}

func TestRun_with_a_host_name_reaches_the_push_service_of_a_device_when_asks_are_posted(t *testing.T) {
	endpoint, reached := pushService(t)
	r := start(t, loopbackOnly, "-listen", "127.0.0.1", "-port", "0", "-host", "docket.example")
	port := r.waitForPort(t)
	base := "http://127.0.0.1:" + port
	turnOnDevice(t, base, "docket.example:"+port, endpoint)

	postAsk(t, base, "s1", "/work/shop")

	requireClosed(t, reached, "expected docket to connect to the device's push service")
	// The push service hung up, so the send ends with a report.
	require.Eventually(t, func() bool {
		return strings.Contains(r.stderr.String(), "cannot notify a device of the asks of session s1: ")
	}, 5*time.Second, 10*time.Millisecond, "expected the failed send on stderr, got %q", r.stderr)
}
