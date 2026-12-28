package notification_test

import (
	"testing"

	"docket/internal/notification"
	"docket/internal/testsetup"

	"github.com/stretchr/testify/require"
)

func TestViolation_names_the_rule_an_address_or_its_keys_break(t *testing.T) {
	device := testsetup.NewDevice(t)
	point, auth := device.P256dh(), device.Auth()

	for _, tc := range []struct {
		name, endpoint, p256dh, auth string
		on                           bool
		want                         string
	}{
		{name: "no endpoint to turn off", endpoint: "", p256dh: "", auth: "", on: false,
			want: "subscription needs an endpoint"},
		{name: "no endpoint to turn on", endpoint: "", p256dh: point, auth: auth, on: true,
			want: "subscription needs an endpoint"},
		{name: "an https address with no host, quoted", endpoint: `https:///made"up`, p256dh: point, auth: auth, on: true,
			want: `subscription.endpoint is "https:///made\"up"; it must be an https address`},
		{name: "a wss address", endpoint: "wss://push.invalid/1", p256dh: point, auth: auth, on: true,
			want: `subscription.endpoint is "wss://push.invalid/1"; it must be an https address`},
		{name: "an https address that cannot be parsed", endpoint: "https://push.invalid/%zz", p256dh: point, auth: auth, on: true,
			want: `subscription.endpoint is "https://push.invalid/%zz"; it must be an https address`},
		{name: "a p256dh that is no point", endpoint: "https://push.invalid/1", p256dh: "made-up-p256dh", auth: auth, on: true,
			want: "subscription.keys.p256dh must be a P-256 point in unpadded base64url"},
		{name: "an auth that is not 16 bytes", endpoint: "https://push.invalid/1", p256dh: point, auth: "made-up-auth", on: true,
			want: "subscription.keys.auth must be 16 bytes in unpadded base64url"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := notification.Violation(tc.endpoint, tc.p256dh, tc.auth, tc.on)

			require.Equal(t, tc.want, got, "expected the violation of Violation")
		})
	}
}
