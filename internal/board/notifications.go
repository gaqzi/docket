package board

import (
	"slices"

	"docket/internal/log"
)

// The actions of the log lines about notifications.
const (
	ActionKeys      = "notifications.keys"
	ActionNotifyOn  = "notifications.on"
	ActionNotifyOff = "notifications.off"
	ActionForgotten = "notifications.forgotten"
)

// SigningKey is the data of a notifications.keys line: the private key that
// signs messages, in unpadded base64url.
type SigningKey struct {
	Private string `json:"private"`
}

// Device is a browser notifications are on for: the host name its page was
// opened at, and its subscription.
type Device struct {
	Host     string `json:"host"`
	Endpoint string `json:"endpoint"`
	P256dh   string `json:"p256dh"`
	Auth     string `json:"auth"`
}

// TurnedOn is the data of a notifications.on line.
type TurnedOn struct {
	Mark
	Device
}

// TurnedOff is the data of a notifications.off line.
type TurnedOff struct {
	Mark

	Endpoint string `json:"endpoint"`
}

// Forgotten is the data of a notifications.forgotten line: a device the push
// service no longer knows.
type Forgotten struct {
	Endpoint string `json:"endpoint"`
}

// SigningKey returns the private key of the keys line, "" when there is none.
func (s *State) SigningKey() string { return s.notifications.Key }

// Devices returns a copy of the devices notifications are on for, in the order
// they were turned on.
func (s *State) Devices() []Device { return slices.Clone(s.notifications.Devices) }

// notifications are the signing key and the devices notifications are on for.
type notifications struct {
	// Key keeps the name it has in a log line, which the README's steps look for
	// to leave it out of a copy.
	Key     string `json:"private"`
	Devices []Device
}

func (n *notifications) planKeys(l log.Line) (func(), error) {
	var d SigningKey
	// The decoder's error is left out, as it may quote the key.
	if decode(l, &d) != nil || d.Private == "" {
		return nil, log.Refuse(log.Invalid, "data of %s holds no key", l.Action)
	}
	return func() { n.Key = d.Private }, nil
}

func (n *notifications) planOn(l log.Line) (func(), error) {
	var d TurnedOn
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	if d.Host == "" || d.Endpoint == "" || d.P256dh == "" || d.Auth == "" {
		return nil, log.Refuse(log.Invalid, "data of %s needs a host, an endpoint and both keys", l.Action)
	}
	return func() {
		n.remove(d.Endpoint)
		n.Devices = append(n.Devices, d.Device)
	}, nil
}

// planOff takes a line that names a device to forget.
func (n *notifications) planOff(l log.Line) (func(), error) {
	var d Forgotten
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	if d.Endpoint == "" {
		return nil, log.Refuse(log.Invalid, "data of %s needs an endpoint", l.Action)
	}
	return func() { n.remove(d.Endpoint) }, nil
}

func (n *notifications) remove(endpoint string) {
	n.Devices = slices.DeleteFunc(n.Devices, func(d Device) bool { return d.Endpoint == endpoint })
}
