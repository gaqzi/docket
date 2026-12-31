package things

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
)

// olderSessions drops the format from the data of the start of each tab, which
// an older sessions.json keeps and docket's type of it does not have.
func olderSessions(state jsontext.Value) (jsontext.Value, error) {
	return inMember("Tabs", func(tabs jsontext.Value) (jsontext.Value, error) {
		return inEach(tabs, func(_ string, tab jsontext.Value) (jsontext.Value, error) {
			return inMember("Started", withoutFormat)(tab)
		})
	})(state)
}

// inMember returns what puts the member of an object through change.
func inMember(member string, change func(jsontext.Value) (jsontext.Value, error)) func(jsontext.Value) (jsontext.Value, error) {
	return func(object jsontext.Value) (jsontext.Value, error) {
		return inEach(object, func(name string, value jsontext.Value) (jsontext.Value, error) {
			if name != member {
				return value, nil
			}
			return change(value)
		})
	}
}

func withoutFormat(object jsontext.Value) (jsontext.Value, error) {
	members := membersOf(object)
	if members == nil {
		return object, nil
	}
	delete(members, "format")
	return json.Marshal(members, json.Deterministic(true))
}

// inEach returns the JSON object with each member put through change. It returns
// a value that is no object as it is, for whoever reads it to refuse.
func inEach(object jsontext.Value, change func(name string, value jsontext.Value) (jsontext.Value, error)) (jsontext.Value, error) {
	members := membersOf(object)
	if members == nil {
		return object, nil
	}
	for name, value := range members {
		changed, err := change(name, value)
		if err != nil {
			return nil, err
		}
		members[name] = changed
	}
	return json.Marshal(members, json.Deterministic(true))
}

// membersOf returns the members of a JSON object by name, nil for a value that is
// no object.
func membersOf(value jsontext.Value) map[string]jsontext.Value {
	var members map[string]jsontext.Value
	if json.Unmarshal(value, &members) != nil {
		return nil
	}
	return members
}
