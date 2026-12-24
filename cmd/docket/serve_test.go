package main

// These tests are in package main because serve is unexported and no black-box
// path can make a listener fail or see when serve's goroutines have ended.

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// openListener accepts nothing: Accept returns once the listener is closed.
type openListener struct {
	accepting chan struct{}
	closed    chan struct{}
	accept    func()
	close     func()
}

func newOpenListener() *openListener {
	l := &openListener{accepting: make(chan struct{}), closed: make(chan struct{})}
	l.accept = sync.OnceFunc(func() { close(l.accepting) })
	l.close = sync.OnceFunc(func() { close(l.closed) })
	return l
}

func (l *openListener) Accept() (net.Conn, error) {
	l.accept()
	<-l.closed
	return nil, net.ErrClosed
}

func (l *openListener) Close() error {
	l.close()
	return nil
}

func (l *openListener) Addr() net.Addr { return &net.TCPAddr{} }

// brokenListener fails with err once after is closed.
type brokenListener struct {
	after <-chan struct{}
	err   error
}

func (l *brokenListener) Accept() (net.Conn, error) {
	<-l.after
	return nil, l.err
}

func (l *brokenListener) Close() error { return nil }

func (l *brokenListener) Addr() net.Addr { return &net.TCPAddr{} }

// lingeringListener fails at once, and its Close does not return until release
// is closed. http.Server no longer tracks it by then, so Server.Close does not
// wait for the goroutine that serves it.
type lingeringListener struct {
	closing chan struct{}
	release chan struct{}
	close   func()
}

func newLingeringListener() *lingeringListener {
	l := &lingeringListener{closing: make(chan struct{}), release: make(chan struct{})}
	l.close = sync.OnceFunc(func() { close(l.closing) })
	return l
}

func (l *lingeringListener) Accept() (net.Conn, error) {
	return nil, errors.New("lingering listener")
}

func (l *lingeringListener) Close() error {
	l.close()
	<-l.release
	return nil
}

func (l *lingeringListener) Addr() net.Addr { return &net.TCPAddr{} }

func startServe(t *testing.T, handler http.Handler, listeners ...net.Listener) *running {
	t.Helper()
	return startServeStopping(t, func() {}, handler, listeners...)
}

// startServeStopping is startServe with what serve is to call as it stops.
func startServeStopping(t *testing.T, stopping func(), handler http.Handler, listeners ...net.Listener) *running {
	t.Helper()
	return launch(t, nil, func(ctx context.Context) error {
		return serve(ctx, listeners, handler, stopping)
	})
}

// requireServed waits for an answer from the listener, after which the server
// closes it when it is closed itself.
func requireServed(t *testing.T, ln net.Listener) {
	t.Helper()
	// No connection is kept, so none is left when the test ends.
	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}, Timeout: 5 * time.Second}
	res, err := client.Get("http://" + ln.Addr().String())
	require.NoError(t, err, "expected the listener to be served")
	require.NoError(t, res.Body.Close(), "expected the answer to close")
}

// dialling returns a stopping func that connects to the listener, and where
// each call of it puts how that went.
func dialling(ln net.Listener) (func(), <-chan error) {
	// One place for the one call serve is to make.
	dialled := make(chan error, 1)
	return func() {
		conn, err := net.Dial("tcp", ln.Addr().String())
		if err == nil {
			err = conn.Close()
		}
		dialled <- err
	}, dialled
}

func TestServe_on_cancel_tells_that_it_is_stopping_while_the_listeners_are_still_open(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err, "expected to listen on a free port")
	stopping, dialled := dialling(ln)
	r := startServeStopping(t, stopping, http.NotFoundHandler(), ln)
	requireServed(t, ln)

	stopErr := r.stop(t)

	require.NoError(t, stopErr, "expected serve to return nil on cancel")
	require.Len(t, dialled, 1, "expected serve to have told that it is stopping")
	require.NoError(t, <-dialled, "expected the listener to be open still")
}

func TestServe_on_a_failing_listener_tells_that_it_is_stopping_while_the_others_are_still_open(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err, "expected to listen on a free port")
	stopping, dialled := dialling(ln)
	fail := make(chan struct{})
	broken := &brokenListener{after: fail, err: errors.New("broken listener")}
	r := startServeStopping(t, stopping, http.NotFoundHandler(), ln, broken)
	requireServed(t, ln)

	close(fail)
	serveErr := r.result(t, "expected serve to return when a listener fails")

	require.ErrorIs(t, serveErr, broken.err, "expected serve to return the failing listener's error")
	require.Len(t, dialled, 1, "expected serve to have told that it is stopping")
	require.NoError(t, <-dialled, "expected the other listener to be open still")
}

// requireClosed requires ch to be closed within 5s.
func requireClosed(t *testing.T, ch <-chan struct{}, message string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(5 * time.Second):
		require.FailNow(t, message)
	}
}

func (r *running) hasReturned() bool {
	select {
	case <-r.returned:
		return true
	default:
		return false
	}
}

func TestServe_a_failing_listener_closes_the_other_and_returns_its_own_error(t *testing.T) {
	other := newOpenListener()
	broken := &brokenListener{after: other.accepting, err: errors.New("broken listener")}
	r := startServe(t, http.NotFoundHandler(), other, broken)
	t.Cleanup(other.close)

	err := r.result(t, "expected serve to return when a listener fails")

	require.ErrorIs(t, err, broken.err, "expected serve to return the failing listener's error")
	requireClosed(t, other.closed, "expected the other listener to be closed")
}

func TestServe_returns_only_once_the_goroutine_of_every_listener_has_ended(t *testing.T) {
	lingering := newLingeringListener()
	broken := &brokenListener{after: lingering.closing, err: errors.New("broken listener")}
	release := sync.OnceFunc(func() { close(lingering.release) })
	r := startServe(t, http.NotFoundHandler(), lingering, broken)
	t.Cleanup(release)

	require.Never(t, r.hasReturned, 200*time.Millisecond, 10*time.Millisecond,
		"expected serve not to return while a listener's goroutine is still running")
	release()
	err := r.result(t, "expected serve to return once every listener's goroutine has ended")

	require.ErrorIs(t, err, broken.err, "expected the first error, not a later one")
}

func TestServe_on_cancel_returns_only_once_the_goroutine_of_every_listener_has_ended(t *testing.T) {
	lingering := newLingeringListener()
	release := sync.OnceFunc(func() { close(lingering.release) })
	r := startServe(t, http.NotFoundHandler(), lingering)
	t.Cleanup(release)
	requireClosed(t, lingering.closing, "expected the listener's goroutine to be closing it")

	r.cancel()
	require.Never(t, r.hasReturned, 200*time.Millisecond, 10*time.Millisecond,
		"expected serve not to return while a listener's goroutine is still running")
	release()
	err := r.result(t, "expected serve to return once every listener's goroutine has ended")

	require.NoError(t, err, "expected serve to return nil on cancel")
}

func TestServe_on_cancel_closes_the_connection_of_a_request_in_flight_without_waiting_for_it(t *testing.T) {
	entered := make(chan struct{})
	held := make(chan struct{})
	ended := make(chan struct{})
	handler := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		defer close(ended)
		close(entered)
		<-held
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err, "expected to listen on a free port")
	r := startServe(t, handler, ln)
	release := sync.OnceFunc(func() { close(held) })
	t.Cleanup(release)
	conn, err := net.Dial("tcp", ln.Addr().String())
	require.NoError(t, err, "expected to connect to %s", ln.Addr())
	defer func() { _ = conn.Close() }()
	_, err = io.WriteString(conn, "GET / HTTP/1.1\r\nHost: docket\r\n\r\n")
	require.NoError(t, err, "expected to send a request")
	requireClosed(t, entered, "expected the request to reach the handler")

	stopErr := r.stop(t)
	require.NoError(t, conn.SetReadDeadline(time.Now().Add(5*time.Second)), "expected to set a read deadline")
	_, readErr := conn.Read(make([]byte, 1))
	release()
	requireClosed(t, ended, "expected the handler to end once released")

	require.NoError(t, stopErr, "expected serve to return nil on cancel")
	require.ErrorIs(t, readErr, io.EOF, "expected the client's connection to be closed")
}
