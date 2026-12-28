package notification

import (
	"crypto/ecdh"
	"encoding/base64"
	"fmt"
	"net/url"
)

// Violation returns the text of the first rule that turning a device on, or off,
// breaks with its address and its keys, or "". Turning off needs only the
// address.
func Violation(endpoint, p256dh, auth string, on bool) string {
	if endpoint == "" {
		return "subscription needs an endpoint"
	}
	if !on {
		return ""
	}
	if u, err := url.Parse(endpoint); err != nil || u.Scheme != "https" || u.Host == "" {
		return fmt.Sprintf("subscription.endpoint is %q; it must be an https address", endpoint)
	}
	point, decodeErr := base64.RawURLEncoding.DecodeString(p256dh)
	if _, err := ecdh.P256().NewPublicKey(point); decodeErr != nil || err != nil {
		return "subscription.keys.p256dh must be a P-256 point in unpadded base64url"
	}
	if secret, err := base64.RawURLEncoding.DecodeString(auth); err != nil || len(secret) != 16 {
		return "subscription.keys.auth must be 16 bytes in unpadded base64url"
	}
	return ""
}
