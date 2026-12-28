package logline

import (
	"encoding/json"
	"slices"
	"strconv"
	"time"

	"docket/internal/log"
)

// ActionReportFiled is the action of a report.filed line.
const ActionReportFiled = "report.filed"

// The action of the line that takes an entry out of a state file and that
// docket writes itself, as a new log file starts.
const (
	// ActionReviewed is docket having seen that a report is reviewed.
	ActionReviewed = "report.reviewed"
)

// The actions of the other lines docket writes about a report it lists.
const (
	// ActionReportClosed is docket having seen that the bead of a report is
	// closed.
	ActionReportClosed = "report.closed"
	// ActionReportRecovered is docket putting a report reviewed before it kept
	// reports in beads in its bead.
	ActionReportRecovered = "report.recovered"
	// ActionReportsRecovered is docket having gone through all of those.
	ActionReportsRecovered = "reports.recovered"
)

// The Mark.Format values of a report.filed line: formatPageCommit says the line
// carries the commit of the page it was filed from, formatPageCommitChange that
// it carries a change id too.
const (
	formatPageCommit       = "page-commit"
	formatPageCommitChange = "page-commit-change"
)

// FiledMarkOf returns the Format and Change of the report.filed line for the
// change id. For "", a report sent with no id, that is formatPageCommit and no
// Change.
func FiledMarkOf(id string) Mark {
	if id == "" {
		return Mark{Format: formatPageCommit}
	}
	return Mark{Change: id, Format: formatPageCommitChange}
}

// PageFolder is the Filed.Page value that says the page as it stood is kept in
// the report's folder, in page.json, and not in the line.
const PageFolder = "folder"

// Filed is the data of a report.filed line: what the owner wrote, the build
// that served the page, and the names of the attachments. A line in the folder
// format has Page set to PageFolder and holds the page (its model, the messages
// since it loaded, and its scroll) in the report's folder; a line from before
// that format holds the page itself in Model, Messages and Scroll. A line of the
// page-commit or page-commit-change format has a PageCommit, the commit of the
// page the report was filed from; a line from before these formats has none.
type Filed struct {
	Mark

	ID          string          `json:"id"`
	Text        string          `json:"text"`
	Build       string          `json:"build"`
	PageCommit  string          `json:"pageCommit,omitempty"`
	Attachments []string        `json:"attachments"`
	Page        string          `json:"page,omitempty"`
	Model       json.RawMessage `json:"model,omitempty"`
	Messages    json.RawMessage `json:"messages,omitempty"`
	Scroll      json.RawMessage `json:"scroll,omitempty"`
}

// readFiledMark returns the Mark of a report.filed line, refusing a format it
// does not know, a line of the page-commit or page-commit-change format that has
// no page commit and a line of the page-commit-change format that has no change.
func readFiledMark(l log.Line) (Mark, error) {
	var keys map[string]json.RawMessage
	if err := Read(l, &keys); err != nil {
		return Mark{}, err
	}
	known := []string{strconv.Quote(formatChange), strconv.Quote(formatPageCommit), strconv.Quote(formatPageCommitChange)}
	if format, present := keys["format"]; present && !slices.Contains(known, string(format)) {
		return Mark{}, log.Refuse(log.Invalid, "data of %s has an unknown format %s", l.Action, format)
	}
	var d Filed
	if err := Read(l, &d); err != nil {
		return Mark{}, err
	}
	if (d.Format == formatPageCommit || d.Format == formatPageCommitChange) && d.PageCommit == "" {
		return Mark{}, log.Refuse(log.Invalid, "data of %s has the format %q and no page commit", l.Action, d.Format)
	}
	if d.Format == formatPageCommitChange && d.Change == "" {
		return Mark{}, log.Refuse(log.Invalid, "data of %s has the format %q and no change", l.Action, d.Format)
	}
	return d.Mark, nil
}

// FormatOutcome is the Reviewed.Format of a line that says what became of the
// report.
const FormatOutcome = "outcome"

// Reviewed is the data of a report.reviewed line. One of the format "outcome"
// names the bead the report went into, or none for a dropped report. A line from
// before this format has neither.
type Reviewed struct {
	ID     string `json:"id"`
	Format string `json:"format,omitempty"`
	Bead   string `json:"bead,omitempty"`
}

// ReportClosed is the data of a report.closed line.
type ReportClosed struct {
	ID   string `json:"id"`
	Bead string `json:"bead"`
}

// ReportRecovered is the data of a report.recovered line. At, Text and Files are
// those of the line that filed the report, and empty when no log file kept holds
// it.
type ReportRecovered struct {
	ID    string     `json:"id"`
	At    *time.Time `json:"at,omitempty"`
	Text  string     `json:"text,omitempty"`
	Files []string   `json:"files,omitempty"`
	Bead  string     `json:"bead"`
}

// readReviewedMark is ReadPlainMark for a report.reviewed line, which
// has a format of its own.
func readReviewedMark(l log.Line) (Mark, error) {
	var keys map[string]json.RawMessage
	if err := Read(l, &keys); err != nil {
		return Mark{}, err
	}
	if format, present := keys["format"]; present && string(format) != strconv.Quote(FormatOutcome) {
		return Mark{}, log.Refuse(log.Invalid, "data of %s has an unknown format %s", l.Action, format)
	}
	return Mark{}, nil
}
