// What the cost looks log of sessions and agents. Black-box budget: the happy
// path goes on through a restart, as what is kept tells what to read again, and
// the day of a turn is shown here as it is of the zone the server is handed.
// Which transcripts are read and what each did is internal/cost's, what is kept
// internal/trend's, as is which purpose follows from what a session did, and
// the order of a look's steps, its failures and a stop
// internal/server/internal/costlog's.

package server_test

import (
	"encoding/json/v2"

	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/stretchr/testify/require"

	"docket/internal/log/projection"
	"docket/internal/logjson"
	"docket/internal/server"
)

// mainTranscripts is the folder of the transcripts of the project's main
// checkout, named as Claude Code names it.
func (e *costEnv) mainTranscripts(root string) string {
	return filepath.Join(e.transcripts, strings.Map(func(r rune) rune {
		if r <= unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			return r
		}
		return '-'
	}, root))
}

// transcriptLines is the data of each transcripts.cost line of the log.
func (e *costEnv) transcriptLines() []map[string]any {
	e.t.Helper()
	var lines []map[string]any
	for _, l := range e.logged() {
		if l.Action == "transcripts.cost" {
			lines = append(lines, decodeMap(e.t, string(l.Data)))
		}
	}
	return lines
}

// transcriptsKept is what transcripts.json holds.
func (e *costEnv) transcriptsKept() map[string]any {
	e.t.Helper()
	var file struct {
		State map[string]any `json:"state"`
	}
	require.NoError(e.t, json.Unmarshal([]byte(readText(e.t, filepath.Join(e.root, "projection", "transcripts.json"))), &file, logjson.Reading), "expected a JSON state file")
	return file.State
}

const threeTurns = `{"type":"user","timestamp":"2026-12-20T09:10:00Z"}
{"type":"assistant","timestamp":"2026-12-20T09:11:00Z","message":{"id":"m1","model":"opus","usage":{"input_tokens":10,"cache_creation_input_tokens":40,"output_tokens":5}}}
{"type":"assistant","timestamp":"2026-12-20T09:12:00Z","message":{"id":"m2","model":"opus","usage":{"cache_read_input_tokens":200,"output_tokens":15}}}
{"type":"assistant","timestamp":"2026-12-20T09:13:00Z","message":{"id":"m3","model":"opus","usage":{"output_tokens":10}}}
`

func TestLogCosts_logs_a_session_on_no_bead_with_its_agent_and_after_a_restart_only_what_went_on(t *testing.T) {
	t.Parallel()
	e := startCosts(t)
	// A zone other than UTC, where the agent's turn is of the next day.
	zone := server.WithDailyLog(time.FixedZone("east", 3600), projection.Beside(e.path))
	e.restarted(zone)
	alpha := e.knownProject("alpha")
	e.lists(alpha, closedRecord{ID: "al-1", Title: "Parser", Type: "feature", Status: "open"})
	path := filepath.Join(e.mainTranscripts(alpha), "s1.jsonl")
	writeFile(t, path, threeTurns)
	agentPath := filepath.Join(e.mainTranscripts(alpha), "s1", "subagents", "agent-a1")
	agentRows := `{"type":"assistant","timestamp":"2026-12-20T23:20:00Z","message":{"id":"a-m1","model":"sonnet","usage":{"output_tokens":4}}}
`
	writeFile(t, agentPath+".meta.json", `{"agentType":"implementer","description":"Build al-1"}`)
	writeFile(t, agentPath+".jsonl", agentRows)
	// The day of the rows, so that the log goes on in the same file.
	e.clock.hold(time.Date(2026, time.December, 20, 10, 0, 0, 0, time.UTC))

	e.logCosts()

	sessionOf := func(endedAt, turns, minutes, size, output string) string {
		return `{"id":"s1","session":"s1","bead":"","role":"main","description":"","startedAt":"2026-12-20T09:10:00Z",
			"endedAt":"2026-12-20T` + endedAt + `Z","turns":` + turns + `,"workingMinutes":` + minutes + `,"size":` + size + `,"purpose":"build",
			"days":[{"day":"2026-12-20","newInput":10,"writtenInput":40,"cachedInput":200,"output":` + output + `}]}`
	}
	first := sessionOf("09:13:00", "3", "3", strconv.Itoa(len(threeTurns)), "30")
	agent := `{"id":"a1","session":"s1","bead":"al-1","role":"implementer","description":"Build al-1","startedAt":"2026-12-20T23:20:00Z",
		"endedAt":"2026-12-20T23:20:00Z","turns":1,"workingMinutes":0,"size":` + strconv.Itoa(len(agentRows)) + `,
		"days":[{"day":"2026-12-21","newInput":0,"writtenInput":0,"cachedInput":0,"output":4}]}`
	want := []map[string]any{decodeMap(t, `{"project":`+mustJSONString(alpha)+`,"transcripts":[`+first+`,`+agent+`]}`)}
	require.Equal(t, want, e.transcriptLines(), "expected one line with the session and its agent")

	e.restarted(zone)
	e.logCosts()

	require.Equal(t, want, e.transcriptLines(), "expected no further line after a restart")

	grown := threeTurns + `{"type":"assistant","timestamp":"2026-12-20T09:14:00Z","message":{"id":"m4","model":"opus","usage":{"output_tokens":1}}}
`
	writeFile(t, path, grown)
	e.logCosts()

	second := sessionOf("09:14:00", "4", "4", strconv.Itoa(len(grown)), "31")
	require.Equal(t, append(want, decodeMap(t, `{"project":`+mustJSONString(alpha)+`,"transcripts":[`+second+`]}`)), e.transcriptLines(),
		"expected a line with the session alone")
	require.Equal(t, decodeMap(t, `{"Projects":{`+mustJSONString(alpha)+`:{"Sessions":{"s1":{"s1":`+second+`,"a1":`+agent+`}}}}}`),
		e.transcriptsKept(), "expected transcripts.json to hold each once, the latest")
	require.Empty(t, e.stderr.String(), "expected nothing on stderr")
}

// loadedFeatureDesign is a session that loaded the skill.
const loadedFeatureDesign = `{"type":"assistant","timestamp":"2026-12-20T09:11:00Z","message":{"id":"m1","model":"opus","content":[{"type":"tool_use","name":"Skill","input":{"skill":"bjornstack:feature-design"}}],"usage":{"output_tokens":5}}}
`

func TestLogCosts_logs_what_a_session_on_no_bead_was_for(t *testing.T) {
	t.Parallel()
	e := startCosts(t)
	e.restarted(daily(e.path))
	alpha := e.knownProject("alpha")
	writeFile(t, filepath.Join(e.mainTranscripts(alpha), "s1.jsonl"), loadedFeatureDesign)
	e.clock.hold(time.Date(2026, time.December, 20, 10, 0, 0, 0, time.UTC))

	e.logCosts()
	e.restarted(daily(e.path))
	e.logCosts()

	require.Equal(t, []string{"define"}, e.purposesLogged(), "expected one line, with the purpose")
}

// purposesLogged is the purpose of each transcript of each transcripts.cost
// line, "" for one without.
func (e *costEnv) purposesLogged() []string {
	e.t.Helper()
	var purposes []string
	for _, line := range e.transcriptLines() {
		var data struct {
			Transcripts []struct {
				Purpose string `json:"purpose"`
			} `json:"transcripts"`
		}
		require.NoError(e.t, json.Unmarshal([]byte(mustJSONString(line)), &data, logjson.Reading), "expected the data of a line")
		for _, one := range data.Transcripts {
			purposes = append(purposes, one.Purpose)
		}
	}
	return purposes
}
