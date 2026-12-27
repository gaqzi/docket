package main

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// sampleLog is git's output, newest first, for a commit touching "a", an empty
// commit, and one touching "a" and "b\nc".
const sampleLog = "\x00\x00\na\x00" + "\x00\x00" + "\x00\x00\na\x00b\nc\x00"

// touching leaves out the commits that touched nothing, which parseLog may or
// may not do itself.
func touching(commits [][]string) [][]string {
	var kept [][]string
	for _, c := range commits {
		if len(c) > 0 {
			kept = append(kept, c)
		}
	}
	return kept
}

func TestParseLog(t *testing.T) {
	tests := []struct {
		name string
		out  string
		want [][]string
	}{
		{name: "each commit holds the names it touched", out: sampleLog, want: [][]string{{"a"}, {"a", "b\nc"}}},
		{name: "a name starting with a newline keeps it", out: "\x00\x00\n\na\x00", want: [][]string{{"\na"}}},
		{name: "a repo with no commit to show has none", out: "", want: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseLog([]byte(tt.out))

			require.Equal(t, tt.want, touching(got), "expected the commits of %q", tt.out)
		})
	}
}

func requireNames(t *testing.T, commits [][]string) {
	t.Helper()
	for _, c := range commits {
		for _, name := range c {
			require.NotEmpty(t, name, "expected no empty name in %q", commits)
			require.NotContains(t, name, "\x00", "expected no NUL in a name of %q", commits)
		}
	}
}

func FuzzParseLog(f *testing.F) {
	f.Add([]byte(sampleLog))
	f.Add([]byte("\x00\x00\n"))
	f.Add([]byte("a"))

	f.Fuzz(func(t *testing.T, out []byte) {
		got := parseLog(out)

		requireNames(t, got)
	})
}
