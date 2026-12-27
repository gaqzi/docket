package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// namedPath returns the path from the repo's root of the one in paths, read
// from dir, and "" when paths is empty. It refuses a path that is missing or
// outside the repo.
func namedPath(root, dir string, paths []string) (string, error) {
	if len(paths) == 0 {
		return "", nil
	}
	typed := paths[0]
	resolved, err := resolveParent(dir, typed)
	if isMissing(err) {
		return "", fmt.Errorf("%s: no such file or folder", quote(typed))
	}
	if err != nil {
		return "", fmt.Errorf("resolve %s: %w", quote(typed), withoutPath(err))
	}
	named, inside := fromRoot(root, resolved)
	if !inside {
		return "", fmt.Errorf("%s: outside the repo", quote(typed))
	}
	return named, nil
}

// resolveParent is the absolute path of typed, read from dir, with the symlinks
// on the way to it resolved. A symlink that typed itself names is kept, and
// typed must exist.
func resolveParent(dir, typed string) (string, error) {
	if typed == "" {
		return "", os.ErrNotExist
	}
	from, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", err
	}
	full := filepath.Clean(typed)
	if !filepath.IsAbs(full) {
		full = filepath.Join(from, full)
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(full))
	if err != nil {
		return "", err
	}
	resolved := filepath.Join(parent, filepath.Base(full))
	if _, err := os.Lstat(resolved); err != nil {
		return "", err
	}
	return resolved, nil
}

// fromRoot is the slash-separated path of full from root, and false when full
// is not root or below it.
func fromRoot(root, full string) (string, bool) {
	rel, err := filepath.Rel(root, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, "../") {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

// checkHolds refuses a named path that holds no counted file.
func checkHolds(files []file, named string, paths []string) error {
	if len(paths) == 0 || slices.ContainsFunc(files, func(f file) bool { return below(named, f.path) }) {
		return nil
	}
	return fmt.Errorf("%s: holds no counted file (untracked, binary, a lockfile or a symlink)", quote(paths[0]))
}
