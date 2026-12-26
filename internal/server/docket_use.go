package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"docket/internal/board"
	"docket/internal/clock"
	"docket/internal/work"
)

// What the board says of a running session's use of docket.
const (
	docketOn      = "on"
	docketOff     = "off"
	docketUnknown = "unknown"
)

// unclaimedOff is how long after a session is first found running with no claim
// it is taken to run without docket.
const unclaimedOff = 30 * time.Second

// docketUse is what is known of each session's use of docket. It is held in
// memory only and is not safe for concurrent use.
type docketUse struct {
	// claimed holds what the last claim for each session id said.
	claimed map[string]string
	// found holds when a scan first found each session id running.
	found map[string]clock.Mark
}

func newDocketUse() docketUse {
	return docketUse{claimed: map[string]string{}, found: map[string]clock.Mark{}}
}

// runningLine is a running session as the board lists it.
type runningLine struct {
	work.Running

	Docket string `json:"docket"`
	// TakesMessages says that docket would take a message for the session now.
	TakesMessages bool `json:"takesMessages,omitempty"`
}

// markTakingMessages marks each line whose session the state takes a message
// for.
func markTakingMessages(lines []runningLine, state *board.State) {
	for i := range lines {
		lines[i].TakesMessages = state.CheckMessage(lines[i].Session) == nil
	}
}

// markFound marks now for each session not found running before.
func (d docketUse) markFound(running []work.Running, clk Clock) {
	for _, session := range running {
		if _, ok := d.found[session.Session]; !ok {
			d.found[session.Session] = clk.Start()
		}
	}
}

// lines adds to each running session what is known of its use of docket. The
// result is never nil.
func (d docketUse) lines(running []work.Running, clk Clock) []runningLine {
	lines := make([]runningLine, 0, len(running))
	for _, session := range running {
		lines = append(lines, runningLine{Running: session, Docket: d.of(session.Session, clk)})
	}
	return lines
}

// of is what the last claim for the session said, or with no claim heard, off
// once the session has been found running for unclaimedOff.
func (d docketUse) of(session string, clk Clock) string {
	if said, ok := d.claimed[session]; ok {
		return said
	}
	if found, ok := d.found[session]; ok && clk.Since(found) >= unclaimedOff {
		return docketOff
	}
	return docketUnknown
}

// readDocketWord reads all of a claim's body and returns what it says of
// docket. It fails with an *http.MaxBytesError on a body over maxBodyBytes.
func readDocketWord(w http.ResponseWriter, r *http.Request) (string, error) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		return "", fmt.Errorf("cannot read the body: %w", err)
	}
	return docketWord(body)
}

// docketWord is what a claim's body says of docket: unknown for no body or one
// with no "on".
func docketWord(body []byte) (string, error) {
	if len(body) == 0 {
		return docketUnknown, nil
	}
	var req map[string]any
	if err := json.Unmarshal(body, &req); err != nil {
		return "", err
	}
	value, ok := req["on"]
	if !ok {
		return docketUnknown, nil
	}
	on, ok := value.(bool)
	if !ok {
		return "", errors.New(`"on" must be a boolean`)
	}
	if on {
		return docketOn, nil
	}
	return docketOff, nil
}
