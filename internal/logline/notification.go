package logline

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
