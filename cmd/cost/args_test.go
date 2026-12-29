package main

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestParseArgs_reads_since_as_a_midnight_UTC(t *testing.T) {
	// 01:00 on the 27th two hours east of UTC is still the 26th in UTC.
	now := time.Date(2026, time.December, 26, 23, 0, 0, 0, time.UTC).In(time.FixedZone("east", 2*60*60))
	tests := []struct {
		name  string
		value string
		want  time.Time
	}{
		{name: "of a date", value: "2026-12-20", want: time.Date(2026, time.December, 20, 0, 0, 0, 0, time.UTC)},
		{name: "of the day so many days before the UTC day of now", value: "14d", want: time.Date(2026, time.December, 12, 0, 0, 0, 0, time.UTC)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseArgs([]string{"--since", tt.value}, now)

			require.NoError(t, err, "expected parseArgs to read --since %s", tt.value)
			require.Equal(t, command{since: tt.want}, got, "expected the instant of %s", tt.value)
		})
	}
}

func TestParseArgs_refuses_a_since_without_one_value(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "no value", args: []string{"--since"}},
		{name: "given twice", args: []string{"--since", "7d", "--since", "14d"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := parseArgs(tt.args, time.Date(2026, time.December, 27, 13, 0, 0, 0, time.UTC))

			usage, ok := errors.AsType[usageError](err)
			require.True(t, ok, "expected a usage error for %q, got %v", tt.args, err)
			require.ErrorContains(t, usage, "--since", "expected the error to name the flag")
		})
	}
}
