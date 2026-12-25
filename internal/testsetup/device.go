// Package testsetup holds what tests of more than one package stand in with.
package testsetup

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
)

// Device is the receiving side of a web push subscription: the browser's key
// pair and authentication secret. It reads messages as RFC 8291 says a user
// agent does.
type Device struct {
	private *ecdh.PrivateKey
	auth    []byte
}

// NewDevice is a device with keys of its own.
func NewDevice(tb testing.TB) *Device {
	tb.Helper()
	private, err := ecdh.P256().GenerateKey(rand.Reader)
	require.NoError(tb, err, "expected the device's key pair")
	auth := make([]byte, 16)
	_, _ = rand.Read(auth) // never fails since Go 1.24
	return &Device{private: private, auth: auth}
}

// P256dh is the device's public key as a subscription's JSON carries it.
func (d *Device) P256dh() string {
	return base64.RawURLEncoding.EncodeToString(d.private.PublicKey().Bytes())
}

// Auth is the device's authentication secret as a subscription's JSON carries
// it.
func (d *Device) Auth() string { return base64.RawURLEncoding.EncodeToString(d.auth) }

// Decrypt returns the plaintext of an aes128gcm message of one record sent to
// the device.
func (d *Device) Decrypt(body []byte) ([]byte, error) {
	const fixed = 16 + 4 + 1
	if len(body) < fixed || len(body) < fixed+int(body[20]) {
		return nil, errors.New("message is shorter than its header")
	}
	salt, size := body[:16], binary.BigEndian.Uint32(body[16:20])
	keyID, sealed := body[fixed:fixed+int(body[20])], body[fixed+int(body[20]):]
	if uint64(len(sealed)) > uint64(size) {
		return nil, fmt.Errorf("record of %d bytes is over the record size %d", len(sealed), size)
	}
	sender, err := ecdh.P256().NewPublicKey(keyID)
	if err != nil {
		return nil, fmt.Errorf("key id is not the sender's public key: %w", err)
	}
	shared, err := d.private.ECDH(sender)
	if err != nil {
		return nil, err
	}
	info := "WebPush: info\x00" + string(d.private.PublicKey().Bytes()) + string(keyID)
	ikm, err := hkdf.Key(sha256.New, shared, d.auth, info, 32)
	if err != nil {
		return nil, err
	}
	key, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	record, err := gcm.Open(nil, nonce, sealed, nil)
	if err != nil {
		return nil, fmt.Errorf("cannot decrypt the record: %w", err)
	}
	// The last record ends with the delimiter 2, then any padding of zeros.
	end := len(record) - 1
	for end >= 0 && record[end] == 0 {
		end--
	}
	if end < 0 || record[end] != 2 {
		return nil, errors.New("record has no last-record delimiter")
	}
	return record[:end], nil
}
