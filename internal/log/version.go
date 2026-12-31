package log

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"

	"docket/internal/logjson"
)

// version is the version of the lines docket writes. A line with no version is of
// version 1, and each older line is turned into this one as it is read.
const version = "2"

// Old is what reading takes of what docket wrote before version 2: a byte that is
// not UTF-8, which is read as U+FFFD, and a name twice, of which the last counts.
// It is for a line of version 1, a state file of an older format and a stored
// page, and nothing else.
var Old = json.JoinOptions(jsontext.AllowInvalidUTF8(true), jsontext.AllowDuplicateNames(true))

// Turn returns the data of a line of version 1 of the action as a line of version
// 2 holds it, or a refusal. The data holds no name twice and nothing that is not
// UTF-8.
type Turn func(action string, data jsontext.Value) (jsontext.Value, error)

// stored is a Line as it is read from a log file.
type stored struct {
	Line

	V jsontext.Value `json:"v,omitzero"`
}

// ReadLine returns the line stored as text, which may end in its newline, as one
// of version 2, and its data as it stands in the text. Every line docket stores
// on its own is read here. A line of version 1 is turned: its data is what Clean
// and then turn make of it. It refuses a version other than 1 and 2, and a line
// of version 2 that has a format in its data, a name twice or anything that is
// not UTF-8. The error is the decoder's or that of turn, and may quote the text.
func ReadLine(text []byte, turn Turn) (line Line, stands jsontext.Value, err error) {
	var found stored
	strict := json.Unmarshal(text, &found)
	if strict != nil {
		found = stored{}
		if err := json.Unmarshal(text, &found, Old); err != nil {
			return Line{}, nil, err
		}
	}
	switch string(found.V) {
	case version:
		if strict != nil {
			return Line{}, nil, strict
		}
		return found.Line, found.Data, checkNoFormat(found.Line)
	case "", "1":
		line = found.Line
		if line.Data, err = Clean(line.Data); err != nil {
			return Line{}, nil, err
		}
		if line.Data, err = turn(line.Action, line.Data); err != nil {
			return Line{}, nil, err
		}
		return line, found.Data, nil
	}
	return Line{}, nil, fmt.Errorf("the line is of the unknown version %s", found.V)
}

// checkNoFormat refuses a line whose data has a format, which only a line of
// version 1 has.
func checkNoFormat(l Line) error {
	var holds struct {
		Format jsontext.Value `json:"format"`
	}
	if json.Unmarshal(l.Data, &holds) == nil && holds.Format != nil {
		return errors.New("data of " + l.Action + " has a format, which a line of version " + version + " has not")
	}
	return nil
}

// Clean returns the JSON value with the last of each name that stands twice, at
// every depth, and U+FFFD for what is not UTF-8. A number keeps its text. A value
// with neither is returned as it is. It fails for a value that is not JSON.
func Clean(value jsontext.Value) (jsontext.Value, error) {
	if len(value) == 0 || value.IsValid() {
		return value, nil
	}
	// The rewrite reads one value and would drop what stands after it.
	if !value.IsValid(Old) {
		return nil, errors.New("not one JSON value")
	}
	var out bytes.Buffer
	if err := clean(jsontext.NewEncoder(&out), value); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(out.Bytes(), []byte("\n")), nil
}

// clean writes value to enc as Clean returns it.
func clean(enc *jsontext.Encoder, value jsontext.Value) error {
	dec := jsontext.NewDecoder(bytes.NewReader(value), Old)
	first, err := dec.ReadToken()
	if err != nil {
		return err
	}
	switch first.Kind() {
	case jsontext.KindBeginObject:
		return cleanObject(enc, dec)
	case jsontext.KindBeginArray:
		return cleanArray(enc, dec)
	case jsontext.KindString:
		return enc.WriteToken(jsontext.String(first.String()))
	}
	return enc.WriteValue(value)
}

// cleanObject writes the object whose start dec has read.
func cleanObject(enc *jsontext.Encoder, dec *jsontext.Decoder) error {
	var names []string
	var values []jsontext.Value
	last := map[string]int{}
	for dec.PeekKind() != jsontext.KindEndObject {
		name, err := dec.ReadToken()
		if err != nil {
			return err
		}
		last[name.String()] = len(names)
		names = append(names, name.String())
		value, err := dec.ReadValue()
		if err != nil {
			return err
		}
		values = append(values, slices.Clone(value))
	}
	if err := enc.WriteToken(jsontext.BeginObject); err != nil {
		return err
	}
	for i, name := range names {
		if last[name] != i {
			continue
		}
		if err := enc.WriteToken(jsontext.String(name)); err != nil {
			return err
		}
		if err := clean(enc, values[i]); err != nil {
			return err
		}
	}
	return enc.WriteToken(jsontext.EndObject)
}

// cleanArray writes the array whose start dec has read.
func cleanArray(enc *jsontext.Encoder, dec *jsontext.Decoder) error {
	if err := enc.WriteToken(jsontext.BeginArray); err != nil {
		return err
	}
	for dec.PeekKind() != jsontext.KindEndArray {
		value, err := dec.ReadValue()
		if err != nil {
			return err
		}
		if err := clean(enc, value); err != nil {
			return err
		}
	}
	return enc.WriteToken(jsontext.EndArray)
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
