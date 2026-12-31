package notification_test

import (
	"encoding/json/jsontext"
	"testing"

	"docket/internal/log"
	"docket/internal/log/projection"
	"docket/internal/logline"
	"docket/internal/notification"

	"github.com/stretchr/testify/require"
)

func unchanged(l log.Line) (log.Line, error) { return l, nil }

// newDevices returns Devices and the Set that tells them lines.
func newDevices() (*notification.Devices, *projection.Set) {
	d := notification.New()
	return d, projection.New(unchanged, d.Projection())
}

// line is the line of the seq with the action and data.
func line(seq int, action, data string) log.Line {
	return log.Line{Seq: seq, Action: action, Data: jsontext.Value(data)}
}

func TestDevices_a_line_without_what_it_needs_is_refused_without_quoting_it(t *testing.T) {
	const noKey = "data of notifications.keys holds no key"
	const noDevice = "data of notifications.on needs a host, an endpoint and both keys"
	for _, tc := range []struct {
		name, action, data, want string
	}{
		{name: "an empty key", action: logline.ActionKeys, data: `{"private":""}`, want: noKey},
		{name: "a key in a wrong shape", action: logline.ActionKeys, data: `{"private":["made-up-private-key"]}`, want: noKey},
		{name: "a key followed by a number in its place", action: logline.ActionKeys, data: `{"private":"made-up-private-key","private":7}`, want: noKey},
		{name: "a device with no host", action: logline.ActionNotifyOn, data: `{"endpoint":"https://push.invalid/1","p256dh":"made-up-p256dh","auth":"made-up-auth"}`, want: noDevice},
		{name: "a device with no endpoint", action: logline.ActionNotifyOn, data: `{"host":"phone.invalid","p256dh":"made-up-p256dh","auth":"made-up-auth"}`, want: noDevice},
		{name: "a device with no p256dh", action: logline.ActionNotifyOn, data: `{"host":"phone.invalid","endpoint":"https://push.invalid/1","auth":"made-up-auth"}`, want: noDevice},
		{name: "a device with no auth", action: logline.ActionNotifyOn, data: `{"host":"phone.invalid","endpoint":"https://push.invalid/1","p256dh":"made-up-p256dh"}`, want: noDevice},
		{name: "no endpoint to turn off", action: logline.ActionNotifyOff, data: `{}`, want: "data of notifications.off needs an endpoint"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, set := newDevices()

			err := set.Apply(line(1, tc.action, tc.data))

			require.Equal(t, &log.RefusalError{Kind: log.Invalid, Text: tc.want}, err, "expected Apply to refuse the line")
		})
	}
}

func TestDevices_a_line_with_a_field_of_the_wrong_type_is_refused_as_not_valid(t *testing.T) {
	for _, tc := range []struct {
		name, action, data, want string
	}{
		{name: "a whole device with a change that is a number", action: logline.ActionNotifyOn, data: `{"change":7,"host":"phone.invalid","endpoint":"https://push.invalid/1","p256dh":"made-up-p256dh","auth":"made-up-auth"}`, want: "data of notifications.on is not valid"},
		{name: "an endpoint to turn off that is a number", action: logline.ActionNotifyOff, data: `{"endpoint":7}`, want: "data of notifications.off is not valid"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, set := newDevices()

			err := set.Apply(line(1, tc.action, tc.data))

			require.ErrorContains(t, err, tc.want, "expected Apply to refuse the data")
		})
	}
}

func TestDevices_List_returns_a_copy_in_the_order_the_devices_were_turned_on(t *testing.T) {
	d, set := newDevices()
	require.NoError(t, set.Apply(line(1, logline.ActionNotifyOn, `{"host":"phone.invalid","endpoint":"https://push.invalid/1","p256dh":"p1","auth":"a1"}`)), "expected Apply to take the phone")
	require.NoError(t, set.Apply(line(2, logline.ActionNotifyOn, `{"host":"laptop.invalid","endpoint":"https://push.invalid/2","p256dh":"p2","auth":"a2"}`)), "expected Apply to take the laptop")

	d.List()[0] = logline.Device{Host: "changed.invalid"}
	got := d.List()

	require.Equal(t, []logline.Device{
		{Host: "phone.invalid", Endpoint: "https://push.invalid/1", P256dh: "p1", Auth: "a1"},
		{Host: "laptop.invalid", Endpoint: "https://push.invalid/2", P256dh: "p2", Auth: "a2"},
	}, got, "expected the devices of List()")
}

func TestDevices_a_device_turned_on_again_moves_last_with_its_new_keys(t *testing.T) {
	d, set := newDevices()
	require.NoError(t, set.Apply(line(1, logline.ActionNotifyOn, `{"host":"phone.invalid","endpoint":"https://push.invalid/1","p256dh":"p1","auth":"a1"}`)), "expected Apply to take the phone")
	require.NoError(t, set.Apply(line(2, logline.ActionNotifyOn, `{"host":"laptop.invalid","endpoint":"https://push.invalid/2","p256dh":"p2","auth":"a2"}`)), "expected Apply to take the laptop")

	require.NoError(t, set.Apply(line(3, logline.ActionNotifyOn, `{"host":"phone.invalid","endpoint":"https://push.invalid/1","p256dh":"p3","auth":"a3"}`)), "expected Apply to take the phone again")

	require.Equal(t, []logline.Device{
		{Host: "laptop.invalid", Endpoint: "https://push.invalid/2", P256dh: "p2", Auth: "a2"},
		{Host: "phone.invalid", Endpoint: "https://push.invalid/1", P256dh: "p3", Auth: "a3"},
	}, d.List(), "expected the devices of List()")
}

func TestDevices_a_state_file_missing_beside_others_is_damaged(t *testing.T) {
	_, set := newDevices()

	_, damaged, err := set.Load(map[string][]byte{"threads": []byte(`{}`)}, 0, 0)

	require.NoError(t, err, "expected Load to read the texts")
	require.Equal(t, []string{"notifications.json is missing or empty"}, damaged, "expected the damaged files of Load")
}
