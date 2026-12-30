package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// errUncommitted is the identity of the error that names uncommitted work of the
// main checkout where a branch changes something.
var errUncommitted = errors.New("uncommitted changes")

// checkCommitted refuses to go on when the main checkout has uncommitted work,
// ignored files among it, where the commits from onto to tested change
// something, with an errUncommitted. Any other error means it could not look.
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

// uncommittedPathsError is the errUncommitted that names the uncommitted paths of the
// checkout that are in the way. It has at least one path.
type uncommittedPathsError struct {
	checkout string
	paths    []string
}

func (u uncommittedPathsError) Error() string {
	if len(u.paths) == 1 {
		return fmt.Sprintf("%s has uncommitted changes in %s", u.paths[0], u.checkout)
	}
	return fmt.Sprintf("%s have uncommitted changes in %s", strings.Join(u.paths, ", "), u.checkout)
}

func (u uncommittedPathsError) Is(target error) bool { return target == errUncommitted }

// uncommittedError is the uncommittedPathsError of paths, or nil when there is none.
func uncommittedError(checkout string, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	return uncommittedPathsError{checkout: checkout, paths: paths}
}
