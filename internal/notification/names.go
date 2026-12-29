package notification

import (
	"fmt"
	"slices"
	"strings"

	"docket/internal/logline"
)

// Names are the names that notify, in lower case: notifications can be turned
// on and are sent only at these.
type Names map[string]bool

// NewNames returns the hosts as Names.
func NewNames(hosts []string) Names {
	names := Names{}
	for _, host := range hosts {
		names[strings.ToLower(host)] = true
	}
	return names
}

// Notifies says whether host, in lower case, is a name that notifies.
func (n Names) Notifies(host string) bool { return n[host] }

// Violation returns the text of the refusal to turn a device on at host, in
// lower case, or "". Turning off is taken at any name.
func (n Names) Violation(host string, on bool) string {
	if on && !n.Notifies(host) {
		return fmt.Sprintf("notifications can be turned on only at a -host name or, with -tailnet, docket's own .ts.net name, not %q", host)
	}
	return ""
}

// Notifiable lists the devices turned on at one of the names. The caller holds
// the lock that guards the Devices.
func (d *Devices) Notifiable(names Names) []logline.Device {
	return slices.DeleteFunc(d.List(), func(device logline.Device) bool { return !names.Notifies(device.Host) })
}
