// The expected bytes are the example of RFC 8291, appendix A.

package push_test

import (
	"bytes"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"docket/internal/push"
	"docket/internal/testsetup"
)

func decoded(t *testing.T, value string) []byte {
	t.Helper()
	raw, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		t.Fatalf("expected base64url, got %q: %v", value, err)
	}
	return raw
}

func TestEncrypt_the_example_of_RFC_8291_gives_its_exact_bytes(t *testing.T) {
	receiver, err := ecdh.P256().NewPublicKey(decoded(t, "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4"))
	if err != nil {
		t.Fatal(err)
	}
	sender, err := ecdh.P256().NewPrivateKey(decoded(t, "yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw"))
	if err != nil {
		t.Fatal(err)
	}

	got, err := push.Encrypt([]byte("When I grow up, I want to be a watermelon"), receiver,
		decoded(t, "BTBZMqHH6r4Tts7J_aSIgg"), sender, decoded(t, "DGv6ra1nlYgDCS1FRnbzlw"))

	want := decoded(t, "DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPTpK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN")
	if err != nil || !bytes.Equal(want, got) {
		t.Fatalf("expected the message of RFC 8291 appendix A\nwant %x\ngot  %x, %v", want, got, err)
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// sent sends a message to the endpoint at now and returns the Authorization it
// carried. It is safe off the test's goroutine.
func sent(t *testing.T, from push.Sender, device *testsetup.Device, endpoint string, now time.Time) string {
	t.Helper()
	var authorization string
	client := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		authorization = r.Header.Get("Authorization")
		return &http.Response{StatusCode: http.StatusCreated, Body: http.NoBody}, nil
	})}
	to := push.Subscription{Endpoint: endpoint, P256dh: device.P256dh(), Auth: device.Auth()}
	if err := push.Send(t.Context(), client, from, to, []byte("hello"), now); err != nil {
		t.Errorf("expected the message to %s to be sent: %v", endpoint, err)
	}
	return authorization
}

// expiry returns when the token of the Authorization value stops holding.
func expiry(t *testing.T, authorization string) time.Time {
	t.Helper()
	parts := strings.Split(authorization, ".")
	if len(parts) < 3 {
		t.Fatalf("expected a token in %q", authorization)
	}
	var claims struct {
		Exp int64 `json:"exp"`
	}
	if err := json.Unmarshal(decoded(t, parts[1]), &claims); err != nil {
		t.Fatal(err)
	}
	return time.Unix(claims.Exp, 0)
}

func tokenSender(t *testing.T) push.Sender {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return push.Sender{Key: key, Contact: "https://docket.example", Tokens: &push.Tokens{}}
}

func TestSend_a_token_is_reused_for_one_sender_and_push_service_until_near_its_expiry(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	anHourLater := func(time.Time) time.Time { return now.Add(time.Hour) }
	atOnce := func(time.Time) time.Time { return now }
	tests := []struct {
		name     string
		contact  string
		endpoint string
		at       func(expires time.Time) time.Time
		same     bool
	}{
		{"another device of the service an hour later", "https://docket.example", "https://push.example/device/2", anHourLater, true},
		{"a sender with another contact", "https://other.example", "https://push.example/device/1", atOnce, false},
		{"another push service", "https://docket.example", "https://other-push.example/device/1", atOnce, false},
		{"a minute before the token expires", "https://docket.example", "https://push.example/device/1",
			func(expires time.Time) time.Time { return expires.Add(-time.Minute) }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			from, device := tokenSender(t), testsetup.NewDevice(t)
			first := sent(t, from, device, "https://push.example/device/1", now)
			from.Contact = tt.contact
			at := tt.at(expiry(t, first))

			second := sent(t, from, device, tt.endpoint, at)

			left := expiry(t, second).Sub(at)
			if got := [2]bool{first == second, left > time.Minute && left <= 24*time.Hour}; got != [2]bool{tt.same, true} {
				t.Fatalf("expected the same token: %v, holding within a day; got same %v, %v left", tt.same, got[0], left)
			}
		})
	}
}

func TestSend_concurrent_sends_to_one_push_service_carry_one_token(t *testing.T) {
	from, device := tokenSender(t), testsetup.NewDevice(t)
	got := make([]string, 20)
	var sends sync.WaitGroup

	for i := range got {
		sends.Go(func() {
			got[i] = sent(t, from, device, "https://push.example/device/1", time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC))
		})
	}
	sends.Wait()

	if distinct := slices.Compact(slices.Sorted(slices.Values(got))); len(distinct) != 1 {
		t.Fatalf("expected one token for all the sends, got %d", len(distinct))
	}
}

func TestSend_a_redirect_is_not_followed_and_is_not_a_gone_device(t *testing.T) {
	const endpoint = "https://push.example/device/1"
	tests := []struct {
		name   string
		status int
		target int
	}{
		{"307 to an address that accepts", http.StatusTemporaryRedirect, http.StatusCreated},
		{"301 to an address that is not found", http.StatusMovedPermanently, http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			device := testsetup.NewDevice(t)
			requested := []string{}
			client := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
				requested = append(requested, r.URL.String())
				if r.URL.String() != endpoint {
					return &http.Response{StatusCode: tt.target, Body: http.NoBody}, nil
				}
				return &http.Response{StatusCode: tt.status, Body: http.NoBody,
					Header: http.Header{"Location": {"http://elsewhere.example/device/1"}}}, nil
			})}
			to := push.Subscription{Endpoint: endpoint, P256dh: device.P256dh(), Auth: device.Auth()}

			err := push.Send(t.Context(), client, tokenSender(t), to, []byte("hello"), time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC))

			got := []any{err != nil, errors.Is(err, push.ErrGone), requested, client.CheckRedirect == nil}
			if want := []any{true, false, []string{endpoint}, true}; !reflect.DeepEqual(want, got) {
				t.Fatalf("expected a failure that is not ErrGone, one request and the client unchanged\nwant %v\ngot  %v, %v", want, got, err)
			}
		})
	}
}
