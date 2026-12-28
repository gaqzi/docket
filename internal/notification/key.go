package notification

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"fmt"
)

// ReadKey returns the signing key whose text a keys line holds. No error quotes
// the key.
func ReadKey(text string) (*ecdsa.PrivateKey, error) {
	raw, err := base64.RawURLEncoding.DecodeString(text)
	if err != nil {
		return nil, fmt.Errorf("cannot read the signing key of the log: %w", err)
	}
	key, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), raw)
	if err != nil {
		return nil, fmt.Errorf("cannot read the signing key of the log: %w", err)
	}
	return key, nil
}

// NewKey makes a signing key, and returns it with its text for a keys line. No
// error quotes the key.
func NewKey() (*ecdsa.PrivateKey, string, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, "", fmt.Errorf("cannot make the signing key: %w", err)
	}
	raw, err := key.Bytes()
	if err != nil {
		return nil, "", fmt.Errorf("cannot encode the signing key: %w", err)
	}
	return key, base64.RawURLEncoding.EncodeToString(raw), nil
}
