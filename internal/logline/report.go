package logline

import (
	"encoding/json/jsontext"
	"time"
)

// ActionReportFiled is the action of a report.filed line.
const ActionReportFiled = "report.filed"

// The action of the line that takes an entry out of a state file and that
// docket writes itself, as a new log file starts.
const (
	// ActionReviewed is docket having seen that a report is reviewed.
	ActionReviewed = "report.reviewed"
)

// The actions of the other lines about a report docket lists.
const (
	// ActionReportClosed is docket having seen that the bead of a report is
	// closed.
	ActionReportClosed = "report.closed"
	// ActionReportRecovered is a line an earlier docket wrote to put a report in
	// its bead.
	ActionReportRecovered = "report.recovered"
	// ActionReportsRecovered is a line an earlier docket wrote after the last of
	// those.
	ActionReportsRecovered = "reports.recovered"
)

// PageFolder is the Filed.Page value that says the page as it stood is kept in
// the report's folder, in page.json, and not in the line.
const PageFolder = "folder"

// Filed is the data of a report.filed line: what the owner wrote, the build
// that served the page, and the names of the attachments. A line in the folder
// format has Page set to PageFolder and holds the page (its model, the messages
// since it loaded, and its scroll) in the report's folder; a line from before
// that format holds the page itself in Model, Messages and Scroll. PageCommit is
// the commit of the page the report was filed from, which older lines lack.
type Filed struct {
	Mark

	ID          string         `json:"id"`
	Text        string         `json:"text"`
	Build       string         `json:"build"`
	PageCommit  string         `json:"pageCommit,omitempty"`
	Attachments []string       `json:"attachments"`
	Page        string         `json:"page,omitempty"`
	Model       jsontext.Value `json:"model,omitzero"`
	Messages    jsontext.Value `json:"messages,omitzero"`
	Scroll      jsontext.Value `json:"scroll,omitzero"`
}

// Reviewed is the data of a report.reviewed line. It names the bead the report
// went into, or none for a dropped report and on an older line.
type Reviewed struct {
	ID   string `json:"id"`
	Bead string `json:"bead,omitempty"`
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
