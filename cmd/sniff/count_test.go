package main

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCountLines(t *testing.T) {
	type counted struct {
		lines int
		ok    bool
	}
	tests := []struct {
		name    string
		path    string
		content string
		want    counted
	}{
		{name: "each newline is a line", path: "a.go", content: "a\nb\n", want: counted{lines: 2, ok: true}},
		{name: "a last line without a newline is not counted", path: "a.go", content: "a\nb", want: counted{lines: 1, ok: true}},
		{name: "an empty file is counted with no lines", path: "a.go", content: "", want: counted{lines: 0, ok: true}},
		{name: "a file holding a NUL byte is not counted", path: "a.png", content: "a\x00b", want: counted{}},
		{name: "package-lock.json is not counted", path: "package-lock.json", content: "{}", want: counted{}},
		{name: "flake.lock is not counted at depth", path: "a/b/flake.lock", content: "{}", want: counted{}},
		{name: "go.sum is not counted in a folder", path: "a/go.sum", content: "x", want: counted{}},
		{name: "a name only ending like a lockfile is counted", path: "a/old-go.sum", content: "x\n", want: counted{lines: 1, ok: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lines, ok := countLines(tt.path, []byte(tt.content))

			require.Equal(t, tt.want, counted{lines: lines, ok: ok}, "expected the count of %q", tt.path)
		})
	}
}

func TestKindOf(t *testing.T) {
	tests := []struct {
		name string
		path string
		want kind
	}{
		{name: "any other file is code", path: "internal/server/server.go", want: kindCode},
		{name: "a name ending in .md is docs", path: "internal/server/notes.md", want: kindDocs},
		{name: "a name ending in _test.go is a test", path: "internal/server/server_test.go", want: kindTest},
		{name: "a name holding .test. is a test", path: "web/a.test.ts", want: kindTest},
		{name: "a name holding .spec. is a test", path: "web/a.spec.ts", want: kindTest},
		{name: "a file under test is a test", path: "test/a.go", want: kindTest},
		{name: "a file under tests is a test", path: "tests/a.go", want: kindTest},
		{name: "a file under e2e is a test", path: "e2e/a.ts", want: kindTest},
		{name: "a file under testdata is a test", path: "a/testdata/in.json", want: kindTest},
		{name: "a file deep under testsetup is a test", path: "internal/testsetup/a/card.go", want: kindTest},
		{name: "a test folder goes before .md", path: "e2e/notes.md", want: kindTest},
		{name: "a folder only ending in test is not a test folder", path: "latest/a.go", want: kindCode},
		{name: "a file named test is not a test folder", path: "script/test", want: kindCode},
		{name: ".spec. in a folder's name makes no test", path: "a.spec.d/x.go", want: kindCode},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := kindOf(tt.path)

			require.Equal(t, tt.want, got, "expected the kind of %q", tt.path)
		})
	}
}
