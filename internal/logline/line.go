package logline

import (
	"encoding/json/jsontext"
	"encoding/json/v2"

	"docket/internal/log"
	"docket/internal/logjson"
)

// Mark is the part of a line's data that names the change the page or a session
// sent, so that a resend is known. It is empty for a change sent with no id.
type Mark struct {
	Change string `json:"change,omitempty"`
}

// MarkOf returns the Mark of the change id, the zero Mark for "".
func MarkOf(id string) Mark { return Mark{Change: id} }

// ReadPlainMark returns the Mark of the line's data.
func ReadPlainMark(l log.Line) (Mark, error) {
	var mark Mark
	if err := Read(l, &mark); err != nil {
		return Mark{}, err
	}
	return mark, nil
}

// Read puts the data of the line in into, refusing data that does not fit it.
func Read(l log.Line, into any) error {
	if err := json.Unmarshal(l.Data, into); err != nil {
		return log.Refuse(log.Invalid, "data of %s is not valid: %v", l.Action, err)
	}
	return nil
}

// Canonical returns the data as it is written in a state file, so that it is the
// same once it was in one.
func Canonical(data jsontext.Value) (jsontext.Value, error) {
	return json.Marshal(data, logjson.Writing)
}

// ReadMark returns the Mark of the line's data.
func ReadMark(l log.Line) (Mark, error) {
	switch l.Action {
	case ActionPosted:
		d, err := ReadPosted(l)
		return d.Mark, err
	case ActionSent:
		d, err := ReadSent(l)
		return d.Mark, err
	case ActionReportFiled:
		var d Filed
		err := Read(l, &d)
		return d.Mark, err
	case ActionClaimed, ActionLandCalledOff, ActionSessionLeft, ActionReviewed, ActionRenameSettled:
		// These lines are no change. The change of a rename-settled line is that
		// of its rename.
		var keys map[string]jsontext.Value
		return Mark{}, Read(l, &keys)
	}
	return ReadPlainMark(l)
}
