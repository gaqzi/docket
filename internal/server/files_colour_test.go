// The replies of a coloured file as they go over the wire. A file read with its
// tokens is the happy path; a slow reader, which a reply too large to write in
// time cuts off, is the unhappy one. The encoding is a table; the size cap is
// the small files that keep their tokens, the reply at the limit, the replies
// past it and a large file whose coloured reply is smaller than its plain one.
// A file that takes over the server's colour limit is plain.

package server_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/server"
)

// colourLimit is how long the file tests' server may take to colour a file, far
// longer than a loaded machine needs.
const colourLimit = time.Minute

// crlfCartText is a Go file whose lines end in CRLF, and whose comment holds a
// letter outside ASCII and one outside the Basic Multilingual Plane.
const crlfCartText = "package cart\r\n\r\n// Crème 🛒\r\n"

// callsText is a Go file of the given number of calls and a last comment of pad
// letters. Without gzip its coloured reply, at web/cart.go, is 16384 bytes for
// 500 calls and 164 letters, and a byte more for each further letter.
func callsText(calls, pad int) string {
	return "package cart\n\nfunc f() {\n" + strings.Repeat("\tg()\n", calls) + "}\n// " + strings.Repeat("a", pad) + "\n"
}

// wireReply is a file reply as it went over the wire, with its body unpacked.
type wireReply struct {
	status   int
	encoding string
	body     string
}

// openAccepting reads the file with the Accept-Encoding header, when it is not
// empty, and adds none of its own.
func (f *fileEnv) openAccepting(session, path, accept string) wireReply {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(f.t.Context(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", f.srv.URL+filesURL(session, path), nil)
	require.NoError(f.t, err, "expected a request for %s", path)
	req.Header.Set("Docket-Page", "p1")
	if accept != "" {
		req.Header.Set("Accept-Encoding", accept)
	}
	transport := ownTransport(f.t, f.srv)
	transport.DisableCompression = true
	defer transport.CloseIdleConnections()
	res, err := transport.RoundTrip(req)
	require.NoError(f.t, err, "expected %s to be answered", path)
	defer func() { _ = res.Body.Close() }()
	wire, err := io.ReadAll(res.Body)
	require.NoError(f.t, err, "expected the whole reply for %s", path)
	encoding := res.Header.Get("Content-Encoding")

	return wireReply{status: res.StatusCode, encoding: encoding, body: unpacked(f.t, encoding, wire)}
}

// unpacked is the body sent with the Content-Encoding.
func unpacked(t *testing.T, encoding string, wire []byte) string {
	t.Helper()
	if encoding != "gzip" {
		return string(wire)
	}
	r, err := gzip.NewReader(bytes.NewReader(wire))
	require.NoError(t, err, "expected a gzip body")
	defer func() { _ = r.Close() }()
	body, err := io.ReadAll(r)
	require.NoError(t, err, "expected a whole gzip body")

	return string(body)
}

func TestFiles_a_go_file_is_answered_with_its_tokens_as_classes_and_UTF_16_lengths(t *testing.T) {
	t.Parallel()
	f := startFiles(t)
	shop := f.project("shop")
	f.put(shop, "web/cart.go", crlfCartText)
	f.ask("s1", shop)

	got := f.openAccepting("s1", "web/cart.go", "gzip")

	require.Equal(t, "gzip", got.encoding, "expected the reply compressed")
	f.requireJSON(`{"path":"web/cart.go","kind":"text","text":`+jsonString(t, crlfCartText)+`,
		"tokens":[["kn",7],["w",1],["nx",4],["w",4],["c1",11],["w",2]]}`,
		reply{status: got.status, body: got.body}, 200)
}

func TestServer_Close_leaves_a_go_file_asked_for_afterwards_plain(t *testing.T) {
	t.Parallel()
	f := startFiles(t)
	shop := f.project("shop")
	f.put(shop, "web/cart.go", cartText)
	f.ask("s1", shop)

	f.stop()
	got := f.openAccepting("s1", "web/cart.go", "")

	f.requireJSON(`{"path":"web/cart.go","kind":"text","text":`+jsonString(t, cartText)+`}`, reply{status: got.status, body: got.body}, 200)
}

func TestFiles_a_text_reply_is_gzipped_only_for_a_request_that_accepts_gzip(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		accept string
		want   string
	}{
		{"gzip is compressed", "gzip", "gzip"},
		{"gzip among others is compressed", "deflate, gzip, br", "gzip"},
		{"gzip with a weight above nought is compressed", "gzip;q=0.5", "gzip"},
		{"gzip refused with q=0 is not compressed", "gzip;q=0", ""},
		{"other encodings alone are not compressed", "br", ""},
		{"no Accept-Encoding is not compressed", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := startFiles(t)
			shop := f.project("shop")
			f.put(shop, "web/cart.txt", cartText)
			f.ask("s1", shop)

			got := f.openAccepting("s1", "web/cart.txt", tt.accept)

			require.Equal(t, tt.want, got.encoding, "expected the Content-Encoding")
			f.requireJSON(`{"path":"web/cart.txt","kind":"text","text":`+jsonString(t, cartText)+`}`, reply{status: got.status, body: got.body}, 200)
		})
	}
}

func TestFiles_a_small_go_file_is_answered_with_its_tokens_though_colouring_grows_the_reply(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		accept string
	}{
		{"for a request that accepts gzip", "gzip"},
		{"for a request with no Accept-Encoding", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := startFiles(t)
			shop := f.project("shop")
			f.put(shop, "web/cart.go", cartText)
			f.ask("s1", shop)

			got := f.openAccepting("s1", "web/cart.go", tt.accept)

			f.requireJSON(`{"path":"web/cart.go","kind":"text","text":`+jsonString(t, cartText)+`,
				"tokens":[["kn",7],["w",1],["nx",4],["w",2],["c1",24],["w",1]]}`,
				reply{status: got.status, body: got.body}, 200)
		})
	}
}

func TestFiles_a_coloured_reply_of_16_KiB_keeps_its_tokens(t *testing.T) {
	t.Parallel()
	f := startFiles(t)
	shop := f.project("shop")
	f.put(shop, "web/cart.go", callsText(500, 164))
	f.ask("s1", shop)

	got := f.openAccepting("s1", "web/cart.go", "")

	var body struct {
		Tokens []jsontext.Value `json:"tokens"`
	}
	require.NoError(t, json.Unmarshal([]byte(got.body), &body), "expected a JSON reply")
	require.Equal(t, []any{16384, true}, []any{len(got.body), len(body.Tokens) > 0}, "expected a reply of 16384 bytes, with tokens")
}

func TestFiles_the_tokens_are_left_out_of_a_reply_they_grow_past_16_KiB(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		content string
		accept  string
	}{
		{"a coloured reply of 16385 bytes", callsText(500, 165), ""},
		{"a longer file for a request that refuses gzip", callsText(1000, 0), "gzip;q=0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := startFiles(t)
			shop := f.project("shop")
			f.put(shop, "web/cart.go", tt.content)
			f.ask("s1", shop)

			start := time.Now()
			got := f.openAccepting("s1", "web/cart.go", tt.accept)
			elapsed := time.Since(start)

			require.Less(t, elapsed, colourLimit, "expected a reply before colouring could have timed out")
			f.requireJSON(`{"path":"web/cart.go","kind":"text","text":`+jsonString(t, tt.content)+`}`, reply{status: got.status, body: got.body}, 200)
		})
	}
}

func TestFiles_a_go_file_that_takes_over_the_servers_colour_limit_is_answered_plain(t *testing.T) {
	t.Parallel()
	text := callsText(500, 164)
	f := startFilesOn(t, httptest.NewTestServer(t, nil), 5*time.Second, nil, server.WithColourLimit(time.Nanosecond))
	shop := f.project("shop")
	f.put(shop, "web/cart.go", text)
	f.ask("s1", shop)

	got := f.openAccepting("s1", "web/cart.go", "")

	f.requireJSON(`{"path":"web/cart.go","kind":"text","text":`+jsonString(t, text)+`}`, reply{status: got.status, body: got.body}, 200)
}

// randomCommentText is a Go file with one comment of 48 KiB of random characters
// from a fixed seed, which gzip cannot shrink far.
func randomCommentText() string {
	r := rand.New(rand.NewPCG(1, 2))
	comment := make([]byte, 48<<10)
	for i := range comment {
		comment[i] = byte('0' + r.IntN(75))
	}

	return "package cart\n\n// " + string(comment) + "\n"
}

// Gzipped, the coloured reply is about 40 KB, past 16 KiB; the plain reply
// without gzip is about 56 KB.
func TestFiles_a_large_go_file_keeps_its_tokens_when_gzipped_they_are_smaller_than_the_plain_reply(t *testing.T) {
	t.Parallel()
	text := randomCommentText()
	f := startFiles(t)
	shop := f.project("shop")
	f.put(shop, "web/cart.go", text)
	f.ask("s1", shop)

	got := f.openAccepting("s1", "web/cart.go", "gzip")

	var body struct {
		Text   string           `json:"text"`
		Tokens []jsontext.Value `json:"tokens"`
	}
	require.NoError(t, json.Unmarshal([]byte(got.body), &body), "expected a JSON reply")
	require.Equal(t, []any{"gzip", true, true}, []any{got.encoding, body.Text == text, len(body.Tokens) > 0}, "expected gzip, the whole text and tokens")
}

// busyGoText is a Go file of about 10 KiB with many short tokens, its names and
// numbers varied so that it does not compress to next to nothing.
func busyGoText() string {
	var b strings.Builder
	b.WriteString("package cart\n\nfunc total() {\n")
	for i := uint32(1); b.Len() < 10<<10; i++ {
		h := i * 2654435761
		fmt.Fprintf(&b, "\tn%x = add(n%x, %d) // %x\n", h>>20, h&0xfff, h%9973, h)
	}
	b.WriteString("}\n")

	return b.String()
}

// smallBuffers shrinks the send buffer of each connection the server takes, so
// that a reply does not fit in the kernel's buffers.
func smallBuffers(t *testing.T, srv *httptest.Server) {
	t.Helper()

	srv.Config.ConnState = func(c net.Conn, state http.ConnState) {
		if state != http.StateNew {
			return
		}
		conn, ok := c.(*net.TCPConn)
		if !ok {
			t.Errorf("expected a TCP connection, got %T", c)
			return
		}
		if err := conn.SetWriteBuffer(4 << 10); err != nil {
			t.Errorf("expected to shrink the send buffer: %v", err)
		}
	}
}

// chunksPerSecond is how many pieces a second a slow reader takes a reply in.
const chunksPerSecond = 20

// readSlowly reads the file accepting gzip, through a small receive buffer at a
// steady bytesPerSecond, and gives the unpacked body.
func (f *fileEnv) readSlowly(session, path string, bytesPerSecond int) string {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(f.t.Context(), 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", f.srv.URL+filesURL(session, path), nil)
	require.NoError(f.t, err, "expected a request for %s", path)
	req.Header.Set("Docket-Page", "p1")
	req.Header.Set("Accept-Encoding", "gzip")
	dialer := net.Dialer{Control: func(_, _ string, c syscall.RawConn) error {
		var setErr error
		if err := c.Control(func(fd uintptr) {
			setErr = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_RCVBUF, 4<<10)
		}); err != nil {
			return err
		}
		return setErr
	}}
	transport := &http.Transport{DisableCompression: true, DialContext: dialer.DialContext}
	defer transport.CloseIdleConnections()
	start := time.Now()
	res, err := transport.RoundTrip(req)
	require.NoError(f.t, err, "expected %s to be answered", path)
	defer func() { _ = res.Body.Close() }()
	// One chunk a tick: the ticker waits for nothing, it only sets the read rate.
	ticker := time.NewTicker(time.Second / chunksPerSecond)
	defer ticker.Stop()
	var wire bytes.Buffer
	for {
		_, err := io.CopyN(&wire, res.Body, int64(bytesPerSecond/chunksPerSecond))
		if errors.Is(err, io.EOF) {
			break
		}
		require.NoError(f.t, err, "expected the whole reply, got %d bytes in %v", wire.Len(), time.Since(start))
		<-ticker.C
	}

	return unpacked(f.t, res.Header.Get("Content-Encoding"), wire.Bytes())
}

// At 8 KB a second the plain, uncompressed reply of about 11 KB takes under a
// second and a half, well within the 3 s the server gives a write; the coloured
// one uncompressed, about 45 KB, does not get through in that time.
func TestFiles_a_slow_but_steady_reader_gets_the_whole_of_a_coloured_file(t *testing.T) {
	t.Parallel()
	text := busyGoText()
	// A real port: in memory the connection's buffer has no limit by default, so
	// a reply of any size is written at once. A socket's small buffers make the
	// server wait for a slow client, so that a reply sent too large would miss
	// the write deadline.
	srv := httptest.NewUnstartedServer(nil)
	smallBuffers(t, srv)
	f := startFilesOn(t, srv, 5*time.Second, nil)
	shop := f.project("shop")
	f.put(shop, "web/total.go", text)
	f.ask("s1", shop)

	wire := f.readSlowly("s1", "web/total.go", 8_000)

	var got struct {
		Text   string           `json:"text"`
		Tokens []jsontext.Value `json:"tokens"`
	}
	require.NoError(t, json.Unmarshal([]byte(wire), &got), "expected a JSON reply")
	require.Equal(t, []any{true, true}, []any{got.Text == text, len(got.Tokens) > 0}, "expected the whole text, with tokens")
}
