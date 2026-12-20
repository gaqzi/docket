package work

// Standing is what the docket logs about a unit: the parts of its record
// whose change is worth a line in the log.
type Standing struct {
	Unit     string `json:"unit"`
	Project  string `json:"project,omitempty"`
	Standing string `json:"standing,omitempty"`
	State    string `json:"state,omitempty"`
	Why      string `json:"why,omitempty"`
}

// Changed returns the standing of u and whether it differs from the entry of
// logged for its project path and unit, or no entry exists. A change of step
// alone is not a change.
func Changed(logged map[[2]string]Standing, u Unit) (Standing, bool) {
	now := Standing{Unit: u.Unit, Project: u.ProjectPath, Standing: u.Standing, State: u.State, Why: u.Why}
	last, ok := logged[[2]string{u.ProjectPath, u.Unit}]
	return now, !ok || last != now
}
