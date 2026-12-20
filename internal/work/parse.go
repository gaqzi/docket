// Package work reads the work-status records that dispatchers and workers
// write, and lists them as the units the board shows.
package work

import (
	"errors"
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
}

// Parse reads a record whose first line is "version: 1". It fails on any
// other first line; it ignores a line without a colon and unknown fields.
func Parse(text string) (Record, error) {
	lines := strings.Split(text, "\n")
	if lines[0] != "version: 1" {
		return Record{}, fmt.Errorf("record must start with \"version: 1\", got %q", lines[0])
	}
	var r Record
	for _, line := range lines[1:] {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		r.set(strings.TrimSpace(key), strings.TrimSpace(value))
	}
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

var errNoCwd = errors.New("session file has no cwd")
