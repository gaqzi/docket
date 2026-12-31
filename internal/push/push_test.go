// The expected bytes are the example of RFC 8291, appendix A.

package push_test

import (
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/push"
	"docket/internal/testsetup"
)

func decoded(t *testing.T, value string) []byte {
	t.Helper()
	raw, err := base64.RawURLEncoding.DecodeString(value)
	require.NoError(t, err, "expected base64url, got %q", value)
	return raw
}

func TestEncrypt_the_example_of_RFC_8291_gives_its_exact_bytes(t *testing.T) {
	receiver, err := ecdh.P256().NewPublicKey(decoded(t, "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4"))
	require.NoError(t, err, "expected the receiver's key of the example")
	sender, err := ecdh.P256().NewPrivateKey(decoded(t, "yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw"))
	require.NoError(t, err, "expected the sender's key of the example")

	got, err := push.Encrypt([]byte("When I grow up, I want to be a watermelon"), receiver,
		decoded(t, "BTBZMqHH6r4Tts7J_aSIgg"), sender, decoded(t, "DGv6ra1nlYgDCS1FRnbzlw"))

	want := decoded(t, "DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPTpK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN")
	require.NoError(t, err, "expected the message of RFC 8291 appendix A to be encrypted")
	require.Equal(t, want, got, "expected the message of RFC 8291 appendix A")
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// sent sends a message to the endpoint at now and returns the Authorization it
// carried. It asserts nothing, so it is safe off the test's goroutine.
func sent(t *testing.T, from push.Sender, device *testsetup.Device, endpoint string, now time.Time) (string, error) {
	t.Helper()
	var authorization string
	client := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		authorization = r.Header.Get("Authorization")
		return &http.Response{StatusCode: http.StatusCreated, Body: http.NoBody}, nil
	})}
	to := push.Subscription{Endpoint: endpoint, P256dh: device.P256dh(), Auth: device.Auth()}
	err := push.Send(t.Context(), client, from, to, []byte("hello"), now)
	return authorization, err
}

// sentAtOnce sends n messages to the endpoint at once, as sent does, and
// returns their Authorizations and the failures joined.
func sentAtOnce(t *testing.T, n int, from push.Sender, device *testsetup.Device, endpoint string, now time.Time) ([]string, error) {
	t.Helper()
	authorizations, failures := make([]string, n), make([]error, n)
	var sends sync.WaitGroup
	for i := range n {
		sends.Go(func() {
			authorizations[i], failures[i] = sent(t, from, device, endpoint, now)
		})
	}
	sends.Wait()
	return authorizations, errors.Join(failures...)
}

// expiry returns when the token of the Authorization value stops holding.
func expiry(t *testing.T, authorization string) time.Time {
	t.Helper()
	parts := strings.Split(authorization, ".")
	require.GreaterOrEqual(t, len(parts), 3, "expected a token in %q", authorization)
	var claims struct {
		Exp int64 `json:"exp"`
	}
	require.NoError(t, json.Unmarshal(decoded(t, parts[1]), &claims), "expected the claims of the token in %q", authorization)
	return time.Unix(claims.Exp, 0)
}

func tokenSender(t *testing.T) push.Sender {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err, "expected a signing key")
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
			first, err := sent(t, from, device, "https://push.example/device/1", now)
			require.NoError(t, err, "expected the first message to be sent")
			from.Contact = tt.contact
			at := tt.at(expiry(t, first))

			second, err := sent(t, from, device, tt.endpoint, at)

			require.NoError(t, err, "expected the message to %s to be sent", tt.endpoint)
			left := expiry(t, second).Sub(at)
			require.Equal(t, tt.same, first == second, "expected the same token: %v", tt.same)
			require.Greater(t, left, time.Minute, "expected a token that still holds for over a minute")
			require.LessOrEqual(t, left, 24*time.Hour, "expected a token that holds within a day")
		})
	}
}

func TestSend_concurrent_sends_to_one_push_service_carry_one_token(t *testing.T) {
	from, device := tokenSender(t), testsetup.NewDevice(t)

	got, err := sentAtOnce(t, 20, from, device, "https://push.example/device/1", time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC))

	require.NoError(t, err, "expected every message to be sent")
	require.Len(t, slices.Compact(slices.Sorted(slices.Values(got))), 1, "expected one token for all the sends")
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

			require.Error(t, err, "expected the redirect to be a failure")
			require.NotErrorIs(t, err, push.ErrGone, "expected the failure not to say the device is gone")
			require.Equal(t, []string{endpoint}, requested, "expected one request, to the endpoint")
			require.Nil(t, client.CheckRedirect, "expected the client unchanged")
		})
	}
}
