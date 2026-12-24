package server

import (
	"errors"
	"fmt"
	"io"
	"sync/atomic"
)

// Once the server is stopping, a request still running must leave nothing
// behind: docket waits for its background work, and without this a request cut
// off by the stop would log and print in that time.

// errStopping refuses the log line of a request while the server is stopping,
// and marks a bd run that the stop refused or Close ended.
var errStopping = errors.New("docket is stopping")

// requestStderr is stderr as requests write to it: once the server is
// stopping, what they write is dropped.
type requestStderr struct {
	w        io.Writer
	stopping *atomic.Bool
}

func (r requestStderr) Write(p []byte) (int, error) {
	if r.stopping.Load() {
		return len(p), nil
	}
	n, err := r.w.Write(p)
	if err != nil {
		return n, fmt.Errorf("cannot write to stderr: %w", err)
	}
	return n, nil
}
