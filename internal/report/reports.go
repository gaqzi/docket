// Package report is what you file about docket itself: the reports not reviewed
// and those in a bead not closed, which of those a closed bead closes, how the
// list shows them, what a report may hold and what a review of one may say became
// of it. Reading a request, a report's folder, a bead or the log's files is not
// of it, nor is storing what was uploaded or checking what the saved page holds.
package report

import (
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"docket/internal/log"
	"docket/internal/log/projection"
	"docket/internal/logjson"
	"docket/internal/logline"
)

// Reports are the reports not reviewed and those in a bead not closed. It changes
// by a line alone, told to its Projection, and is not safe for concurrent use.
type Reports struct {
	file reports
}

// New returns an empty Reports.
func New() *Reports {
	return &Reports{file: reports{Open: map[string]log.Line{}, InBead: map[string]beadedReport{}}}
}

// Projection returns what the Reports takes of the log, and its state file.
func (r *Reports) Projection() projection.Projection {
	return projection.Projection{Name: "reports", Format: 3, Holds: &r.file, Takes: map[string]projection.Plan{
		log.ActionOpened: projection.Nothing, log.ActionStarted: r.file.planLogStarted,
		logline.ActionReportFiled: r.file.planFiled, logline.ActionReviewed: r.file.planReviewed,
		logline.ActionReportClosed: r.file.planClosed, logline.ActionReportRecovered: r.file.planRecovered,
		logline.ActionReportsRecovered: r.file.planAllRecovered,
	}}
}

// reports is what the state file of the reports holds, under the names of its
// fields.
type reports struct {
	// Last is the number of the last report id given.
	Last int
	// Open holds the line that filed each report not reviewed.
	Open map[string]log.Line
	// InBead holds each report in a bead.
	InBead map[string]beadedReport
	// Recovered was set by an earlier docket. Nothing reads it.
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
	last, err := logline.LastGiven(l, "r", func(d log.Started) string { return d.Report })
	if err != nil {
		return nil, err
	}
	return func() { r.Last = last }, nil
}

func (r *reports) planFiled(l log.Line) (func(), error) {
	var d logline.Filed
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	if d.ID == "" {
		return nil, log.Refuse(log.Invalid, "report id is empty")
	}
	var keys map[string]jsontext.Value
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

// NextID returns the id the next report gets.
func (r *Reports) NextID() string {
	return fmt.Sprintf("r%d", r.file.Last+1)
}

// Filed returns the data of the line that filed the report, until docket has
// logged that it is reviewed.
func (r *Reports) Filed(id string) (jsontext.Value, bool) {
	l, ok := r.file.Open[id]
	return l.Data, ok
}

// FiledWith returns the line that filed a report not reviewed under the change
// id.
func (r *Reports) FiledWith(change string) (log.Line, bool) {
	for _, l := range r.file.Open {
		var mark logline.Mark
		if change != "" && json.Unmarshal(l.Data, &mark, logjson.Reading) == nil && mark.Change == change {
			return l, true
		}
	}
	return log.Line{}, false
}

// Open returns the id of each report not reviewed, sorted.
func (r *Reports) Open() []string { return slices.Sorted(maps.Keys(r.file.Open)) }

// Entry is a report not reviewed, or in a bead not closed, as the list shows it:
// the first line of its text, cut, or else the names of its files. AtMillis is
// when it was filed, in milliseconds since 1970 in UTC. AtMillis is nil, and
// Text and Files empty, for one whose line is in no log file kept.
type Entry struct {
	ID       string   `json:"id"`
	AtMillis *int64   `json:"at,omitempty"`
	Text     string   `json:"text,omitempty"`
	Files    []string `json:"files,omitempty"`
	Bead     string   `json:"bead,omitempty"`
}

// listedTextRunes is how many characters of a report's first line the list shows.
const listedTextRunes = 140

// listed returns the report as the list shows it.
func listed(id string, at *time.Time, text string, files []string, bead string) Entry {
	shown := Entry{ID: id, Text: listedText(text), Bead: bead}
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

// Listed returns the reports not reviewed and those in a bead, by number, never
// nil.
func (r *Reports) Listed() []Entry {
	out := []Entry{}
	for id, l := range r.file.Open {
		var filed logline.Filed
		// planFiled has decoded the data of every line kept.
		if logline.Read(l, &filed) != nil {
			panic("invariant: the data of each open report's line decodes")
		}
		out = append(out, listed(id, &l.At, filed.Text, filed.Attachments, ""))
	}
	for id, held := range r.file.InBead {
		out = append(out, listed(id, held.At, held.Text, held.Files, held.Bead))
	}
	slices.SortFunc(out, func(a, b Entry) int {
		first, _ := logline.Number("r", a.ID)
		second, _ := logline.Number("r", b.ID)
		return cmp.Or(cmp.Compare(first, second), cmp.Compare(a.ID, b.ID))
	})
	return out
}

// InBeads returns the bead of each report in one.
func (r *Reports) InBeads() map[string]string {
	beads := make(map[string]string, len(r.file.InBead))
	for id, held := range r.file.InBead {
		beads[id] = held.Bead
	}
	return beads
}

// Closed returns, for each report in one of the closed beads, what the line that
// says so holds, by report id. The caller holds the lock: Reports is not safe for
// concurrent use.
func (r *Reports) Closed(beads map[string]bool) []logline.ReportClosed {
	var closed []logline.ReportClosed
	for _, id := range slices.Sorted(maps.Keys(r.file.InBead)) {
		if bead := r.file.InBead[id].Bead; beads[bead] {
			closed = append(closed, logline.ReportClosed{ID: id, Bead: bead})
		}
	}
	return closed
}

// Beads returns each bead of the reports once, sorted.
func Beads(byReport map[string]string) []string {
	return slices.Compact(slices.Sorted(maps.Values(byReport)))
}
