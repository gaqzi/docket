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
	"docket/internal/request"
	"docket/internal/sessionfile"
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
	sessionfile.Running

	Docket string `json:"docket"`
	// TakesMessages says that docket would take a message for the session now.
	TakesMessages bool `json:"takesMessages,omitempty"`
}

// markTakingMessages marks each line whose session the state takes a message
// for.
func markTakingMessages(lines []runningLine, state *board.State) {
	for i := range lines {
		lines[i].TakesMessages = state.Session.CheckMessage(lines[i].Session) == nil
	}
}

// markChosenNames gives each line whose session the owner renamed that name, as
// the scan the lines come from may be from before the session ran the rename.
func markChosenNames(lines []runningLine, state *board.State) {
	for i := range lines {
		if name := state.Session.ChosenName(lines[i].Session); name != "" {
			lines[i].Name = name
		}
	}
}

// markFound marks now for each session not found running before.
func (d docketUse) markFound(running []sessionfile.Running, clk Clock) {
	for _, session := range running {
		if _, ok := d.found[session.Session]; !ok {
			d.found[session.Session] = clk.Start()
		}
	}
}

// lines adds to each running session what is known of its use of docket. The
// result is never nil.
func (d docketUse) lines(running []sessionfile.Running, clk Clock) []runningLine {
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

// claimWord is what a claim's body says.
type claimWord struct {
	// docket says whether the session runs with docket.
	docket string
	// renames says that the session runs a rename it is given, and renamed is
	// the change id of the last one it ran.
	renames bool
	renamed string
}

// readClaimWord reads all of a claim's body and returns what it says. It fails
// with an *http.MaxBytesError on a body over request.MaxBody.
func readClaimWord(w http.ResponseWriter, r *http.Request) (claimWord, error) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, request.MaxBody))
	if err != nil {
		return claimWord{}, fmt.Errorf("cannot read the body: %w", err)
	}
	return parseClaimWord(body)
}

// parseClaimWord is what a claim's body says: docket unknown for no body or one
// with no "on".
func parseClaimWord(body []byte) (claimWord, error) {
	said := claimWord{docket: docketUnknown}
	if len(body) == 0 {
		return said, nil
	}
	var req map[string]any
	if err := json.Unmarshal(body, &req); err != nil {
		return claimWord{}, err
	}
	if value, ok := req["on"]; ok {
		on, ok := value.(bool)
		if !ok {
			return claimWord{}, errors.New(`"on" must be a boolean`)
		}
		said.docket = docketOff
		if on {
			said.docket = docketOn
		}
	}
	if value, ok := req["renames"]; ok {
		if said.renames, ok = value.(bool); !ok {
			return claimWord{}, errors.New(`"renames" must be a boolean`)
		}
	}
	if value, ok := req["renamed"]; ok {
		if said.renamed, ok = value.(string); !ok {
			return claimWord{}, errors.New(`"renamed" must be a string`)
		}
	}
	return said, nil
}
