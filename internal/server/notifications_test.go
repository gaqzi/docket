// Black-box budget: the story's black-box tests run in the browser
// (e2e/notifications.spec.ts). These are the server's rules, with a local HTTPS
// server standing in for the push service. The button's states are in
// web/tests, the encryption's exact bytes in internal/push, and what
// script/reports shows of the keys in cmd/reports.
//
// A test that expects no message to a device turns on a second one, waits for
// its message, and only then requires that nothing else arrives.

package server_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"docket/internal/log"
	"docket/internal/server"
	"docket/internal/testsetup"
)

const (
	notifyHost = "docket.example.ts.net"
	// otherHost is allowed as Host, and is a -host name only when a test
	// starts the server with it.
	otherHost = "other.example.ts.net"

	keysAction      = "notifications.keys"
	onAction        = "notifications.on"
	offAction       = "notifications.off"
	forgottenAction = "notifications.forgotten"
)

// pushed is one request the push service received.
type pushed struct {
	path   string
	header http.Header
	body   []byte
}

// pushService stands in for a phone maker's push service. It accepts every
// message unless told otherwise for its path.
type pushService struct {
	srv     *httptest.Server
	got     chan pushed
	release chan struct{}
	mu      sync.Mutex
	status  map[string]int
	hanging map[string]bool
}

func newPushService(t *testing.T) *pushService {
	t.Helper()
	p := &pushService{got: make(chan pushed, 100), release: make(chan struct{}), status: map[string]int{}, hanging: map[string]bool{}}
	p.srv = httptest.NewTLSServer(http.HandlerFunc(p.serve))
	t.Cleanup(p.srv.Close)
	t.Cleanup(func() { close(p.release) })
	return p
}

func (p *pushService) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	p.mu.Lock()
	status, hangs := p.status[r.URL.Path], p.hanging[r.URL.Path]
	p.mu.Unlock()
	p.got <- pushed{path: r.URL.Path, header: r.Header.Clone(), body: body}
	if hangs {
		<-p.release
	}
	if status == 0 {
		status = http.StatusCreated
	}
	w.WriteHeader(status)
}

func (p *pushService) answer(d device, status int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.status[d.path] = status
}

func (p *pushService) hang(d device) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.hanging[d.path] = true
}

// device is a subscription at the push service: its keys and its address.
type device struct {
	*testsetup.Device
	path     string
	endpoint string
}

func (p *pushService) device(t *testing.T, name string) device {
	t.Helper()
	return device{Device: testsetup.NewDevice(t), path: "/device/" + name, endpoint: p.srv.URL + "/device/" + name}
}

func (p *pushService) await(t *testing.T) pushed {
	t.Helper()
	select {
	case got := <-p.got:
		return got
	case <-time.After(5 * time.Second):
		t.Fatal("expected the push service to receive a message within 5s")
		return pushed{}
	}
}

func (p *pushService) requireQuiet(t *testing.T) {
	t.Helper()
	select {
	case got := <-p.got:
		t.Fatalf("expected no further message, got one for %s", got.path)
	case <-time.After(500 * time.Millisecond):
	}
}

// messages waits for one message for each of the devices, requires no other,
// and returns them by path.
func (p *pushService) messages(t *testing.T, devices ...device) map[string]pushed {
	t.Helper()
	got := map[string]pushed{}
	want, paths := []string{}, []string{}
	for _, d := range devices {
		want = append(want, d.path)
		m := p.await(t)
		got[m.path] = m
		paths = append(paths, m.path)
	}
	slices.Sort(want)
	slices.Sort(paths)
	requireEqual(t, want, paths, "one message for each of these devices")
	p.requireQuiet(t)
	return got
}

func withHosts(names ...string) func(*server.Options) {
	return func(o *server.Options) { o.Hosts = names }
}

func withPush(client *http.Client) func(*server.Options) {
	return func(o *server.Options) { o.Push = client }
}

func withStderr(w io.Writer) func(*server.Options) {
	return func(o *server.Options) { o.Stderr = w }
}

// startNotifying starts a server over the log at path, given -host notifyHost
// and the push service's client, and reached at both names on port 4747.
func startNotifying(t *testing.T, path string, p *pushService, set ...func(*server.Options)) *env {
	t.Helper()
	l, err := log.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	fl := &failingLog{Log: l}
	reports := filepath.Join(filepath.Dir(path), "reports")
	srv := httptest.NewUnstartedServer(nil)
	opts := server.Options{Log: fl, URL: docketURL, ReportsDir: reports, Build: reportBuild,
		Addresses: []string{srv.Listener.Addr().String(), notifyHost + ":4747", otherHost + ":4747"},
		Hosts:     []string{notifyHost}, Push: p.srv.Client()}
	for _, change := range set {
		change(&opts)
	}
	h, err := server.New(opts)
	if err != nil {
		t.Fatalf("expected the server to start: %v", err)
	}
	srv.Config.Handler = h
	srv.Start()
	t.Cleanup(srv.Close)
	return &env{t: t, path: path, reports: reports, log: fl, srv: srv}
}

func notifying(t *testing.T, set ...func(*server.Options)) (*env, *pushService) {
	t.Helper()
	p := newPushService(t)
	return startNotifying(t, filepath.Join(t.TempDir(), "log.jsonl"), p, set...), p
}

func (e *env) restartNotifying(p *pushService, set ...func(*server.Options)) *env {
	e.t.Helper()
	e.srv.Close()
	return startNotifying(e.t, e.path, p, set...)
}

// turnRequest is page p1 turning the device on or off at host, as the change.
func turnRequest(host, change string, on bool, endpoint, p256dh, auth string) request {
	keys := map[string]string{}
	if p256dh != "" {
		keys["p256dh"] = p256dh
	}
	if auth != "" {
		keys["auth"] = auth
	}
	body := mustJSON(map[string]any{"on": on, "subscription": map[string]any{"endpoint": endpoint, "expirationTime": nil, "keys": keys}})
	return changed(change, request{method: "POST", path: "/api/notifications", host: host,
		headers: map[string]string{"Content-Type": "application/json", "Docket-Page": "p1"}, body: string(body)})
}

func onRequest(host, change string, d device) request {
	return turnRequest(host+":4747", change, true, d.endpoint, d.P256dh(), d.Auth())
}

func offRequest(change string, d device) request {
	return turnRequest(notifyHost+":4747", change, false, d.endpoint, d.P256dh(), d.Auth())
}

func (e *env) turnOn(change string, d device) {
	e.t.Helper()
	e.requireJSON(`{}`, e.exec(onRequest(notifyHost, change, d)), 200)
}

// ask posts one call of the session with a card for each question.
func (e *env) ask(session, source string, questions ...string) {
	e.t.Helper()
	asks := []ask{}
	for _, q := range questions {
		asks = append(asks, okAsk(q))
	}
	got := e.postCall(okCall(asks...).with(func(c *call) { c.Session, c.Source = session, source }))
	requireEqual(e.t, 200, got.status, "the ask call to be accepted, body "+got.body)
}

type notificationsReply struct {
	Key     string   `json:"key"`
	Devices []string `json:"devices"`
}

type notifyBoard struct {
	Seq           int                 `json:"seq"`
	Notifications *notificationsReply `json:"notifications"`
}

// boardAt is GET /api/board under the Host; blank is the server's own address.
func (e *env) boardAt(host string) notifyBoard {
	e.t.Helper()
	got := e.exec(request{method: "GET", path: "/api/board?since=0", host: host})
	var b notifyBoard
	if err := json.Unmarshal([]byte(got.body), &b); got.status != 200 || err != nil {
		e.t.Fatalf("expected a board, got %d %q", got.status, got.body)
	}
	return b
}

func (e *env) notifications() notificationsReply {
	e.t.Helper()
	b := e.boardAt(notifyHost + ":4747")
	if b.Notifications == nil {
		e.t.Fatal("expected the board at the -host name to carry notifications")
	}
	return *b.Notifications
}

func (e *env) requireDevices(want ...device) {
	e.t.Helper()
	endpoints := []string{}
	for _, d := range want {
		endpoints = append(endpoints, d.endpoint)
	}
	got := slices.Clone(e.notifications().Devices)
	slices.Sort(endpoints)
	slices.Sort(got)
	requireEqual(e.t, endpoints, got, "the board's devices")
}

// awaitDevices waits until the board lists exactly these devices.
func (e *env) awaitDevices(want ...device) {
	e.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for len(e.notifications().Devices) != len(want) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	e.requireDevices(want...)
}

// lines lists the logged lines of the action.
func (e *env) lines(action string) []logged {
	e.t.Helper()
	found := []logged{}
	for _, l := range e.logged() {
		if l.Action == action {
			found = append(found, l)
		}
	}
	return found
}

func awaitText(t *testing.T, b *syncBuffer) string {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for b.String() == "" {
		if time.Now().After(deadline) {
			t.Fatal("expected a line on stderr within 5s")
		}
		time.Sleep(10 * time.Millisecond)
	}
	return b.String()
}

func base64url(t *testing.T, value string) []byte {
	t.Helper()
	raw, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		t.Fatalf("expected base64url without padding, got %q: %v", value, err)
	}
	return raw
}

// read decrypts the message with the device's keys.
func read(t *testing.T, d device, m pushed) map[string]string {
	t.Helper()
	plain, err := d.Decrypt(m.body)
	if err != nil {
		t.Fatalf("expected the device to decrypt its message: %v", err)
	}
	var message map[string]string
	if err := json.Unmarshal(plain, &message); err != nil {
		t.Fatalf("expected a JSON message, got %q", plain)
	}
	return message
}

type claims struct {
	Aud string `json:"aud"`
	Sub string `json:"sub"`
	Exp int64  `json:"exp"`
}

// signedClaims checks the message's VAPID header against the public key the
// device subscribed with and returns the token's claims.
func signedClaims(t *testing.T, m pushed, key string) claims {
	t.Helper()
	params, ok := strings.CutPrefix(m.header.Get("Authorization"), "vapid ")
	values := map[string]string{}
	for _, part := range strings.Split(params, ",") {
		name, value, _ := strings.Cut(strings.TrimSpace(part), "=")
		values[name] = value
	}
	token := strings.Split(values["t"], ".")
	if !ok || len(token) != 3 {
		t.Fatalf("expected Authorization \"vapid t=<token>, k=<key>\", got %q", m.header.Get("Authorization"))
	}
	requireEqual(t, key, values["k"], "the key the message names")
	public, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), base64url(t, key))
	if err != nil {
		t.Fatalf("expected a P-256 public key: %v", err)
	}
	var header struct {
		Alg string `json:"alg"`
	}
	var got claims
	if err := json.Unmarshal(base64url(t, token[0]), &header); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(base64url(t, token[1]), &got); err != nil {
		t.Fatal(err)
	}
	requireEqual(t, "ES256", header.Alg, "the token's algorithm")
	signature := base64url(t, token[2])
	digest := sha256.Sum256([]byte(token[0] + "." + token[1]))
	if len(signature) != 64 || !ecdsa.Verify(public, digest[:], new(big.Int).SetBytes(signature[:32]), new(big.Int).SetBytes(signature[32:])) {
		t.Fatalf("expected the token's signature to verify with the board's key")
	}
	return got
}

func TestServer_the_board_carries_notifications_only_at_a_host_name(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		host  string
		names []string
		want  bool
	}{
		{"at a -host name", notifyHost + ":4747", []string{notifyHost}, true},
		{"at the listener's own address", "", []string{notifyHost}, false},
		{"at a name not given with -host", otherHost + ":4747", []string{notifyHost}, false},
		{"started without -host", notifyHost + ":4747", nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, _ := notifying(t, withHosts(tt.names...))

			got := e.boardAt(tt.host)

			requireEqual(t, tt.want, got.Notifications != nil, "whether the board carries notifications")
		})
	}
}

func TestServer_the_board_gives_a_P256_public_key_and_no_device_before_the_first_press(t *testing.T) {
	t.Parallel()
	e, _ := notifying(t)

	got := e.notifications()

	key := base64url(t, got.Key)
	_, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), key)
	requireEqual(t, []any{65, nil, []string{}}, []any{len(key), err, got.Devices}, "the key's length, its parse error and the devices")
}

func TestServer_the_key_pair_is_logged_once_at_the_first_start_with_a_host_name(t *testing.T) {
	t.Parallel()
	p := newPushService(t)
	before := startNotifying(t, filepath.Join(t.TempDir(), "log.jsonl"), p, withHosts())
	before.ask("s1", "story-1", "Which port?")
	before.answer("c1", "8080")
	without := len(before.lines(keysAction))

	first := before.restartNotifying(p)
	key := first.notifications().Key
	second := first.restartNotifying(p)

	requireEqual(t, []any{0, 1, key}, []any{without, len(second.lines(keysAction)), second.notifications().Key},
		"no keys without -host, then one keys line and the same key after a restart")
}

func TestServer_turning_notifications_on_logs_the_device_and_the_host_and_holds_across_a_restart(t *testing.T) {
	t.Parallel()
	e, p := notifying(t)
	phone := p.device(t, "phone")

	seq := e.changeSeq(onRequest(notifyHost, "p1:1", phone))

	lines := e.lines(onAction)
	requireEqual(t, 1, len(lines), "one "+onAction+" line")
	data := decodeMap(t, string(lines[0].Data))
	requireEqual(t, []any{"p1", "p1:1", "change", true, strconv.Itoa(lines[0].Seq)},
		[]any{lines[0].Session, data["change"], data["format"], strings.Contains(string(lines[0].Data), `"`+notifyHost+`"`), seq},
		"the line's page, change mark and host name, and its seq in Docket-Seq")
	requireEqual(t, lines[0].Seq, e.boardAt(notifyHost+":4747").Seq, "the board's seq to reach the line")
	e.restartNotifying(p).requireDevices(phone)
}

func TestServer_a_resent_turning_on_lands_once(t *testing.T) {
	t.Parallel()
	e, p := notifying(t)
	phone := p.device(t, "phone")

	first := e.changeSeq(onRequest(notifyHost, "p1:1", phone))
	second := e.changeSeq(onRequest(notifyHost, "p1:1", phone))
	e.ask("s1", "story-1", "Which port?")

	requireEqual(t, []any{first, 1}, []any{second, len(e.lines(onAction))}, "the same Docket-Seq and one line")
	p.messages(t, phone)
}

func TestServer_a_device_turned_on_again_gets_one_message(t *testing.T) {
	t.Parallel()
	e, p := notifying(t)
	phone := p.device(t, "phone")

	e.turnOn("p1:1", phone)
	e.turnOn("p1:2", phone)
	e.ask("s1", "story-1", "Which port?")

	e.requireDevices(phone)
	p.messages(t, phone)
}

// hostWithPort gives localhost the server's port, the one it is allowed on.
func (e *env) hostWithPort(host string) string {
	e.t.Helper()
	if host == "localhost" {
		return host + ":" + e.port()
	}
	return host
}

func TestServer_a_refused_turning_on_answers_400_and_logs_nothing(t *testing.T) {
	t.Parallel()
	d := testsetup.NewDevice(t)
	const endpoint = "https://push.invalid/device/1"
	at := notifyHost + ":4747"
	offCurve := base64.RawURLEncoding.EncodeToString(append([]byte{4}, make([]byte, 64)...))
	auth := func(length int) string { return base64.RawURLEncoding.EncodeToString(make([]byte, length)) }
	const onlyAt = "notifications can be turned on only at a -host name or, with -tailnet, docket's own .ts.net name, not "
	tests := []struct {
		name                         string
		host, endpoint, p256dh, auth string
		names                        []string
		wantError                    string
	}{
		{"an address that is not https", at, "http://push.invalid/device/1", d.P256dh(), d.Auth(), []string{notifyHost}, ""},
		{"no p256dh key", at, endpoint, "", d.Auth(), []string{notifyHost}, ""},
		{"no auth key", at, endpoint, d.P256dh(), "", []string{notifyHost}, ""},
		{"a p256dh that is no P-256 point", at, endpoint, offCurve, d.Auth(), []string{notifyHost}, ""},
		{"an auth of 15 bytes", at, endpoint, d.P256dh(), auth(15), []string{notifyHost}, ""},
		{"an auth of 17 bytes", at, endpoint, d.P256dh(), auth(17), []string{notifyHost}, ""},
		{"from localhost", "localhost", endpoint, d.P256dh(), d.Auth(), []string{notifyHost}, onlyAt + `"localhost"`},
		{"from a name not given with -host", otherHost + ":4747", endpoint, d.P256dh(), d.Auth(), []string{notifyHost}, onlyAt + `"other.example.ts.net"`},
		{"on a server started without -host", at, endpoint, d.P256dh(), d.Auth(), nil, onlyAt + `"docket.example.ts.net"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, _ := notifying(t, withHosts(tt.names...))
			before := e.logged()
			got := e.exec(turnRequest(e.hostWithPort(tt.host), "p1:1", true, tt.endpoint, tt.p256dh, tt.auth))

			e.requireRefused(got, 400, tt.wantError)
			requireEqual(t, before, e.logged(), "nothing logged")
		})
	}
}

func TestServer_one_call_of_asks_sends_one_message_with_their_count_source_and_first_question(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		source    string
		questions []string
		want      map[string]string
	}{
		{"three asks", "review-reports", []string{"Which port?", "Which host?", "Which log?"},
			map[string]string{"title": "3 asks from review-reports", "body": "Which port?"}},
		{"one ask, its source and question as long as allowed and of characters HTML escapes",
			strings.Repeat("&", 200), []string{strings.Repeat("<", 500)},
			map[string]string{"title": "1 ask from " + strings.Repeat("&", 200), "body": strings.Repeat("<", 500)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, p := notifying(t)
			phone := p.device(t, "phone")
			e.turnOn("p1:1", phone)

			e.ask("s1", tt.source, tt.questions...)

			got := p.messages(t, phone)[phone.path]
			requireEqual(t, tt.want, read(t, phone, got), "the message the device reads")
		})
	}
}

func TestServer_a_message_is_signed_and_marked_urgent_and_kept_for_a_day(t *testing.T) {
	t.Parallel()
	e, p := notifying(t)
	phone := p.device(t, "phone")
	e.turnOn("p1:1", phone)

	e.ask("s1", "story-1", "Which port?")
	got := p.await(t)

	requireEqual(t, []string{"86400", "high", "aes128gcm"},
		[]string{got.header.Get("TTL"), got.header.Get("Urgency"), got.header.Get("Content-Encoding")}, "TTL, Urgency and Content-Encoding")
	token := signedClaims(t, got, e.notifications().Key)
	sub, err := url.Parse(token.Sub)
	if err != nil {
		t.Fatalf("expected sub to be an address, got %q", token.Sub)
	}
	left := time.Until(time.Unix(token.Exp, 0))
	requireEqual(t, []any{p.srv.URL, "https", notifyHost, true},
		[]any{token.Aud, sub.Scheme, sub.Hostname(), left > 0 && left <= 24*time.Hour},
		"the push service's origin as aud, docket's own https address as sub, and an expiry within a day")
}

func TestServer_each_message_has_its_own_salt_and_sender_key_but_not_its_own_token(t *testing.T) {
	t.Parallel()
	e, p := notifying(t)
	phone := p.device(t, "phone")
	e.turnOn("p1:1", phone)

	e.ask("s1", "story-1", "Which port?")
	sent := p.await(t)
	e.ask("s1", "story-1", "Which port?")
	again := p.await(t)

	requireEqual(t, sent.header.Get("Authorization"), again.header.Get("Authorization"), "one token for both asks")
	first, second := sent.body, again.body
	if len(first) < 86 || len(second) < 86 {
		t.Fatalf("expected two messages with their headers, got %d and %d bytes", len(first), len(second))
	}
	requireEqual(t, []bool{false, false},
		[]bool{string(first[:16]) == string(second[:16]), string(first[21:86]) == string(second[21:86])},
		"neither the salt nor the sender key used twice")
}

func TestServer_a_device_turned_off_at_any_allowed_name_gets_nothing_while_another_still_does(t *testing.T) {
	t.Parallel()
	e, p := notifying(t)
	phone, tablet := p.device(t, "phone"), p.device(t, "tablet")
	e.turnOn("p1:1", phone)
	e.turnOn("p1:2", tablet)

	e.requireJSON(`{}`, e.exec(turnRequest(otherHost+":4747", "p1:3", false, phone.endpoint, "", "")), 200)
	e.ask("s1", "story-1", "Which port?")

	got := p.messages(t, tablet)[tablet.path]
	requireEqual(t, "Which port?", read(t, tablet, got)["body"], "the second device's own message")
	requireEqual(t, 1, len(e.lines(offAction)), "one "+offAction+" line")
	restarted := e.restartNotifying(p)
	restarted.requireDevices(tablet)
	restarted.ask("s1", "story-1", "Which host?")
	p.messages(t, tablet)
}

func TestServer_a_device_the_push_service_no_longer_knows_is_forgotten(t *testing.T) {
	t.Parallel()
	for _, status := range []int{http.StatusNotFound, http.StatusGone} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			t.Parallel()
			e, p := notifying(t)
			gone, witness := p.device(t, "gone"), p.device(t, "witness")
			p.answer(gone, status)
			e.turnOn("p1:1", gone)
			e.turnOn("p1:2", witness)

			e.ask("s1", "story-1", "Which port?")
			p.messages(t, gone, witness)
			e.awaitDevices(witness)
			restarted := e.restartNotifying(p)
			restarted.ask("s2", "story-2", "Which host?")

			p.messages(t, witness)
			restarted.requireDevices(witness)
			lines := restarted.lines(forgottenAction)
			requireEqual(t, 1, len(lines), "one "+forgottenAction+" line")
			requireEqual(t, "s1", lines[0].Session, "the session whose ask was being sent")
		})
	}
}

func TestServer_a_refused_send_is_written_to_stderr_and_not_tried_again(t *testing.T) {
	t.Parallel()
	for _, status := range []int{http.StatusForbidden, http.StatusInternalServerError} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			t.Parallel()
			stderr := &syncBuffer{}
			e, p := notifying(t, withStderr(stderr))
			phone := p.device(t, "phone")
			p.answer(phone, status)
			e.turnOn("p1:1", phone)

			e.ask("s1", "story-1", "Which port?")

			p.messages(t, phone)
			line := awaitText(t, stderr)
			requireEqual(t, []bool{true, false},
				[]bool{strings.Contains(line, strconv.Itoa(status)), strings.Contains(line, http.StatusText(status))},
				"the status's number on stderr and not the push service's text for it, in "+line)
			e.requireDevices(phone)
			requireEqual(t, 0, len(e.lines(forgottenAction)), "no device forgotten")
		})
	}
}

// The default client does not trust the test server's certificate.
func TestServer_the_default_client_without_Options_Push_sends_and_a_failure_is_written_to_stderr(t *testing.T) {
	t.Parallel()
	stderr := &syncBuffer{}
	e, p := notifying(t, withPush(nil), withStderr(stderr))
	phone := p.device(t, "phone")
	e.turnOn("p1:1", phone)

	e.ask("s1", "story-1", "Which port?")

	awaitText(t, stderr)
	e.requireDevices(phone)
}

// failingTransport fails every request with the error.
type failingTransport struct{ err error }

func (f failingTransport) RoundTrip(*http.Request) (*http.Response, error) { return nil, f.err }

func TestServer_the_text_of_a_failed_send_reaches_stderr_escaped_and_cut_short(t *testing.T) {
	t.Parallel()
	stderr := &syncBuffer{}
	remote := errors.New("bad reply \x1b[2J\rforged" + strings.Repeat("x", 1<<20))
	e, p := notifying(t, withStderr(stderr), withPush(&http.Client{Transport: failingTransport{remote}}))
	e.turnOn("p1:1", p.device(t, "phone"))

	e.ask("s1", "story-1", "Which port?")

	line := strings.TrimSuffix(awaitText(t, stderr), "\n")
	requireEqual(t, []bool{false, true, true},
		[]bool{strings.ContainsAny(line, "\x1b\r\n"), strings.Contains(line, `bad reply \x1b[2J\rforged`), len(line) < 1024},
		fmt.Sprintf("no control byte on stderr, the text escaped and under 1024 bytes, in %d bytes starting %.200q", len(line), line))
}

func TestServer_a_push_service_that_never_answers_holds_up_neither_the_ask_nor_the_board(t *testing.T) {
	t.Parallel()
	e, p := notifying(t)
	phone := p.device(t, "phone")
	p.hang(phone)
	e.turnOn("p1:1", phone)

	posted := e.within(time.Second, "the ask", func() (reply, error) { return e.tryPost("s1", "story-1", "Which port?") })
	p.await(t)
	board := e.within(time.Second, "the board", e.tryBoard)

	requireEqual(t, []any{200, true}, []any{posted.status, strings.Contains(board.body, "Which port?")}, "the ask answered and on the board")
}

// deadlines records how long each request it carries may take.
type deadlines struct {
	next http.RoundTripper
	left chan time.Duration
}

func (d deadlines) RoundTrip(r *http.Request) (*http.Response, error) {
	var left time.Duration
	if at, ok := r.Context().Deadline(); ok {
		left = time.Until(at)
	}
	d.left <- left
	return d.next.RoundTrip(r)
}

func TestServer_a_send_is_limited_to_10_seconds(t *testing.T) {
	t.Parallel()
	p := newPushService(t)
	recorder := deadlines{next: p.srv.Client().Transport, left: make(chan time.Duration, 1)}
	e := startNotifying(t, filepath.Join(t.TempDir(), "log.jsonl"), p, withPush(&http.Client{Transport: recorder}))
	phone := p.device(t, "phone")
	e.turnOn("p1:1", phone)

	e.ask("s1", "story-1", "Which port?")
	p.await(t)

	left := <-recorder.left
	if left <= 8*time.Second || left > 10*time.Second {
		t.Fatalf("expected the send to have a limit of 10s, got %v left", left)
	}
}

func TestServer_a_device_is_sent_to_only_when_its_host_name_is_given_at_this_start(t *testing.T) {
	t.Parallel()
	e, p := notifying(t)
	phone, witness := p.device(t, "phone"), p.device(t, "witness")
	e.turnOn("p1:1", phone)

	copied := e.restartNotifying(p, withHosts(otherHost))
	copied.requireJSON(`{}`, copied.exec(onRequest(otherHost, "p1:2", witness)), 200)
	copied.ask("s1", "story-1", "Which port?")

	p.messages(t, witness)
}

func TestServer_started_without_a_host_name_sends_nothing(t *testing.T) {
	t.Parallel()
	e, p := notifying(t)
	e.turnOn("p1:1", p.device(t, "phone"))

	copied := e.restartNotifying(p, withHosts())
	copied.ask("s1", "story-1", "Which port?")

	p.requireQuiet(t)
}

// privateStart returns the first 16 bytes of the private key in a keys line's
// data.
func privateStart(t *testing.T, data []byte) string {
	t.Helper()
	var keys struct {
		Private string `json:"private"`
	}
	if err := json.Unmarshal(data, &keys); err != nil || len(keys.Private) < 16 {
		t.Fatalf("expected the keys line to hold a private key, got %s", data)
	}
	return keys.Private[:16]
}

func requireNoSecret(t *testing.T, secret, where, text string) {
	t.Helper()
	if strings.Contains(text, secret) {
		t.Fatalf("expected no private key in %s, got %q", where, text)
	}
}

func (e *env) keysData() []byte {
	e.t.Helper()
	lines := e.lines(keysAction)
	requireEqual(e.t, 1, len(lines), "one "+keysAction+" line")
	return lines[0].Data
}

func TestServer_no_answer_report_or_stderr_line_carries_the_private_key(t *testing.T) {
	t.Parallel()
	stderr := &syncBuffer{}
	e, p := notifying(t, withStderr(stderr))
	phone := p.device(t, "phone")
	p.answer(phone, http.StatusInternalServerError)
	at := notifyHost + ":4747"
	get := func(host, path string) string {
		return e.exec(request{method: "GET", path: path, host: host}).body
	}
	seen := map[string]string{}

	seen["the reply to turning on"] = e.exec(onRequest(notifyHost, "p1:1", phone)).body
	seen["the reply to the ask"] = e.post("s1", "story-1", "Which port?").body
	p.await(t)
	seen["stderr"] = awaitText(t, stderr)
	seen["the reply to turning off"] = e.exec(offRequest("p1:2", phone)).body
	seen["the reply to a report"] = e.fileReport(text("look"), page(pageJSON)).body
	seen["the report read back"] = get(at, "/api/reports/r1")
	seen["the board"] = get(at, "/api/board?since=0")
	seen["the board at its own address"] = get("", "/api/board")
	seen["the page"] = get(at, "/")
	seen["the metrics"] = get(at, "/metrics")
	err := filepath.WalkDir(e.reports, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := os.ReadFile(path)
		seen[path] = string(raw)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	hidden := privateStart(t, e.keysData())
	for where, got := range seen {
		requireNoSecret(t, hidden, where, got)
	}
}

// unwritableKeys refuses every write and keeps the data it was asked to write.
type unwritableKeys struct {
	*log.Log
	tried []byte
}

func (u *unwritableKeys) Append(_, _ string, data any) (log.Line, error) {
	u.tried = mustJSON(data)
	return log.Line{}, errors.New("disk full")
}

func TestServer_a_key_pair_that_cannot_be_written_is_in_neither_the_error_nor_stderr(t *testing.T) {
	t.Parallel()
	l, err := log.Open(filepath.Join(t.TempDir(), "log.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	unwritable := &unwritableKeys{Log: l}
	stderr := &syncBuffer{}

	_, err = server.New(server.Options{Log: unwritable, ReportsDir: t.TempDir(), Hosts: []string{notifyHost}, Stderr: stderr})

	if unwritable.tried == nil {
		t.Fatal("expected the key pair to be written at the start")
	}
	requireNoSecret(t, privateStart(t, unwritable.tried), "the error and stderr", errorText(err)+stderr.String())
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func TestServer_a_keys_line_that_cannot_be_used_is_not_quoted_in_the_error_or_on_stderr(t *testing.T) {
	t.Parallel()
	e, p := notifying(t)
	hidden := privateStart(t, e.keysData())
	e.srv.Close()
	// No base64 has a "!", so the key cannot be decoded.
	writeFile(t, e.path, strings.Replace(e.readFile(e.path), `"private":"`, `"private":"!`, 1))
	l, err := log.Open(e.path)
	if err != nil {
		t.Fatal(err)
	}
	stderr := &syncBuffer{}

	_, err = server.New(server.Options{Log: l, ReportsDir: e.reports, Hosts: []string{notifyHost}, Push: p.srv.Client(), Stderr: stderr})

	requireNoSecret(t, hidden, "the error and stderr", errorText(err)+stderr.String())
}

func TestServer_serves_the_service_worker_as_JavaScript(t *testing.T) {
	t.Parallel()
	e := fresh(t)
	want, err := os.ReadFile("../../web/sw.js")
	if err != nil {
		t.Fatalf("expected the service worker's source: %v", err)
	}

	got, header := e.get("/sw.js")

	requireEqual(t, []any{200, "text/javascript; charset=utf-8", string(want)},
		[]any{got.status, header.Get("Content-Type"), got.body}, "the status, content type and body of /sw.js")
}
