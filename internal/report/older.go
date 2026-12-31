package report

import (
	"encoding/json/jsontext"
	"encoding/json/v2"

	"docket/internal/logline"
)

// olderState turns the lines an older reports.json keeps of the open reports.
func olderState(state jsontext.Value) (jsontext.Value, error) {
	return logline.TurnMembers(state, func(name string, open jsontext.Value) (jsontext.Value, error) {
		if name != "Open" {
			return open, nil
		}
		return logline.TurnMembers(open, func(_ string, line jsontext.Value) (jsontext.Value, error) {
			var of struct {
				Action string `json:"action"`
			}
			// One that is no line is refused as the file is read.
			if err := json.Unmarshal(line, &of); err == nil {
				return turnData(of.Action, line)
			}
			return line, nil
		})
	})
}

// turnData turns the data of a line as a state file keeps it.
func turnData(action string, line jsontext.Value) (jsontext.Value, error) {
	return logline.TurnMembers(line, func(name string, data jsontext.Value) (jsontext.Value, error) {
		if name != "data" {
			return data, nil
		}
		return logline.Turn(action, data)
	})
}
