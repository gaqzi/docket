package board

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"docket/internal/log"
)

// projections is what the state files hold. Each is a type of its own whose
// methods see no other, so that it changes by a line alone. Every field of them is
// exported, as encoding/json leaves out any other in silence.
type projections struct {
	sessions

	reports       reports
	answers       answers
	units         units
	notifications notifications
	resends       resends
	scheduler     scheduler
	feed          feed
}

func newProjections() projections {
	return projections{
		reports: reports{Open: map[string]log.Line{}},
		States:  map[string]*heldState{}, Names: map[string]sessionName{}, Off: map[string]bool{},
		EndedAt: map[string]int{}, Tabs: map[string]tab{}, LeftRemoved: map[string]bool{},
		answers: answers{MessagesChanged: map[string]int{}},
		units:   units{Statuses: map[string]map[string]json.RawMessage{}},
		resends: resends{This: map[string]log.Line{}, Last: map[string]log.Line{}},
	}
}

// reports are the reports not reviewed.
type reports struct {
	// Last is the number of the last report id given.
	Last int
	// Open holds the line that filed each of them.
	Open map[string]log.Line
}

func (r *reports) planLogStarted(l log.Line) (func(), error) {
	return planNumber(l, "r", func(d log.Started) string { return d.Report }, &r.Last)
}

func (r *reports) planFiled(l log.Line) (func(), error) {
	var d Filed
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	if d.ID == "" {
		return nil, refuse(Invalid, "report id is empty")
	}
	var keys map[string]json.RawMessage
	if err := decode(l, &keys); err != nil {
		return nil, err
	}
	if page, present := keys["page"]; present && d.Page != PageFolder {
		return nil, refuse(Invalid, "report %s has an unknown page format %s", d.ID, page)
	}
	if _, held := r.Open[d.ID]; held {
		return nil, refuse(Conflict, "report %s already filed", d.ID)
	}
	data, err := canonical(l.Data)
	if err != nil {
		return nil, err
	}
	l.Data = data
	return func() {
		r.Open[d.ID] = l
		r.Last++
	}, nil
}

func (r *reports) planReviewed(l log.Line) (func(), error) {
	var d Reviewed
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	return func() { delete(r.Open, d.ID) }, nil
}

// markedLine returns the line that filed an open report under the change id.
func (r *reports) markedLine(id string) (log.Line, bool) {
	for _, l := range r.Open {
		var mark Mark
		if id != "" && json.Unmarshal(l.Data, &mark) == nil && mark.Change == id {
			return l, true
		}
	}
	return log.Line{}, false
}

// OpenReports returns the id of each report not reviewed, sorted.
func (s *State) OpenReports() []string { return slices.Sorted(maps.Keys(s.reports.Open)) }

// OpenReportSeqs returns the seq of the line of each report not reviewed.
func (s *State) OpenReportSeqs() []int {
	var seqs []int
	for _, l := range s.reports.Open {
		seqs = append(seqs, l.Seq)
	}
	return seqs
}

// Statuses returns the data of the last status line of each unit.
func (s *State) Statuses() []json.RawMessage {
	var statuses []json.RawMessage
	for _, of := range s.units.Statuses {
		statuses = append(statuses, slices.Collect(maps.Values(of))...)
	}
	return statuses
}

// answers are the answers and the messages no session has picked up.
type answers struct {
	// Last is the number of the last batch id given.
	Last int
	// Waiting are the batches, oldest first.
	Waiting []batch
	// MessagesChanged holds the seq of the last line of the current log file that
	// added, claimed or dropped a message of each session.
	MessagesChanged map[string]int
}

// batch is what a claim gives out. Kind and Change, the change id it was sent
// with, are set for a message only.
type batch struct {
	ID, Session, Text string
	Kind, Change      string
}

func (a *answers) planLogStarted(l log.Line) (func(), error) {
	return planNumber(l, "b", func(d log.Started) string { return d.Batch }, &a.Last)
}

func (a *answers) planSent(l log.Line) (func(), error) {
	d, err := readSent(l)
	if err != nil {
		return nil, err
	}
	return func() {
		a.Waiting = append(a.Waiting, batch{ID: d.Batch, Session: d.Session, Text: batchText(d.Answers)})
		a.Last++
	}, nil
}

func (a *answers) planClaimed(l log.Line) (func(), error) {
	var d Claimed
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	i := slices.IndexFunc(a.Waiting, func(b batch) bool { return b.ID == d.Batch })
	if i < 0 {
		return nil, refuse(NotFound, "unknown batch %s", d.Batch)
	}
	return func() {
		if claimed := a.Waiting[i]; claimed.Kind == messageKind {
			a.MessagesChanged[claimed.Session] = l.Seq
		}
		a.Waiting = slices.Delete(a.Waiting, i, i+1)
	}, nil
}

// units are the units of work docket has found.
type units struct {
	// Statuses holds the data of the last status line of each, by project and then
	// unit.
	Statuses map[string]map[string]json.RawMessage
}

func (u *units) planStatus(l log.Line) (func(), error) {
	var d UnitLeft
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	data, err := canonical(l.Data)
	if err != nil {
		return nil, err
	}
	return func() {
		of := u.Statuses[d.Project]
		if of == nil {
			of = map[string]json.RawMessage{}
			u.Statuses[d.Project] = of
		}
		of[d.Unit] = data
	}, nil
}

func (u *units) planLeft(l log.Line) (func(), error) {
	var d UnitLeft
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	return func() {
		delete(u.Statuses[d.Project], d.Unit)
		if len(u.Statuses[d.Project]) == 0 {
			delete(u.Statuses, d.Project)
		}
	}, nil
}

// resends hold the line of each change id, its data cut down to what the reply
// takes.
type resends struct {
	// This and Last are those of the current log file and of the one before it.
	This, Last map[string]log.Line
}

func (r *resends) planOpened(log.Line) (func(), error) {
	return func() { r.This, r.Last = map[string]log.Line{}, r.This }, nil
}

func (r *resends) planMarked(l log.Line) (func(), error) {
	mark, err := markOf(l)
	if err != nil || mark.Change == "" {
		return nil, err
	}
	reply, err := onlyReply(l)
	if err != nil {
		return nil, err
	}
	return func() { r.This[mark.Change] = reply }, nil
}

// Reply is what the reply to a change takes from the data of its line.
type Reply struct {
	Card  string   `json:"card,omitempty"`
	Cards []string `json:"cards,omitempty"`
	Batch string   `json:"batch,omitempty"`
	ID    string   `json:"id,omitempty"`
	Asks  []AskID  `json:"asks,omitempty"`
	// Token and Window are those of a started session.
	Token  string `json:"token,omitempty"`
	Window string `json:"window,omitempty"`
}

// AskID is the id a posted ask was given.
type AskID struct {
	ID string `json:"id"`
}

// onlyReply returns the line with its data cut down to a Reply.
func onlyReply(l log.Line) (log.Line, error) {
	var reply Reply
	if err := decode(l, &reply); err != nil {
		return log.Line{}, err
	}
	data, err := json.Marshal(reply)
	if err != nil {
		return log.Line{}, fmt.Errorf("cannot keep the reply to line %d: %w", l.Seq, err)
	}
	l.Data = data
	return l, nil
}

// planNumber takes a log.started line, which holds the last id given in the files
// before it: last becomes the number of the one that pick returns.
func planNumber(l log.Line, prefix string, pick func(log.Started) string, last *int) (func(), error) {
	var d log.Started
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	id := pick(d)
	if id == "" {
		return func() { *last = 0 }, nil
	}
	number, ok := idNumber(prefix, id)
	if !ok {
		return nil, refuse(Invalid, "data of %s has %q for a %s id", l.Action, id, prefix)
	}
	return func() { *last = number }, nil
}

// idNumber returns the number of an id with the prefix, as 12 of "c12", and
// whether id is one.
func idNumber(prefix, id string) (int, bool) {
	digits, found := strings.CutPrefix(id, prefix)
	number, err := strconv.Atoi(digits)
	return number, found && err == nil && number > 0 && digits == strconv.Itoa(number)
}

// canonical returns the data as json.Marshal writes it, so that it is the same
// once it was in a state file.
func canonical(data json.RawMessage) (json.RawMessage, error) { return json.Marshal(data) }
