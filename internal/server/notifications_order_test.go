package server_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/testsetup"
)

func TestServer_a_turning_on_from_a_name_that_does_not_notify_is_refused_for_its_address_and_keys_first(t *testing.T) {
	t.Parallel()
	d := testsetup.NewDevice(t)
	e, _ := notifying(t)
	before := e.logged()

	got := e.exec(turnRequest(otherHost+":4747", "p1:1", true, "http://push.invalid/device/1", d.P256dh(), d.Auth()))

	e.requireRefused(got, 400, `subscription.endpoint is "http://push.invalid/device/1"; it must be an https address`)
	require.Equal(t, before, e.logged(), "expected nothing logged")

	got = e.exec(turnRequest(otherHost+":4747", "p1:2", true, "https://push.invalid/device/1", d.P256dh(), "c2hvcnQ"))

	e.requireRefused(got, 400, "subscription.keys.auth must be 16 bytes in unpadded base64url")
	require.Equal(t, before, e.logged(), "expected nothing logged")
}
