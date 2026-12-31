// What a session did itself, as its rows and its agents tell.

package cost

import (
	"encoding/json/v2"
	"fmt"
	"regexp"
)

// Did is what a session did itself, not what its agents did.
type Did struct {
	// Skills are those it loaded, as named: by a call, or by a command the
	// person typed. Roles are those of the agents it ran.
	Skills, Roles []string
	// Files are the paths of those it edited or wrote.
	Files     []string
	Committed bool
}

// commandName finds the command the person typed in what Claude Code wrote of
// it.
var commandName = regexp.MustCompile(`<command-name>([^<]*)</command-name>`)

// didOf is what the session of the transcript at path did, as its rows tell:
// all but its agents' roles.
func didOf(path string) (Did, error) {
	var did Did
	if err := eachRowOf(path, did.addRow); err != nil {
		return Did{}, fmt.Errorf("read the session %s: %w", path, err)
	}
	return did, nil
}

// toolCall is a block of an assistant's message that calls a tool.
type toolCall struct {
	Type  string `json:"type"`
	Name  string `json:"name"`
	Input struct {
		Skill   string `json:"skill"`
		Command string `json:"command"`
		Path    string `json:"file_path"`
	} `json:"input"`
}

// addRow adds what one row says was done. A row that cannot be decoded says
// nothing.
func (d *Did) addRow(line []byte) {
	var row sessionRow
	if json.Unmarshal(line, &row, asWritten) != nil {
		return
	}
	if row.ofPerson() {
		for _, found := range commandName.FindAllStringSubmatch(row.text(), -1) {
			d.Skills = append(d.Skills, found[1])
		}
		return
	}
	var calls []toolCall
	// Content that is not a list of blocks calls nothing.
	if row.Type != "assistant" || json.Unmarshal(row.Message.Content, &calls, asWritten) != nil {
		return
	}
	for _, call := range calls {
		d.addCall(call)
	}
}

func (d *Did) addCall(call toolCall) {
	if call.Type != "tool_use" {
		return
	}
	switch call.Name {
	case "Skill":
		d.Skills = append(d.Skills, call.Input.Skill)
	case "Edit", "Write":
		d.Files = append(d.Files, call.Input.Path)
	case "Bash":
		d.Committed = d.Committed || commits(call.Input.Command)
	}
}
