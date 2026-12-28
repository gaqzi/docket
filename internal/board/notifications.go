package board

import (
	"slices"

	"docket/internal/log"
	"docket/internal/logline"
)

// SigningKey returns the private key of the keys line, "" when there is none.
func (s *State) SigningKey() string { return s.notifications.Key }

// Devices returns a copy of the devices notifications are on for, in the order
// they were turned on.
func (s *State) Devices() []logline.Device { return slices.Clone(s.notifications.Devices) }

// notifications are the signing key and the devices notifications are on for.
type notifications struct {
	// Key keeps the name it has in a log line, which the README's steps look for
	// to leave it out of a copy.
	Key     string `json:"private"`
	Devices []logline.Device
}

func (n *notifications) planKeys(l log.Line) (func(), error) {
	var d logline.SigningKey
	// The decoder's error is left out, as it may quote the key.
	if logline.Read(l, &d) != nil || d.Private == "" {
		return nil, log.Refuse(log.Invalid, "data of %s holds no key", l.Action)
	}
	return func() { n.Key = d.Private }, nil
}

func (n *notifications) planOn(l log.Line) (func(), error) {
	var d logline.TurnedOn
	if err := logline.Read(l, &d); err != nil {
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
	var d logline.Forgotten
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	if d.Endpoint == "" {
		return nil, log.Refuse(log.Invalid, "data of %s needs an endpoint", l.Action)
	}
	return func() { n.remove(d.Endpoint) }, nil
}

func (n *notifications) remove(endpoint string) {
	n.Devices = slices.DeleteFunc(n.Devices, func(d logline.Device) bool { return d.Endpoint == endpoint })
}
