package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"docket/internal/bd"
	"docket/internal/cost"
	"docket/internal/process"
)

// record is what is read of a bead as bd lists it.
type record struct {
	ID      string    `json:"id"`
	Title   string    `json:"title"`
	Type    string    `json:"issue_type"`
	Status  string    `json:"status"`
	Created time.Time `json:"created_at"`
	Started time.Time `json:"started_at"`
	Closed  time.Time `json:"closed_at"`
}

// selection is the beads whose lines are printed.
type selection struct {
	// ids are in the order printed, and end with "", for the work of no bead,
	// when that line is printed too.
	ids []string
	// changedAfter leaves out the transcripts not changed since.
	changedAfter time.Time
}

// mainCheckout is the main checkout of the git repository holding the current
// directory.
func mainCheckout(ctx context.Context) (string, error) {
	out, err := process.Command(ctx, "git", "rev-parse", "--path-format=absolute", "--git-common-dir").Output()
	if failed, ok := errors.AsType[*exec.ExitError](err); ok {
		return "", fmt.Errorf("ask git for the main checkout: %s: %w", process.FirstLine(string(failed.Stderr)), err)
	}
	if err != nil {
		return "", fmt.Errorf("ask git for the main checkout: %w", err)
	}
	return filepath.Dir(strings.TrimSuffix(string(out), "\n")), nil
}

// listBeads returns every bead of the project at root.
func listBeads(ctx context.Context, root string) ([]cost.Bead, error) {
	out, err := bd.Run(ctx, "bd", root, "list", "--all", "--limit", "0", "--json")
	if err != nil {
		return nil, fmt.Errorf("list the beads of %s: %w", root, err)
	}
	return decodeBeads(out)
}

// decodeBeads reads bd's list; only a bead whose status is closed has Closed.
func decodeBeads(list []byte) ([]cost.Bead, error) {
	var records []record
	if err := json.Unmarshal(list, &records); err != nil {
		return nil, fmt.Errorf("read bd's list of beads: %w", err)
	}
	beads := make([]cost.Bead, len(records))
	for i, r := range records {
		beads[i] = cost.Bead{ID: r.ID, Title: r.Title, Type: r.Type, Created: r.Created.UTC(), Started: r.Started.UTC()}
		if r.Status == "closed" {
			beads[i].Closed = r.Closed.UTC()
		}
	}
	return beads, nil
}

// pickBeads returns the closed beads the command asks for, by when they were
// closed. missing names each id asked for that is no closed bead.
func pickBeads(beads []cost.Bead, asked command) (picked selection, missing error) {
	byID := map[string]cost.Bead{}
	for _, b := range beads {
		byID[b.ID] = b
	}
	wanted := beads
	if len(asked.ids) > 0 {
		wanted = nil
		var faults []error
		for _, id := range asked.ids {
			b, known := byID[id]
			switch {
			case !known:
				faults = append(faults, fmt.Errorf("no bead %q", id))
			case b.Closed.IsZero():
				faults = append(faults, fmt.Errorf("bead %q is not closed", id))
			default:
				wanted = append(wanted, b)
			}
		}
		missing = errors.Join(faults...)
	}
	var closed []cost.Bead
	for _, b := range wanted {
		if !b.Closed.IsZero() && !b.Closed.Before(asked.since) {
			closed = append(closed, b)
		}
	}
	slices.SortFunc(closed, func(a, b cost.Bead) int {
		return cmp.Or(a.Closed.Compare(b.Closed), cmp.Compare(a.ID, b.ID))
	})
	for _, b := range slices.Compact(closed) {
		picked.ids = append(picked.ids, b.ID)
	}
	if !asked.since.IsZero() && len(closed) > 0 {
		picked.changedAfter = slices.MinFunc(closed, func(a, b cost.Bead) int { return a.Created.Compare(b.Created) }).Created
	}
	if asked.since.IsZero() && len(asked.ids) == 0 {
		picked.ids = append(picked.ids, "")
	}
	return picked, missing
}
