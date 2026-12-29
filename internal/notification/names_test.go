package notification_test

import (
	"testing"

	"docket/internal/logline"
	"docket/internal/notification"

	"github.com/stretchr/testify/require"
)

func TestNames_Notifies_a_name_given_in_capitals_and_no_name_not_given(t *testing.T) {
	names := notification.NewNames([]string{"Phone.INVALID"})

	for _, tc := range []struct {
		name, host string
		want       bool
	}{
		{name: "a name given in capitals, asked for in lower case", host: "phone.invalid", want: true},
		{name: "a name not given", host: "laptop.invalid", want: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := names.Notifies(tc.host)

			require.Equal(t, tc.want, got, "expected the answer of Notifies")
		})
	}
}

func TestNames_Violation_refuses_only_turning_on_at_a_name_not_given(t *testing.T) {
	names := notification.NewNames([]string{"phone.invalid"})

	for _, tc := range []struct {
		name, host string
		on         bool
		want       string
	}{
		{name: "turning on at a name not given", host: "laptop.invalid", on: true,
			want: `notifications can be turned on only at a -host name or, with -tailnet, docket's own .ts.net name, not "laptop.invalid"`},
		{name: "turning on at a given name", host: "phone.invalid", on: true, want: ""},
		{name: "turning off at a name not given", host: "laptop.invalid", on: false, want: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := names.Violation(tc.host, tc.on)

			require.Equal(t, tc.want, got, "expected the violation of Violation")
		})
	}
}

func TestDevices_Notifiable_lists_the_devices_at_a_given_name_and_keeps_every_device(t *testing.T) {
	d, set := newDevices()
	require.NoError(t, set.Apply(line(1, logline.ActionNotifyOn, `{"host":"tablet.invalid","endpoint":"https://push.invalid/1","p256dh":"p1","auth":"a1"}`)), "expected Apply to take the tablet")
	require.NoError(t, set.Apply(line(2, logline.ActionNotifyOn, `{"host":"laptop.invalid","endpoint":"https://push.invalid/2","p256dh":"p2","auth":"a2"}`)), "expected Apply to take the laptop")
	require.NoError(t, set.Apply(line(3, logline.ActionNotifyOn, `{"host":"phone.invalid","endpoint":"https://push.invalid/3","p256dh":"p3","auth":"a3"}`)), "expected Apply to take the phone")

	got := d.Notifiable(notification.NewNames([]string{"phone.invalid", "tablet.invalid"}))
	kept := d.List()

	tablet := logline.Device{Host: "tablet.invalid", Endpoint: "https://push.invalid/1", P256dh: "p1", Auth: "a1"}
	laptop := logline.Device{Host: "laptop.invalid", Endpoint: "https://push.invalid/2", P256dh: "p2", Auth: "a2"}
	phone := logline.Device{Host: "phone.invalid", Endpoint: "https://push.invalid/3", P256dh: "p3", Auth: "a3"}
	require.Equal(t, []logline.Device{tablet, phone}, got, "expected the devices of Notifiable")
	require.Equal(t, []logline.Device{tablet, laptop, phone}, kept, "expected the devices of List() after Notifiable")
}
