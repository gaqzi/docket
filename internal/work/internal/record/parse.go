// Package record parses one work-status record, the file that dispatchers and
// workers write for a unit of work.
package record

import (
	"fmt"
	"strings"
)

// Record is one parsed work-status file. Every value is the text after the
// first colon of its line; a field the file leaves out is empty.
type Record struct {
	Unit       string
	Title      string
	Mode       string
	Project    string
	Session    string
	SessionPID string
	Standing   string
	State      string
	Asked      string
	Step       string
	MainAt     string
	WaitingOn  string
	Why        string
	AnswerIn   string
	Land       string
	Branch     string
	At         string
	// Leftover holds every "leftover" line, in file order.
	Leftover []string
	// NoColon holds every line that is not blank and has no colon, in file order.
	NoColon []Line
	// Progress is the record's progress group, nil when the record has none
	// that is whole and can be read.
	Progress *Progress
	// UnreadableProgress holds every line of the progress group whose value
	// cannot be read, in file order.
	UnreadableProgress []Line
	// MissingProgress holds the key of every line the progress group needs and
	// lacks, in the contract's order; nil when the record has no line of the
	// group.
	MissingProgress []string
}

// Line is one record line as written: its number, counted from 1 at the
// "version: 1" line, and its text.
type Line struct {
	Number int
	Text   string
}

// Parse reads a record whose first line is "version: 1". It fails on any
// other first line. It ignores unknown fields; it ignores a line without a
// colon too, but returns each such line, unless it is blank, in Record.NoColon.
// It returns each line with a progress value it cannot read in
// Record.UnreadableProgress; of a key on two lines it judges only the last.
// For a progress group that lacks a line it needs, it returns the missing keys
// in Record.MissingProgress.
func Parse(text string) (Record, error) {
	lines := strings.Split(text, "\n")
	if lines[0] != "version: 1" {
		return Record{}, fmt.Errorf("record must start with \"version: 1\", got %q", lines[0])
	}
	var r Record
	values := map[string]string{}
	written := map[string]Line{}
	for i, line := range lines[1:] {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			if strings.TrimSpace(line) != "" {
				r.NoColon = append(r.NoColon, Line{Number: i + 2, Text: line})
			}
			continue
		}
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		values[key] = value
		written[key] = Line{Number: i + 2, Text: line}
		r.set(key, value)
	}
	r.Progress, r.UnreadableProgress = progressOf(values, written)
	r.MissingProgress = missingProgress(written)
	return r, nil
}

func (r *Record) set(key, value string) {
	fields := map[string]*string{
		"unit": &r.Unit, "title": &r.Title, "mode": &r.Mode, "project": &r.Project,
		"session": &r.Session, "session pid": &r.SessionPID, "standing": &r.Standing,
		"state": &r.State, "asked": &r.Asked, "step": &r.Step, "main at": &r.MainAt,
		"waiting on": &r.WaitingOn, "why": &r.Why, "answer in": &r.AnswerIn,
		"land": &r.Land, "branch": &r.Branch, "at": &r.At,
	}
	if key == "leftover" {
		r.Leftover = append(r.Leftover, value)
	} else if field, ok := fields[key]; ok {
		*field = value
	}
}
