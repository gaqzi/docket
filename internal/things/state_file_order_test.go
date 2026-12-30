// The order of the state files, which is the order docket names them in on
// stderr.

package things_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/things"
)

func TestLoad_names_every_missing_state_file_in_their_order(t *testing.T) {
	_, damaged, err := things.New().Set().Load(nil, 0, 0)

	want := []string{
		"reports.json is missing or empty",
		"answers.json is missing or empty",
		"sessions.json is missing or empty",
		"units.json is missing or empty",
		"notifications.json is missing or empty",
		"resends.json is missing or empty",
		"scheduler.json is missing or empty",
		"feed.json is missing or empty",
		"costs.json is missing or empty",
		"transcripts.json is missing or empty",
		"merge.json is missing or empty",
	}
	require.NoError(t, err, "expected no texts to be no error")
	require.Equal(t, want, damaged, "expected each state file named, in order")
}
