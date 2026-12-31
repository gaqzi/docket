package things_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/things"
)

func TestState_reads_the_start_of_a_tab_from_an_older_sessions_json_without_its_format(t *testing.T) {
	t.Parallel()
	board := things.New()
	text := `{"format":5,"seq":1,"state":{"LastCard":0,"Board":null,"States":{},"Names":{},"Stated":null,"Off":{},"EndedAt":{},` +
		`"Tabs":{"docket-1":{"Started":{"format":"change","change":"k1","token":"docket-1","window":"w1","project":"shop","dir":"/work/shop","mode":"plan","prompt":"go"},"Unused":true}},` +
		`"Folders":null,"LeftRemoved":{}}}`

	_, damaged, err := board.Set().Load(map[string][]byte{"sessions": []byte(text)}, 0, 1)

	require.NoError(t, err, "expected the older state file to be read")
	require.NotContains(t, damaged, "sessions.json is not whole JSON", "expected the file read")
	require.NotContains(t, string(texts(t, board)["sessions"]), "format\":\"change", "expected the format gone")
	require.Contains(t, string(texts(t, board)["sessions"]), `"change":"k1"`, "expected the tab kept")
}
