package things

import (
	"encoding/json/jsontext"

	"docket/internal/logline"
)

// olderSessions turns the line data an older sessions.json keeps: that of the
// start of each tab.
func olderSessions(state jsontext.Value) (jsontext.Value, error) {
	return inMember("Tabs", func(tabs jsontext.Value) (jsontext.Value, error) {
		return logline.TurnMembers(tabs, func(_ string, tab jsontext.Value) (jsontext.Value, error) {
			return inMember("Started", func(data jsontext.Value) (jsontext.Value, error) {
				return logline.Turn(logline.ActionStarted, data)
			})(tab)
		})
	})(state)
}

// inMember returns what puts the member of an object through turn.
func inMember(member string, turn func(jsontext.Value) (jsontext.Value, error)) func(jsontext.Value) (jsontext.Value, error) {
	return func(object jsontext.Value) (jsontext.Value, error) {
		return logline.TurnMembers(object, func(name string, value jsontext.Value) (jsontext.Value, error) {
			if name != member {
				return value, nil
			}
			return turn(value)
		})
	}
}
