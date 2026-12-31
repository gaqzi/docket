package logline_test

import (
	"encoding/json/jsontext"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/logline"
)

func TestNumber_takes_a_prefix_and_a_positive_number_written_plainly(t *testing.T) {
	tests := []struct {
		name, id string
		number   int
		ok       bool
	}{
		{name: "above zero", id: "c12", number: 12, ok: true},
		{name: "zero", id: "c0", number: 0, ok: false},
		{name: "leading zeros", id: "c007", number: 7, ok: false},
		{name: "a plus sign", id: "c+1", number: 1, ok: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			number, ok := logline.Number("c", tt.id)

			require.Equal(t, tt.number, number, "expected the number Number returns of %q", tt.id)
			require.Equal(t, tt.ok, ok, "expected whether Number takes %q as an id", tt.id)
		})
	}
}

func TestLastGiven_refuses_a_log_started_line_with_data_it_cannot_read(t *testing.T) {
	l := log.Line{Action: log.ActionStarted, Data: jsontext.Value(`{"report":"r3","seq":"two"}`)}

	_, err := logline.LastGiven(l, "r", func(d log.Started) string { return d.Report })

	var refusal *log.RefusalError
	require.ErrorAs(t, err, &refusal, "expected LastGiven to refuse with a RefusalError")
	require.Equal(t, log.Invalid, refusal.Kind, "expected LastGiven to refuse the line as invalid")
}
