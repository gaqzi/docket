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
	// NoColon holds every line that is not blank and has no colon, in file order.
	NoColon []Line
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
func Parse(text string) (Record, error) {
	lines := strings.Split(text, "\n")
	if lines[0] != "version: 1" {
		return Record{}, fmt.Errorf("record must start with \"version: 1\", got %q", lines[0])
	}
	var r Record
	for i, line := range lines[1:] {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			if strings.TrimSpace(line) != "" {
				r.NoColon = append(r.NoColon, Line{Number: i + 2, Text: line})
			}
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
