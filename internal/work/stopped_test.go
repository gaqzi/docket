package work_test

import (
	"encoding/json/v2"
	"testing"

	"docket/internal/work"

	"github.com/stretchr/testify/require"
)

func TestUnit_is_encoded_without_stopped_while_its_session_runs(t *testing.T) {
	got, err := json.Marshal(work.Unit{Unit: "dk-1"})

	require.NoError(t, err, "expected the unit to encode")
	require.NotContains(t, string(got), `"stopped"`, "expected no flag on a unit that is not stopped")
}
