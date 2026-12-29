package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"docket/internal/cost"
)

// reader reads the line of one bead's transcripts, as *cost.Transcripts does.
type reader interface {
	Line(id string, changedAfter time.Time) (cost.Line, bool, []cost.Skipped, error)
}

// writeLines writes to stdout a JSON line for each bead picked that has one,
// and to stderr the transcripts with rows that were passed over. A bead whose
// transcripts cannot be read gets no line and is in the error returned, with
// the others still written; a failed write ends it.
func writeLines(stdout, stderr io.Writer, transcripts reader, picked selection) error {
	encoder := json.NewEncoder(stdout)
	var unread []error
	for _, id := range picked.ids {
		line, found, skipped, err := transcripts.Line(id, picked.changedAfter)
		if err != nil {
			unread = append(unread, fmt.Errorf("count bead %q: %w", id, err))
			continue
		}
		if err := writeSkipped(stderr, skipped); err != nil {
			return err
		}
		if !found {
			continue
		}
		if err := encoder.Encode(line); err != nil {
			return fmt.Errorf("write the line of bead %q: %w", id, err)
		}
	}
	return errors.Join(unread...)
}

func writeSkipped(w io.Writer, skipped []cost.Skipped) error {
	for _, s := range skipped {
		if _, err := fmt.Fprintf(w, "cost: passed over %d rows that are not JSON in %s\n", s.Rows, s.File); err != nil {
			return fmt.Errorf("report the rows passed over in %s: %w", s.File, err)
		}
	}
	return nil
}
