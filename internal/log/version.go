package log

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"

	"docket/internal/logjson"
)

// version is the version of the lines docket writes. A line with no version is of
// version 1.
const version = "3"

// stored is a Line as it is read from a log file.
type stored struct {
	Line

	V jsontext.Value `json:"v,omitzero"`
}

// ReadLine returns the line stored as text, which may end in its newline, with
// its data as it stands. Every line docket stores on its own is read here. It
// refuses a version other than 1, 2 and 3, a name twice, anything that is not
// UTF-8, and a line of version 2 or 3 that has a format in its data. The error
// may quote the text.
//
// A line of version 2 lacks only what version 3 added, the withoutDirenv of
// session.started, so it is returned as it stands.
func ReadLine(text []byte) (Line, error) {
	var found stored
	if err := json.Unmarshal(text, &found); err != nil {
		return Line{}, err
	}
	switch string(found.V) {
	case "2", version:
		return found.Line, checkNoFormat(found.Line)
	case "", "1":
		return found.Line, nil
	}
	return Line{}, fmt.Errorf("the line is of the unknown version %s", found.V)
}

// checkNoFormat refuses a line whose data has a format, which only a line of
// version 1 has.
func checkNoFormat(l Line) error {
	var holds struct {
		Format jsontext.Value `json:"format"`
	}
	if json.Unmarshal(l.Data, &holds) == nil && holds.Format != nil {
		return errors.New("data of " + l.Action + " has a format, which only a line of version 1 has")
	}
	return nil
}

// writeLine returns the line as a log file holds it, its version first, without a
// newline.
func writeLine(line Line) ([]byte, error) {
	text, err := json.Marshal(line, logjson.Writing)
	if err != nil {
		return nil, err
	}
	return append([]byte(`{"v":`+version+`,`), text[1:]...), nil
}
