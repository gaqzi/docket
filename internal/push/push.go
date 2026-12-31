// Package push sends web push messages: encrypted for the receiving device as
// RFC 8291 says, and signed by the sender as RFC 8292 says.
package push

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sync"
	"time"
)

const (
	saltLength = 16
	recordSize = 4096
	// tokenLife is how long a signature holds; RFC 8292 allows 24 hours.
	tokenLife = 12 * time.Hour
	// renewBefore is how long before its expiry a token is signed anew.
	renewBefore = time.Hour
	// keepSeconds is how long the push service keeps a message for a device
	// that is off.
	keepSeconds = "86400"
)

// ErrGone is the error of Send when the push service no longer knows the
// device.
var ErrGone = errors.New("the push service no longer knows the device")

// Subscription is a device as its browser gave it: the address to send to and
// the device's public key and authentication secret, in unpadded base64url.
type Subscription struct {
	Endpoint string
	P256dh   string
	Auth     string
}

// Sender is who a message is from: the key that signs it, the address the
// push service may reach the sender at, and the tokens to reuse, which must not
// be nil and serve one key only.
type Sender struct {
	Key     *ecdsa.PrivateKey
	Contact string
	Tokens  *Tokens
}

// Tokens keeps each signed token for reuse until near its expiry, because a
// push service may refuse a sender that signs anew too often. The zero value is
// ready, and it is safe for concurrent use.
type Tokens struct {
	mu   sync.Mutex
	held map[tokenScope]token
}

// tokenScope is what a token may be reused for.
type tokenScope struct{ origin, contact string }

type token struct {
	authorization string
	expires       time.Time
}

// Send encrypts message for the device, signs it as from, with a token held
// or signed at now, and posts it
// to the push service through client, within ctx. It fails with ErrGone on a
// 404 or 410 answer, and with another error when the subscription's keys cannot
// be used, the request fails or the answer is not a 2xx. It follows no redirect
// and leaves client as it is.
func Send(ctx context.Context, client *http.Client, from Sender, to Subscription, message []byte, now time.Time) error {
	body, err := seal(message, to)
	if err != nil {
		return err
	}
	authorization, err := from.Tokens.authorization(from, to.Endpoint, now)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, to.Endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("cannot make the request to %s: %w", to.Endpoint, err)
	}
	req.Header.Set("Authorization", authorization)
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("TTL", keepSeconds)
	req.Header.Set("Urgency", "high")
	// A redirect could leave https, or turn the POST into a GET.
	direct := *client
	direct.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err := direct.Do(req)
	if err != nil {
		return fmt.Errorf("cannot send to the push service: %w", err)
	}
	// Only the status is read, so a failure to close loses nothing.
	defer func() { _ = res.Body.Close() }()
	switch {
	case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusGone:
		return ErrGone
	case res.StatusCode < 200 || res.StatusCode > 299:
		return fmt.Errorf("the push service at %s answered %d", to.Endpoint, res.StatusCode)
	}
	return nil
}

// seal encrypts message for the device with a fresh salt and sender key.
func seal(message []byte, to Subscription) ([]byte, error) {
	point, err := base64.RawURLEncoding.DecodeString(to.P256dh)
	if err != nil {
		return nil, fmt.Errorf("cannot read the p256dh key of %s: %w", to.Endpoint, err)
	}
	receiver, err := ecdh.P256().NewPublicKey(point)
	if err != nil {
		return nil, fmt.Errorf("cannot read the p256dh key of %s: %w", to.Endpoint, err)
	}
	auth, err := base64.RawURLEncoding.DecodeString(to.Auth)
	if err != nil {
		return nil, fmt.Errorf("cannot read the auth secret of %s: %w", to.Endpoint, err)
	}
	sender, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("cannot make a sender key: %w", err)
	}
	salt := make([]byte, saltLength)
	_, _ = rand.Read(salt) // never fails since Go 1.24
	return Encrypt(message, receiver, auth, sender, salt)
}

// Encrypt returns plaintext as an aes128gcm message of one record for the
// device with the public key receiver and the secret auth (RFC 8291). sender
// and salt, of 16 bytes, must be new for each message. It fails when the salt
// has another length, the plaintext does not fit one record of 4096 bytes, or
// the keys do not agree on a secret.
func Encrypt(plaintext []byte, receiver *ecdh.PublicKey, auth []byte, sender *ecdh.PrivateKey, salt []byte) ([]byte, error) {
	if len(salt) != saltLength {
		return nil, fmt.Errorf("salt is %d bytes; it must be %d", len(salt), saltLength)
	}
	shared, err := sender.ECDH(receiver)
	if err != nil {
		return nil, fmt.Errorf("cannot agree on a secret with the device: %w", err)
	}
	public := sender.PublicKey().Bytes()
	ikm, err := hkdf.Key(sha256.New, shared, auth, "WebPush: info\x00"+string(receiver.Bytes())+string(public), 32)
	if err != nil {
		return nil, fmt.Errorf("cannot derive the input key: %w", err)
	}
	key, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, fmt.Errorf("cannot derive the content key: %w", err)
	}
	nonce, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, fmt.Errorf("cannot derive the nonce: %w", err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("cannot make the cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("cannot make the cipher: %w", err)
	}
	// The delimiter 2 marks the last record.
	record := append(bytes.Clone(plaintext), 2)
	if size := len(record) + gcm.Overhead(); size > recordSize {
		return nil, fmt.Errorf("plaintext of %d bytes makes a record of %d; the limit is %d", len(plaintext), size, recordSize)
	}
	header := binary.BigEndian.AppendUint32(bytes.Clone(salt), recordSize)
	header = append(header, byte(len(public)))
	header = append(header, public...)
	return gcm.Seal(header, nonce, record, nil), nil
}

// authorization returns the Authorization value for a message to endpoint as
// from: the one held, or a new one signed at now.
func (t *Tokens) authorization(from Sender, endpoint string, now time.Time) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return "", fmt.Errorf("cannot read the address %s: %w", endpoint, err)
	}
	scope := tokenScope{origin: u.Scheme + "://" + u.Host, contact: from.Contact}
	// Held while signing, so concurrent first sends make one token.
	t.mu.Lock()
	defer t.mu.Unlock()
	if held := t.held[scope]; now.Add(renewBefore).Before(held.expires) {
		return held.authorization, nil
	}
	expires := now.Add(tokenLife)
	authorization, err := vapid(from, scope.origin, expires)
	if err != nil {
		return "", err
	}
	if t.held == nil {
		t.held = map[tokenScope]token{}
	}
	t.held[scope] = token{authorization: authorization, expires: expires}
	return authorization, nil
}

// vapid returns the Authorization value that signs messages to the push service
// at origin as from, holding until expires (RFC 8292).
func vapid(from Sender, origin string, expires time.Time) (string, error) {
	claims, err := json.Marshal(map[string]any{"aud": origin, "exp": expires.Unix(), "sub": from.Contact})
	if err != nil {
		return "", fmt.Errorf("cannot encode the claims for %s: %w", origin, err)
	}
	encode := base64.RawURLEncoding.EncodeToString
	signed := encode([]byte(`{"typ":"JWT","alg":"ES256"}`)) + "." + encode(claims)
	digest := sha256.Sum256([]byte(signed))
	r, s, err := ecdsa.Sign(rand.Reader, from.Key, digest[:])
	if err != nil {
		return "", fmt.Errorf("cannot sign the message for %s: %w", origin, err)
	}
	// ES256 is r and s, 32 bytes each.
	signature := make([]byte, 64)
	r.FillBytes(signature[:32])
	s.FillBytes(signature[32:])
	public, err := from.Key.PublicKey.Bytes()
	if err != nil {
		return "", fmt.Errorf("cannot encode the public key: %w", err)
	}
	return "vapid t=" + signed + "." + encode(signature) + ", k=" + encode(public), nil
}
