package board

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"docket/internal/log"
	"docket/internal/log/projection"
	"docket/internal/logline"
	"docket/internal/thread"
)

// projections is what the state files hold of what board keeps itself; a thing
// with a package of its own keeps that there. Each here is a type of its own
// whose methods see no other, so that it changes by a line alone. Every field of
// them is exported, as encoding/json leaves out any other in silence.
type projections struct {
	sessions

	reports       reports
	answers       answers
	units         units
	notifications notifications
	resends       resends
	scheduler     scheduler
}

func newProjections() projections {
	return projections{
		reports: reports{Open: map[string]log.Line{}, InBead: map[string]beadedReport{}},
		States:  map[string]*heldState{}, Names: map[string]sessionName{}, Off: map[string]bool{},
		EndedAt: map[string]int{}, Tabs: map[string]tab{}, LeftRemoved: map[string]bool{},
		answers: answers{MessagesChanged: map[string]int{}},
		units:   units{Statuses: map[string]map[string]json.RawMessage{}},
		resends: resends{This: map[string]log.Line{}, Last: map[string]log.Line{}},
	}
}

// reports are the reports not reviewed and those in a bead not closed.
type reports struct {
	// Last is the number of the last report id given.
	Last int
	// Open holds the line that filed each report not reviewed.
	Open map[string]log.Line
	// InBead holds each report in a bead.
	InBead map[string]beadedReport
	// Recovered says that the reports reviewed before docket kept InBead have
	// been gone through.
	Recovered bool
}

// beadedReport is what is kept of a report in a bead. At, Text and Files are
// empty for one whose line was in no log file kept when it was recovered.
type beadedReport struct {
	At    *time.Time `json:",omitempty"`
	Text  string     `json:",omitempty"`
	Files []string   `json:",omitempty"`
	Bead  string
}

// newBeadedReport returns what is kept of a report gone into the bead. No files
// are nil, as a state file reads them back.
func newBeadedReport(at *time.Time, text string, files []string, bead string) beadedReport {
	if len(files) == 0 {
		files = nil
	}
	return beadedReport{At: at, Text: text, Files: files, Bead: bead}
}

func (r *reports) planLogStarted(l log.Line) (func(), error) {
	return planNumber(l, "r", func(d log.Started) string { return d.Report }, &r.Last)
}

func (r *reports) planFiled(l log.Line) (func(), error) {
	var d logline.Filed
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	if d.ID == "" {
		return nil, log.Refuse(log.Invalid, "report id is empty")
	}
	var keys map[string]json.RawMessage
	if err := logline.Read(l, &keys); err != nil {
		return nil, err
	}
	if page, present := keys["page"]; present && d.Page != logline.PageFolder {
		return nil, log.Refuse(log.Invalid, "report %s has an unknown page format %s", d.ID, page)
	}
	if _, held := r.Open[d.ID]; held {
		return nil, log.Refuse(log.Conflict, "report %s already filed", d.ID)
	}
	data, err := logline.Canonical(l.Data)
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
	var d logline.Reviewed
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	filedLine, open := r.Open[d.ID]
	if d.Bead == "" || !open {
		return func() { delete(r.Open, d.ID) }, nil
	}
	var filed logline.Filed
	if err := logline.Read(filedLine, &filed); err != nil {
		return nil, err
	}
	held := newBeadedReport(&filedLine.At, filed.Text, filed.Attachments, d.Bead)
	return func() {
		delete(r.Open, d.ID)
		r.InBead[d.ID] = held
	}, nil
}

func (r *reports) planClosed(l log.Line) (func(), error) {
	var d logline.ReportClosed
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	return func() { delete(r.InBead, d.ID) }, nil
}

func (r *reports) planRecovered(l log.Line) (func(), error) {
	var d logline.ReportRecovered
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	held := newBeadedReport(d.At, d.Text, d.Files, d.Bead)
	return func() { r.InBead[d.ID] = held }, nil
}

func (r *reports) planAllRecovered(l log.Line) (func(), error) {
	if _, err := projection.Nothing(l); err != nil {
		return nil, err
	}
	return func() { r.Recovered = true }, nil
}

// markedLine returns the line that filed an open report under the change id.
func (r *reports) markedLine(id string) (log.Line, bool) {
	for _, l := range r.Open {
		var mark logline.Mark
		if id != "" && json.Unmarshal(l.Data, &mark) == nil && mark.Change == id {
			return l, true
		}
	}
	return log.Line{}, false
}

// OpenReports returns the id of each report not reviewed, sorted.
func (s *State) OpenReports() []string { return slices.Sorted(maps.Keys(s.reports.Open)) }

// ListedReport is a report not reviewed, or in a bead not closed, as the list
// shows it: the first line of its text, cut, or else the names of its files. AtMillis
// is when it was filed, in milliseconds since 1970 in UTC. AtMillis is nil, and
// Text and Files empty, for one whose line is in no log file kept.
type ListedReport struct {
	ID       string   `json:"id"`
	AtMillis *int64   `json:"at,omitempty"`
	Text     string   `json:"text,omitempty"`
	Files    []string `json:"files,omitempty"`
	Bead     string   `json:"bead,omitempty"`
}

// listedTextRunes is how many characters of a report's first line the list shows.
const listedTextRunes = 140

// listed returns the report as the list shows it.
func listed(id string, at *time.Time, text string, files []string, bead string) ListedReport {
	shown := ListedReport{ID: id, Text: listedText(text), Bead: bead}
	if at != nil {
		millis := at.UnixMilli()
		shown.AtMillis = &millis
	}
	if shown.Text == "" && len(files) > 0 {
		shown.Files = slices.Clone(files)
	}
	return shown
}

// listedText is the first line of text that is not blank, trimmed, and cut with
// "…" after listedTextRunes characters.
func listedText(text string) string {
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if runes := []rune(line); len(runes) > listedTextRunes {
			return string(runes[:listedTextRunes]) + "…"
		}
		return line
	}
	return ""
}

// ListedReports returns the reports not reviewed and those in a bead, by number,
// never nil.
func (s *State) ListedReports() []ListedReport {
	out := []ListedReport{}
	for id, l := range s.reports.Open {
		var filed logline.Filed
		// planFiled has decoded the data of every line kept.
		if logline.Read(l, &filed) != nil {
			panic("invariant: the data of each open report's line decodes")
		}
		out = append(out, listed(id, &l.At, filed.Text, filed.Attachments, ""))
	}
	for id, held := range s.reports.InBead {
		out = append(out, listed(id, held.At, held.Text, held.Files, held.Bead))
	}
	slices.SortFunc(out, func(a, b ListedReport) int {
		first, _ := idNumber("r", a.ID)
		second, _ := idNumber("r", b.ID)
		return cmp.Or(cmp.Compare(first, second), cmp.Compare(a.ID, b.ID))
	})
	return out
}

// BeadedReports returns the bead of each report in one.
func (s *State) BeadedReports() map[string]string {
	beads := make(map[string]string, len(s.reports.InBead))
	for id, held := range s.reports.InBead {
		beads[id] = held.Bead
	}
	return beads
}

// HoldsReport reports whether the report is not reviewed or in a bead.
func (s *State) HoldsReport(id string) bool {
	_, open := s.reports.Open[id]
	_, beaded := s.reports.InBead[id]
	return open || beaded
}

// ReportsRecovered reports whether the older reports have been gone through.
func (s *State) ReportsRecovered() bool { return s.reports.Recovered }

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
	d, err := logline.ReadSent(l)
	if err != nil {
		return nil, err
	}
	return func() {
		a.Waiting = append(a.Waiting, batch{ID: d.Batch, Session: d.Session, Text: thread.TextOf(d.Answers)})
		a.Last++
	}, nil
}

func (a *answers) planClaimed(l log.Line) (func(), error) {
	var d logline.Claimed
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	i := slices.IndexFunc(a.Waiting, func(b batch) bool { return b.ID == d.Batch })
	if i < 0 {
		return nil, log.Refuse(log.NotFound, "unknown batch %s", d.Batch)
	}
	return func() {
		if claimed := a.Waiting[i]; claimed.Kind == logline.MessageKind {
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
	var d logline.UnitLeft
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	data, err := logline.Canonical(l.Data)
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
	var d logline.UnitLeft
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	return func() {
		delete(u.Statuses[d.Project], d.Unit)
		if len(u.Statuses[d.Project]) == 0 {
			delete(u.Statuses, d.Project)
		}
	}, nil
}

// leaving returns the line of each unit that found does not report.
func (u *units) leaving(found func(project, unit string) bool) []log.Entry {
	var lines []log.Entry
	for _, project := range slices.Sorted(maps.Keys(u.Statuses)) {
		for _, unit := range slices.Sorted(maps.Keys(u.Statuses[project])) {
			if !found(project, unit) {
				lines = append(lines, log.Entry{Action: logline.ActionUnitLeft, Data: logline.UnitLeft{Project: project, Unit: unit}})
			}
		}
	}
	return lines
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
	mark, err := logline.ReadMark(l)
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
	if err := logline.Read(l, &reply); err != nil {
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
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	id := pick(d)
	if id == "" {
		return func() { *last = 0 }, nil
	}
	number, ok := idNumber(prefix, id)
	if !ok {
		return nil, log.Refuse(log.Invalid, "data of %s has %q for a %s id", l.Action, id, prefix)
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
