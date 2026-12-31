package change

import (
	"encoding/json/v2"
	"fmt"

	"docket/internal/log"
	"docket/internal/logjson"
)

// Answers holds, by kind of line, what the reply to a change of that kind says.
type Answers map[string]func(Reply) map[string]any

// To returns the reply to the change the line logged, the same when it is first
// made and when it is resent: what the line's kind says, or nothing for a kind
// with no entry.
func (a Answers) To(line log.Line) (map[string]any, error) {
	var d Reply
	if err := json.Unmarshal(line.Data, &d, logjson.Reading); err != nil {
		return nil, fmt.Errorf("cannot read the data of logged line %d: %w", line.Seq, err)
	}
	if answer, ok := a[line.Action]; ok {
		return answer(d), nil
	}
	return map[string]any{}, nil
}
