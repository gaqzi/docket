package main

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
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

// printed keeps what scripts read of a line in the bytes it always had: <, >, &
// and U+2028 escaped, the names of a map sorted and null for a list or a map
// that was never set.
var printed = json.JoinOptions(
	jsontext.EscapeForHTML(true), jsontext.EscapeForJS(true),
	json.Deterministic(true), json.FormatNilSliceAsNull(true), json.FormatNilMapAsNull(true),
)

// writeLines writes to stdout a JSON line for each bead picked that has one,
// and to stderr the transcripts with rows that were passed over. A bead whose
// transcripts cannot be read gets no line and is in the error returned, with
// the others still written; a failed write ends it.
func writeLines(stdout, stderr io.Writer, transcripts reader, picked selection) error {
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
		if err := writeLine(stdout, line); err != nil {
			return fmt.Errorf("write the line of bead %q: %w", id, err)
		}
	}
	return errors.Join(unread...)
}

// writeLine writes one line in one write, whose error is the writer's own.
func writeLine(stdout io.Writer, line cost.Line) error {
	data, err := json.Marshal(line, printed)
	if err != nil {
		return err
	}
	_, err = stdout.Write(append(data, '\n'))
	return err
}

func writeSkipped(w io.Writer, skipped []cost.Skipped) error {
	for _, s := range skipped {
		if _, err := fmt.Fprintf(w, "cost: passed over %d rows that are not JSON in %s\n", s.Rows, s.File); err != nil {
			return fmt.Errorf("report the rows passed over in %s: %w", s.File, err)
		}
	}
	return nil
}
