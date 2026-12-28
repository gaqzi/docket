package logline

// ActionStatus is the action of a status line.
const ActionStatus = "status"

// The action of the line that takes an entry out of a state file and that
// docket writes itself, as a new log file starts.
const (
	// ActionUnitLeft is docket's last look for work not having found the unit.
	ActionUnitLeft = "unit.left"
)
