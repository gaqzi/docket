package main

import (
	"bytes"
	"path"
	"slices"
	"strings"
)

// file is a counted file: its path from the repo's root and its lines.
type file struct {
	path  string
	lines int
}

type kind int

const (
	kindCode kind = iota + 1
	kindTest
	kindDocs
)

// countLines counts the newlines of the file at name, and reports false for a
// file that is not counted: a lockfile, or one holding a NUL byte.
func countLines(name string, content []byte) (int, bool) {
	switch path.Base(name) {
	case "package-lock.json", "flake.lock", "go.sum":
		return 0, false
	}
	if bytes.IndexByte(content, 0) >= 0 {
		return 0, false
	}
	return bytes.Count(content, []byte("\n")), true
}

// kindOf sorts a file by its path into test, docs or code, the first to match.
func kindOf(name string) kind {
	folders := strings.Split(name, "/")
	base := folders[len(folders)-1]
	inTestFolder := slices.ContainsFunc(folders[:len(folders)-1], func(folder string) bool {
		return slices.Contains([]string{"test", "tests", "e2e", "testdata", "testsetup"}, folder)
	})
	switch {
	case inTestFolder, strings.HasSuffix(base, "_test.go"), strings.Contains(base, ".test."), strings.Contains(base, ".spec."):
		return kindTest
	case strings.HasSuffix(base, ".md"):
		return kindDocs
	}
	return kindCode
}
