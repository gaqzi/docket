package report_test

import (
	"encoding/json/jsontext"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/log/projection"
	"docket/internal/report"
)

func TestReports_reads_a_report_of_an_older_state_file_without_its_format(t *testing.T) {
	t.Parallel()
	r := report.New()
	set := projection.New(markRead, r.Projection())
	text := `{"format":3,"seq":1,"state":{"Open":{"r1":{"seq":1,"at":"2026-12-17T10:00:00Z","session":"p1","action":"report.filed",` +
		"\"data\":{\"format\":\"page-commit\",\"id\":\"r0\",\"id\":\"r1\",\"page\":\"folder\",\"pageCommit\":\"a\xff\"}}},\"InBead\":{}}}"

	_, damaged, err := set.Load(map[string][]byte{"reports": []byte(text)}, 0, 1)

	require.NoError(t, err, "expected the older state file to be read")
	require.Empty(t, damaged, "expected no damaged file")
	got, _ := r.Filed("r1")
	require.Equal(t, jsontext.Value("{\"id\":\"r1\",\"page\":\"folder\",\"pageCommit\":\"a\ufffd\"}"), got, "expected the data of version 2")
}
