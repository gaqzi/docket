package main

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// sampleLog is git's output, newest first, for a commit touching "a", an empty
// commit, and one touching "a" and "b\nc".
const sampleLog = "\x003 h3 s3 three\x00\na\x00" + "\x002 h2 s2 two\x00" + "\x001 h1 s1 one\x00\na\x00b\nc\x00"

func TestParseLog(t *testing.T) {
	tests := []struct {
		name string
		out  string
		want [][]string
	}{
		{name: "each commit holds the names it touched", out: sampleLog, want: [][]string{{"a"}, {}, {"a", "b\nc"}}},
		{name: "a name starting with a newline keeps it", out: "\x001 h s one\x00\n\na\x00", want: [][]string{{"\na"}}},
		{name: "a repo with no commit to show has none", out: "", want: [][]string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			commits, err := parseCommits(parseLog([]byte(tt.out)))

			require.NoError(t, err, "expected %q to be read", tt.out)
			require.Equal(t, tt.want, touchedNames(commits), "expected the names of %q", tt.out)
		})
	}
}

func requireFields(t *testing.T, commits [][]string) {
	t.Helper()
	for _, c := range commits {
		for _, field := range c {
			require.NotEmpty(t, field, "expected no empty field in %q", commits)
			require.NotContains(t, field, "\x00", "expected no NUL in a field of %q", commits)
		}
	}
}

func FuzzParseLog(f *testing.F) {
	f.Add([]byte(sampleLog))
	f.Add([]byte("\x001 h s one\x00\n"))
	f.Add([]byte("a"))

	f.Fuzz(func(t *testing.T, out []byte) {
		got := parseLog(out)

		requireFields(t, got)
	})
}
