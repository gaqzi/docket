// Package errout writes the lines docket puts on its stderr.
package errout

import (
	"fmt"
	"io"
)

// Printf writes format, filled in with args, to w. It adds no line break.
// It returns nothing: a failed write is dropped.
func Printf(w io.Writer, format string, args ...any) {
	fmt.Fprintf(w, format, args...) //nolint:errcheck // there is nobody left to tell (agreed write-failure-dropped)
}
