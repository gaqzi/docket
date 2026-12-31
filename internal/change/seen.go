// Package change takes a change once, however often it is sent. What a change
// does is not of it, nor is reading the header its id comes in. The change id of an
// open report is in report, as it is looked for among the reports.
package change

import (
	"encoding/json/v2"
	"fmt"

	"docket/internal/log"
	"docket/internal/log/projection"
	"docket/internal/logjson"
	"docket/internal/logline"
)

// Seen are the changes already taken: the line of each change id of the current
// log file and of the one before it, its data cut down to what the reply takes.
// They change by a line alone, told to their Projection, and by Remember. Seen is
// not safe for concurrent use.
type Seen struct {
	file file
}

// New returns a Seen that has taken no change.
func New() *Seen {
	return &Seen{file: file{This: map[string]log.Line{}, Last: map[string]log.Line{}}}
}

// Projection returns what the Seen takes of the log, and its state file.
func (s *Seen) Projection() projection.Projection {
	return projection.Projection{Name: "resends", Format: 3, Holds: &s.file, Takes: map[string]projection.Plan{log.ActionOpened: s.file.planOpened}, Every: s.file.planMarked}
}

// First returns the line logged for the change id, its data cut down to a Reply,
// and whether one was, in this log file or the one before it.
func (s *Seen) First(id string) (log.Line, bool) {
	for _, lines := range []map[string]log.Line{s.file.This, s.file.Last} {
		if l, ok := lines[id]; ok {
			return l, true
		}
	}
	return log.Line{}, false
}

// Remember keeps the line for its change id, as one of the log file before this
// one. It refuses, with a *log.RefusalError, a line it cannot read the change id
// of or that has none.
func (s *Seen) Remember(l log.Line) error {
	mark, err := logline.ReadMark(l)
	if err != nil {
		return err
	}
	if mark.Change == "" {
		return log.Refuse(log.Invalid, "data of %s has no change", l.Action)
	}
	reply, err := onlyReply(l)
	if err != nil {
		return err
	}
	s.file.Last[mark.Change] = reply
	return nil
}

// file is what the state file of the changes holds, under the names of its
// fields.
type file struct {
	// This and Last are those of the current log file and of the one before it.
	This, Last map[string]log.Line
}

func (f *file) planOpened(log.Line) (func(), error) {
	return func() { f.This, f.Last = map[string]log.Line{}, f.This }, nil
}

func (f *file) planMarked(l log.Line) (func(), error) {
	mark, err := logline.ReadMark(l)
	if err != nil || mark.Change == "" {
		return nil, err
	}
	reply, err := onlyReply(l)
	if err != nil {
		return nil, err
	}
	return func() { f.This[mark.Change] = reply }, nil
}

// Reply is what the reply to a change takes from the data of its line. Prompt is
// the prompt's id.
type Reply struct {
	Thread  string   `json:"card,omitempty"`
	Threads []string `json:"cards,omitempty"`
	Prompt  string   `json:"batch,omitempty"`
	ID      string   `json:"id,omitempty"`
	Asks    []AskID  `json:"asks,omitempty"`
	// TabLabel and Tab are those of a started session.
	TabLabel string `json:"token,omitempty"`
	Tab      string `json:"window,omitempty"`
}

// AskID is the id a posted ask was given.
type AskID struct {
	ID string `json:"id"`
}

// onlyReply returns the line with its data cut down to a Reply.
func onlyReply(l log.Line) (log.Line, error) {
	var reply Reply
	if err := logline.Read(l, &reply); err != nil {
		return log.Line{}, err
	}
	data, err := json.Marshal(reply, logjson.Writing)
	if err != nil {
		return log.Line{}, fmt.Errorf("cannot keep the reply to line %d: %w", l.Seq, err)
	}
	l.Data = data
	return l, nil
}
