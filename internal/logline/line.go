package logline

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"strconv"

	"docket/internal/log"
	"docket/internal/logjson"
)

// formatChange is the Mark.Format of a line that carries a change id.
const formatChange = "change"

// Mark is the part of a line's data that names the change the page or a session
// sent, so that a resend is known. It is empty for a change sent with no id.
type Mark struct {
	Change string `json:"change,omitempty"`
	Format string `json:"format,omitempty"`
}

// MarkOf returns the Mark of the change id, the zero Mark for "".
func MarkOf(id string) Mark {
	if id == "" {
		return Mark{}
	}
	return Mark{Change: id, Format: formatChange}
}

// ReadPlainMark returns the Mark of the line's data, refusing a format it does not
// know.
func ReadPlainMark(l log.Line) (Mark, error) {
	var keys map[string]jsontext.Value
	if err := Read(l, &keys); err != nil {
		return Mark{}, err
	}
	if format, present := keys["format"]; present && string(format) != strconv.Quote(formatChange) {
		return Mark{}, log.Refuse(log.Invalid, "data of %s has an unknown format %s", l.Action, format)
	}
	var mark Mark
	if err := Read(l, &mark); err != nil {
		return Mark{}, err
	}
	return mark, nil
}

// Read puts the data of the line in into, refusing data that does not fit it.
func Read(l log.Line, into any) error {
	if err := json.Unmarshal(l.Data, into, logjson.Reading); err != nil {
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
	// These lines have formats of their own.
	switch l.Action {
	case ActionPosted:
		return readPostedMark(l)
	case ActionSent:
		return readSentMark(l)
	case ActionReportFiled:
		return readFiledMark(l)
	case ActionSessionState:
		return readStateMark(l)
	case ActionSessionLeft:
		return readLeftMark(l)
	case ActionReviewed:
		return readReviewedMark(l)
	case ActionClaimed:
		return readClaimedMark(l)
	case ActionLandCalledOff:
		return readCalledOffMark(l)
	case ActionRenameSettled:
		return readRenameSettledMark(l)
	}
	return ReadPlainMark(l)
}
