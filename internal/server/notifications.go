package server

import (
	"bytes"
	"cmp"
	"context"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"docket/internal/errout"
	"docket/internal/logline"
	"docket/internal/push"
	"docket/internal/request"
)

// sendTimeout limits each message to a push service.
const sendTimeout = 10 * time.Second

// sendErrorLimit is how much of a failed send's error reaches stderr, in
// characters, counted before escaping.
const sendErrorLimit = 500

// notificationsReply is what the board tells a page that can turn notifications
// on: the public key to subscribe with and the addresses of the devices they
// are on for.
type notificationsReply struct {
	Key     string   `json:"key"`
	Devices []string `json:"devices"`
}

// signingKey returns the key that signs messages: the one the log holds, or a
// new one written to it. No error quotes the key.
func (s *server) signingKey() (*ecdsa.PrivateKey, error) {
	if held := s.board.Notification.Key(); held != "" {
		raw, err := base64.RawURLEncoding.DecodeString(held)
		if err != nil {
			return nil, fmt.Errorf("cannot read the signing key of the log: %w", err)
		}
		key, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), raw)
		if err != nil {
			return nil, fmt.Errorf("cannot read the signing key of the log: %w", err)
		}
		return key, nil
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("cannot make the signing key: %w", err)
	}
	raw, err := key.Bytes()
	if err != nil {
		return nil, fmt.Errorf("cannot encode the signing key: %w", err)
	}
	if _, err := s.record("", logline.ActionKeys, logline.SigningKey{Private: base64.RawURLEncoding.EncodeToString(raw)}); err != nil {
		return nil, fmt.Errorf("cannot log the signing key: %w", err)
	}
	return key, nil
}

// hostName returns the name of the request's Host, and whether it is a name that
// notifies.
func (s *server) hostName(r *http.Request) (string, bool) {
	name, _, err := net.SplitHostPort(r.Host)
	if err != nil {
		name = r.Host
	}
	name = strings.ToLower(name)
	return name, s.hosts[name]
}

// notifications returns what the board tells a page at a name that notifies. The
// caller holds s.mu.
func (s *server) notifications() (*notificationsReply, error) {
	public, err := s.signer.PublicKey.Bytes()
	if err != nil {
		return nil, fmt.Errorf("cannot encode the public key: %w", err)
	}
	reply := &notificationsReply{Key: base64.RawURLEncoding.EncodeToString(public), Devices: []string{}}
	for _, d := range s.board.Notification.List() {
		reply.Devices = append(reply.Devices, d.Endpoint)
	}
	return reply, nil
}

// notificationRequest is the body of POST /api/notifications.
type notificationRequest struct {
	On           bool `json:"on"`
	Subscription struct {
		Endpoint string `json:"endpoint"`
		Keys     struct {
			P256dh string `json:"p256dh"`
			Auth   string `json:"auth"`
		} `json:"keys"`
	} `json:"subscription"`
}

// firstViolation returns the text of the first rule the request breaks, or "".
// Turning off needs only the address.
func (r notificationRequest) firstViolation() string {
	sub := r.Subscription
	if sub.Endpoint == "" {
		return "subscription needs an endpoint"
	}
	if !r.On {
		return ""
	}
	if u, err := url.Parse(sub.Endpoint); err != nil || u.Scheme != "https" || u.Host == "" {
		return fmt.Sprintf("subscription.endpoint is %q; it must be an https address", sub.Endpoint)
	}
	point, decodeErr := base64.RawURLEncoding.DecodeString(sub.Keys.P256dh)
	if _, err := ecdh.P256().NewPublicKey(point); decodeErr != nil || err != nil {
		return "subscription.keys.p256dh must be a P-256 point in unpadded base64url"
	}
	if auth, err := base64.RawURLEncoding.DecodeString(sub.Keys.Auth); err != nil || len(auth) != 16 {
		return "subscription.keys.auth must be 16 bytes in unpadded base64url"
	}
	return ""
}

func (s *server) postNotifications(w http.ResponseWriter, r *http.Request) {
	page, mark, ok := s.pageChange(w, r)
	if !ok {
		return
	}
	var req notificationRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, request.MaxBody)).Decode(&req); err != nil {
		request.RefuseBody(w, err)
		return
	}
	if v := req.firstViolation(); v != "" {
		request.Refuse(w, http.StatusBadRequest, v)
		return
	}
	host, named := s.hostName(r)
	if req.On && !named {
		request.Refuse(w, http.StatusBadRequest, fmt.Sprintf("notifications can be turned on only at a -host name or, with -tailnet, docket's own .ts.net name, not %q", host))
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.answerResent(w, mark.Change) {
		return
	}
	sub := req.Subscription
	if !req.On {
		s.applyChange(w, page, logline.ActionNotifyOff, logline.TurnedOff{Mark: mark, Endpoint: sub.Endpoint})
		return
	}
	s.applyChange(w, page, logline.ActionNotifyOn, logline.TurnedOn{Mark: mark,
		Host: host, Endpoint: sub.Endpoint, P256dh: sub.Keys.P256dh, Auth: sub.Keys.Auth})
}

// askMessage is the message that tells of one call of asks.
func askMessage(source string, count int, first string) ([]byte, error) {
	noun := "threads"
	if count == 1 {
		noun = "thread"
	}
	message, err := pushMessage(map[string]string{"title": fmt.Sprintf("%d %s from %s", count, noun, source), "body": first})
	if err != nil {
		return nil, fmt.Errorf("cannot encode the message of %d asks from %s: %w", count, source, err)
	}
	return message, nil
}

// waitingMessage is the message that tells that the session, named name or ""
// without a name, waits for waitingFor in its terminal.
func waitingMessage(session, name, waitingFor string) ([]byte, error) {
	title := cmp.Or(name, firstRunes(session, 8))
	if short := firstRunes(title, 100); short != title {
		title = short + "…"
	}
	message, err := pushMessage(map[string]string{"title": title + " is waiting for you",
		"body": cmp.Or(waitingFor, "It has a prompt in its terminal."), "screen": "work"})
	if err != nil {
		return nil, fmt.Errorf("cannot encode the message of the waiting session %s: %w", session, err)
	}
	return message, nil
}

// firstRunes returns the first n characters of s, or all of a shorter s.
func firstRunes(s string, n int) string {
	runes := []rune(s)
	return string(runes[:min(n, len(runes))])
}

// pushMessage encodes the fields of a message a device gets.
func pushMessage(fields map[string]string) ([]byte, error) {
	var message bytes.Buffer
	encoder := json.NewEncoder(&message)
	// Escaped as six bytes each, <, > and & could overfill a push record.
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(fields); err != nil {
		return nil, err
	}
	return message.Bytes(), nil
}

// notifiable lists the devices turned on at a name that notifies at this
// start. The caller holds s.mu.
func (s *server) notifiable() []logline.Device {
	return slices.DeleteFunc(s.board.Notification.List(), func(d logline.Device) bool { return !s.hosts[d.Host] })
}

// notify sends the session's message to each device, each on its own goroutine
// that outlives ctx and ends within sendTimeout, or when the server is closed.
// It does not wait for them. about says in a failure what the message tells of.
func (s *server) notify(ctx context.Context, session, about string, message []byte, devices []logline.Device) {
	for _, d := range devices {
		s.background.start(ctx, func(ctx context.Context) { s.send(ctx, session, about, message, d) })
	}
}

// send sends message to the device. A device the push service no longer knows
// is forgotten; a send that was cancelled is dropped silently; any other
// failure is written to stderr, cut short, and not tried again.
func (s *server) send(ctx context.Context, session, about string, message []byte, d logline.Device) {
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	from := push.Sender{Key: s.signer, Contact: "https://" + d.Host, Tokens: &s.tokens}
	err := push.Send(ctx, s.push, from, push.Subscription{Endpoint: d.Endpoint, P256dh: d.P256dh, Auth: d.Auth}, message, s.clock.Now())
	if errors.Is(err, push.ErrGone) {
		err = s.forget(session, d.Endpoint)
	}
	// Only Close cancels a send, and docket prints nothing more as it stops.
	if err != nil && !errors.Is(err, context.Canceled) {
		errout.Printf(s.backgroundStderr, "cannot notify a device of %s %s: %.*q\n", about, session, sendErrorLimit, err.Error())
	}
}

// forget logs that the device is gone.
func (s *server) forget(session, endpoint string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	// Appended though the server is stopping: no request waits for this.
	data := logline.Forgotten{Endpoint: endpoint}
	err := s.checkLine(session, logline.ActionForgotten, data)
	if err == nil {
		_, err = s.appendLine(session, logline.ActionForgotten, data)
	}
	if err != nil {
		return fmt.Errorf("cannot forget the device %s: %w", endpoint, err)
	}
	return nil
}
