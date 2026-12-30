package server

import (
	"errors"
	"fmt"
	"io"
	"sync/atomic"
)

// Once the server is stopping, a request still running must leave nothing
// behind: docket waits for its background work, and without this a request cut
// off by the stop would log and print in that time. Work already begun that
// cannot be taken back is still logged, so that the next start does not take it
// again: a rex step is finished and its line logged, and so is a branch that
// landed. No other rex step or landing begins.

// errStopping refuses the log line of a request, a rex step and a landing while
// the server is stopping, and marks a bd run that the stop refused or Close
// ended.
var errStopping = errors.New("docket is stopping")

// refuseStep is errStopping once the server is stopping: no rex step and no
// landing begins then, and record logs no line. A rex step asks it once the
// step's turn has come, before rex is asked anything, and the landing loop
// before each branch; record gives it to the door as the gate of each line.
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
