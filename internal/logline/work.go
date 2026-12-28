package logline

// ActionStatus is the action of a status line, whose data is work.Standing.
const ActionStatus = "status"

// The action of the line that takes an entry out of a state file and that
// docket writes itself, as a new log file starts.
const (
	// ActionUnitLeft is docket's last look for work not having found the unit.
	ActionUnitLeft = "unit.left"
)

// UnitLeft is the data of a unit.left line.
type UnitLeft struct {
	Project string `json:"project"`
	Unit    string `json:"unit"`
}
