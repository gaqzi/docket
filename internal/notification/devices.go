// Package notification is which phones and browsers to tell, and in what words,
// and at which names one can be turned on. Sending to them is not of it, nor is
// reading the request that turns one on or off.
package notification

import (
	"slices"

	"docket/internal/log"
	"docket/internal/log/projection"
	"docket/internal/logline"
)

// Devices are the phones and browsers notifications are on for, and the key that
// signs what they are told. They change by a line alone, told to their
// Projection, and are not safe for concurrent use.
type Devices struct {
	file notifications
}

// New returns Devices with no device and no key.
func New() *Devices {
	return &Devices{}
}

// Projection returns what the Devices take of the log, and their state file.
func (d *Devices) Projection() projection.Projection {
	return projection.Projection{Name: "notifications", Format: 2, Holds: &d.file, Takes: map[string]projection.Plan{
		log.ActionOpened:   projection.Nothing,
		logline.ActionKeys: d.file.planKeys, logline.ActionNotifyOn: d.file.planOn,
		logline.ActionNotifyOff: d.file.planOff, logline.ActionForgotten: d.file.planOff,
	}}
}

// Key returns the private key of the keys line, "" when there is none.
func (d *Devices) Key() string { return d.file.Key }

// List returns a copy of the devices notifications are on for, in the order they
// were turned on.
func (d *Devices) List() []logline.Device { return slices.Clone(d.file.Devices) }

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
