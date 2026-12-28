package log

import "fmt"

// RefusalKind says why a line was refused.
type RefusalKind int

// The reasons a line is refused; the server maps them to 404, 409 and 400.
const (
	Invalid RefusalKind = iota + 1
	NotFound
	Conflict
)

// RefusalError is the error for a line that does not fit the state. Its text is
// the one shown to the caller.
type RefusalError struct {
	Kind RefusalKind
	Text string
}

func (r *RefusalError) Error() string { return r.Text }

// Refuse returns a *RefusalError of the kind, with the text the format gives.
func Refuse(kind RefusalKind, format string, args ...any) error {
	return &RefusalError{Kind: kind, Text: fmt.Sprintf(format, args...)}
}
