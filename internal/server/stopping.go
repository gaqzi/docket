package server

import (
	"errors"
	"fmt"
	"io"
	"sync/atomic"
)

// Once the server is stopping, a request still running must leave nothing
// behind: docket waits for its background work, and without this a request cut
// off by the stop would log and print in that time. A step rex has begun is the
// exception: it is finished and its line logged, so that the next start does not
// take it again, and no other step begins.

// errStopping refuses the log line of a request and a rex step while the server
// is stopping, and marks a bd run that the stop refused or Close ended.
var errStopping = errors.New("docket is stopping")

// refuseStep is errStopping once the server is stopping: no rex step begins
// then, and record logs no line. A rex step asks it once the step's turn has
// come, before rex is asked anything; record gives it to the door as the gate
// of each line.
func (s *server) refuseStep() error {
	if s.stopping.Load() {
		return errStopping
	}
	return nil
}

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
