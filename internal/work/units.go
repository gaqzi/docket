package work

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"maps"
	"slices"

	"docket/internal/log"
	"docket/internal/log/projection"
	"docket/internal/logjson"
	"docket/internal/logline"
)

// Units is what docket last wrote down of each unit of work. It changes by a
// line alone, told to its Projection, and is not safe for concurrent use.
type Units struct {
	file units
}

// NewUnits returns an empty Units.
func NewUnits() *Units {
	return &Units{file: units{Statuses: map[string]map[string]jsontext.Value{}}}
}

// Projection returns what the Units take of the log, and their state file.
func (u *Units) Projection() projection.Projection {
	return projection.Projection{Name: "units", Format: 2, Holds: &u.file, Takes: map[string]projection.Plan{
		log.ActionOpened: projection.Nothing, logline.ActionStatus: u.file.planStatus, logline.ActionUnitLeft: u.file.planLeft,
	}}
}

// units is what the state file of the units holds, under the names of its
// fields.
type units struct {
	// Statuses holds the data of the last status line of each, by project and then
	// unit.
	Statuses map[string]map[string]jsontext.Value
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
			of = map[string]jsontext.Value{}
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

// Standings returns the last standing written down of each unit, by project and
// unit.
func (u *Units) Standings() map[[2]string]Standing {
	standings := map[[2]string]Standing{}
	for _, of := range u.file.Statuses {
		for _, data := range of {
			var st Standing
			// A status whose fields are not text is no standing: its unit is logged anew.
			if json.Unmarshal(data, &st, logjson.Reading) == nil {
				standings[[2]string{st.Project, st.Unit}] = st
			}
		}
	}
	return standings
}

// Over returns the line of each unit that found does not report, by project,
// then unit.
func (u *Units) Over(found func(project, unit string) bool) []log.Entry {
	var lines []log.Entry
	for _, project := range slices.Sorted(maps.Keys(u.file.Statuses)) {
		for _, unit := range slices.Sorted(maps.Keys(u.file.Statuses[project])) {
			if !found(project, unit) {
				lines = append(lines, log.Entry{Action: logline.ActionUnitLeft, Data: logline.UnitLeft{Project: project, Unit: unit}})
			}
		}
	}
	return lines
}
