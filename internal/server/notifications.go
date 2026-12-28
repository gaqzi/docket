package server

import (
	"context"
	"crypto/ecdsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"

	"docket/internal/errout"
	"docket/internal/logline"
	"docket/internal/notification"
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
		return notification.ReadKey(held)
	}
	key, text, err := notification.NewKey()
	if err != nil {
		return nil, err
	}
	if _, err := s.record("", logline.ActionKeys, logline.SigningKey{Private: text}); err != nil {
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
	sub := req.Subscription
	if v := notification.Violation(sub.Endpoint, sub.Keys.P256dh, sub.Keys.Auth, req.On); v != "" {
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
	if !req.On {
		s.applyChange(w, page, logline.ActionNotifyOff, logline.TurnedOff{Mark: mark, Endpoint: sub.Endpoint})
		return
	}
	s.applyChange(w, page, logline.ActionNotifyOn, logline.TurnedOn{Mark: mark,
		Host: host, Endpoint: sub.Endpoint, P256dh: sub.Keys.P256dh, Auth: sub.Keys.Auth})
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
