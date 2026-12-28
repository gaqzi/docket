package logline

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
