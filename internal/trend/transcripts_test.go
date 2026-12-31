// What the state file of the transcripts keeps of each transcripts.cost line.

package trend_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"maps"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/logjson"
	"docket/internal/logline"
	"docket/internal/trend"
)

// transcriptsOf is the data of a transcripts.cost line of the project.
func transcriptsOf(project, transcripts string) string {
	return `{"project":"` + project + `","transcripts":[` + transcripts + `]}`
}

// entry is a transcript of a line, with the turns given.
func entry(session, id, bead, turns, size string) string {
	return `{"id":"` + id + `","session":"` + session + `","bead":"` + bead + `","role":"main","description":"",` +
		`"startedAt":"2026-03-02T10:00:00Z","endedAt":"2026-03-02T10:05:00Z","turns":` + turns + `,"workingMinutes":5,"size":` + size + `,` +
		`"days":[{"day":"2026-03-02","newInput":10,"writtenInput":40,"cachedInput":200,"output":30}]}`
}

func loggedTranscripts(t *testing.T, trends *trend.Trends, lines ...string) {
	t.Helper()
	p := trends.TranscriptsProjection()
	for _, data := range lines {
		change, err := p.Takes[logline.ActionTranscriptsCost](log.Line{Action: logline.ActionTranscriptsCost, Data: jsontext.Value(data)})
		require.NoError(t, err, "expected the line to be taken: %s", data)
		change()
	}
}

func TestTrends_TranscriptsProjection_is_the_state_file_transcripts_of_the_transcripts_cost_lines(t *testing.T) {
	got := trend.New().TranscriptsProjection()

	require.Equal(t, "transcripts", got.Name, "expected the name of the state file")
	require.Equal(t, 2, got.Format, "expected no format that is built again from the log")
	require.True(t, got.Added, "expected a docket from before the file to have left it out")
	require.Equal(t, []string{log.ActionOpened, logline.ActionTranscriptsCost}, slices.Sorted(maps.Keys(got.Takes)), "expected the kinds of line taken")
}

func TestTrends_keeps_the_latest_of_each_transcript_by_project_session_and_id(t *testing.T) {
	trends := trend.New()

	loggedTranscripts(t, trends,
		transcriptsOf("/work/shop", entry("s1", "s1", "", "3", "100")+","+entry("s1", "a1", "al-1", "1", "50")),
		transcriptsOf("/work/blog", entry("s1", "s1", "", "7", "700")),
		transcriptsOf("/work/shop", entry("s1", "s1", "al-2", "4", "120")))

	require.JSONEq(t, `{"Projects":{`+
		`"/work/shop":{"Sessions":{"s1":{"s1":`+entry("s1", "s1", "al-2", "4", "120")+`,"a1":`+entry("s1", "a1", "al-1", "1", "50")+`}}},`+
		`"/work/blog":{"Sessions":{"s1":{"s1":`+entry("s1", "s1", "", "7", "700")+`}}}}}`,
		held(t, trends.TranscriptsProjection()), "expected the state file")
	require.ElementsMatch(t, []trend.Kept{{Session: "s1", ID: "s1", Bead: "al-2", Size: 120}, {Session: "s1", ID: "a1", Bead: "al-1", Size: 50}},
		trends.Kept("/work/shop"), "expected what is kept of the shop")
	require.Empty(t, trends.Kept("/work/new"), "expected nothing kept of another project")
}

func TestTrends_state_file_of_the_transcripts_is_read_back_as_it_was_written(t *testing.T) {
	written := trend.New()
	loggedTranscripts(t, written, transcriptsOf("/work/shop", entry("s1", "s1", "", "3", "100")))
	read := trend.New().TranscriptsProjection()

	err := json.Unmarshal([]byte(held(t, written.TranscriptsProjection())), read.Holds, logjson.Reading)

	require.NoError(t, err, "expected the state file to be read")
	require.JSONEq(t, held(t, written.TranscriptsProjection()), held(t, read), "expected all that was written")
}

func TestTrends_refuses_a_transcripts_cost_line_it_cannot_keep(t *testing.T) {
	tests := []struct {
		name string
		data string
	}{
		{name: "without a project", data: `{"transcripts":[` + entry("s1", "s1", "", "3", "100") + `]}`},
		{name: "with a transcript without a session", data: transcriptsOf("/work/shop", entry("", "a1", "", "3", "100"))},
		{name: "with a transcript without an id", data: transcriptsOf("/work/shop", entry("s1", "", "", "3", "100"))},
		{name: "with data that does not fit", data: `{"project":1}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := trend.New().TranscriptsProjection()

			_, err := p.Takes[logline.ActionTranscriptsCost](log.Line{Action: logline.ActionTranscriptsCost, Data: jsontext.Value(tt.data)})

			var refusal *log.RefusalError
			require.ErrorAs(t, err, &refusal, "expected the line refused")
		})
	}
}
