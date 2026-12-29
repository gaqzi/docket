package main

import (
	"fmt"
	"slices"
	"strings"
)

// checkCommitted refuses to go on when the main checkout has uncommitted work,
// ignored files among it, where the commits from onto to tested change
// something.
func checkCommitted(git gitFunc, at places, onto, tested string) error {
	changed, err := git(at.tree, "diff-tree", "-r", "--no-renames", "--name-only", "-z", onto, tested)
	if err != nil {
		return fmt.Errorf("list what %s changes from %s: %w", tested, onto, err)
	}
	status, err := git(at.main, "status", "--porcelain", "-z", "--untracked-files=all", "--ignored", "--no-renames", "--ignore-submodules=none")
	if err != nil {
		return fmt.Errorf("read what is not committed in %s: %w", at.main, err)
	}
	return uncommittedError(at.main, inTheWay(statusPaths(nulList(status)), nulList(changed)))
}

// nulList is the entries of a list git wrote with -z.
func nulList(out []byte) []string {
	return strings.FieldsFunc(string(out), func(r rune) bool { return r == 0 })
}

// statusPaths are the paths of the entries of git status --porcelain without
// renames, each two letters and a space before its path. A folder is named
// without its slash.
func statusPaths(entries []string) []string {
	var paths []string
	for _, entry := range entries {
		paths = append(paths, strings.TrimSuffix(entry[3:], "/"))
	}
	return paths
}

// inTheWay are those of the uncommitted paths that are a changed path, a folder
// of one or below one, sorted.
func inTheWay(uncommitted, changed []string) []string {
	var found []string
	for _, path := range uncommitted {
		if slices.ContainsFunc(changed, func(other string) bool { return overlap(path, other) }) {
			found = append(found, path)
		}
	}
	slices.Sort(found)
	return found
}

func overlap(a, b string) bool {
	return a == b || strings.HasPrefix(a, b+"/") || strings.HasPrefix(b, a+"/")
}

func uncommittedError(checkout string, paths []string) error {
	switch len(paths) {
	case 0:
		return nil
	case 1:
		return fmt.Errorf("%s has uncommitted changes in %s", paths[0], checkout)
	}
	return fmt.Errorf("%s have uncommitted changes in %s", strings.Join(paths, ", "), checkout)
}
