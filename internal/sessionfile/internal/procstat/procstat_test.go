package procstat_test

import (
	"io/fs"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/sessionfile/internal/procstat"
)

func TestOtherStart(t *testing.T) {
	// The lines end at field 22, the start time, but for the short one.
	const (
		started    = "1000188 (claude) S 1 1000188 1000188 34816 1000188 4194560 100 0 0 0 5 3 0 0 20 0 11 0 8488684"
		spacedName = "1000188 (a) b (c) S 1 1000188 1000188 34816 1000188 4194560 100 0 0 0 5 3 0 0 20 0 11 0 8488684"
		short      = "1000188 (claude) S 1 1000188 1000188 34816 1000188 4194560 100 0 0 0 5 3 0 0 20 0 11 0"
	)
	tests := []struct {
		name      string
		procStart string
		stat      []byte
		err       error
		want      bool
	}{
		{"the process started at another time", "77", []byte(started), nil, true},
		{"the process started at that time", "8488684", []byte(started), nil, false},
		{"the command name holds spaces and parentheses", "8488684", []byte(spacedName), nil, false},
		{"no start time was given", "", []byte(started), nil, false},
		{"the stat file cannot be read", "8488684", nil, fs.ErrNotExist, false},
		{"the stat line ends before the start time", "8488684", []byte(short), nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := procstat.OtherStart(tt.procStart, tt.stat, tt.err)

			require.Equal(t, tt.want, got, "expected whether OtherStart(%q, %q, %v) finds another start", tt.procStart, tt.stat, tt.err)
		})
	}
}
