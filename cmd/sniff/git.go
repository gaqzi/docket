package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

// gitFunc runs git in dir with the args and returns what it printed.
type gitFunc func(dir string, args ...string) ([]byte, error)

// gitIn returns the gitFunc that runs the git on PATH until ctx is done.
func gitIn(ctx context.Context) gitFunc {
	return func(dir string, args ...string) ([]byte, error) {
		cmd := exec.CommandContext(ctx, "git", args...)
		cmd.Dir = dir
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			said := quote(strings.TrimSpace(stderr.String()))
			return nil, fmt.Errorf("git %s in %s said %s: %w", args[0], quote(dir), said, err)
		}
		return out, nil
	}
}

// repoRoot is the root, with symlinks resolved, of the repo holding dir.
func repoRoot(git gitFunc, dir string) (string, error) {
	out, err := git(dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", fmt.Errorf("find the repo holding %s: %w", quote(dir), err)
	}
	return strings.TrimSuffix(string(out), "\n"), nil
}

// readFiles returns the counted files among those git tracks in the repo.
func readFiles(git gitFunc, root string) ([]file, error) {
	out, err := git(root, "ls-files", "-z", "--deduplicate")
	if err != nil {
		return nil, fmt.Errorf("list the files: %w", err)
	}
	var files []file
	for name := range strings.SplitSeq(string(out), "\x00") {
		if name == "" {
			continue
		}
		content, held, err := readHeld(root, name)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", quote(name), err)
		}
		if !held {
			continue
		}
		if lines, ok := countLines(name, content); ok {
			files = append(files, file{path: name, lines: lines})
		}
	}
	return files, nil
}

// readHeld reads the regular file that git calls name below root, and reports
// false when the working tree holds none there: it is missing, something else,
// or reached through a symlink. Its errors leave out the path.
func readHeld(root, name string) ([]byte, bool, error) {
	held, err := isRegularBelow(root, name)
	if isMissing(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, withoutPath(err)
	}
	if !held {
		return nil, false, nil
	}
	content, err := os.ReadFile(filepath.Join(root, name))
	if err != nil {
		return nil, false, withoutPath(err)
	}
	return content, true, nil
}

// isRegularBelow reports whether the slash-separated name is a regular file
// reached from root through folders only. It follows no symlink below root.
func isRegularBelow(root, name string) (bool, error) {
	full := root
	var info fs.FileInfo
	for part := range strings.SplitSeq(name, "/") {
		if info != nil && !info.IsDir() {
			return false, nil
		}
		full = filepath.Join(full, part)
		var err error
		if info, err = os.Lstat(full); err != nil {
			return false, err
		}
	}
	return info.Mode().IsRegular(), nil
}

// isMissing reports whether err says that there is nothing at a path.
func isMissing(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
}

// withoutPath is the cause of a file system error, without the path, which may
// hold characters that must be quoted.
func withoutPath(err error) error {
	if pathErr, ok := errors.AsType[*fs.PathError](err); ok {
		return pathErr.Err
	}
	return err
}

// readCommits returns the names each commit reachable from HEAD touched,
// whatever the user's git config says.
func readCommits(git gitFunc, root string) ([][]string, error) {
	return readLog(git, root, "%x00")
}

// readLog is readCommits with git's format for what starts each commit.
func readLog(git gitFunc, root, format string) ([][]string, error) {
	out, err := git(root, "log", "-z", "--no-merges", "--no-renames", "--name-only", "--format="+format,
		"--root", "--no-show-signature", "--no-relative", "HEAD", "--")
	if err != nil {
		return nil, fmt.Errorf("read the commits: %w", err)
	}
	return parseLog(out), nil
}

// parseLog reads the output of git log -z --name-only --format=%x00: an empty
// field starts each commit, and a newline parts it from its first name.
func parseLog(out []byte) [][]string {
	var commits [][]string
	starting := true
	for field := range strings.SplitSeq(string(out), "\x00") {
		if field == "" {
			starting = true
			continue
		}
		if !starting {
			commits[len(commits)-1] = append(commits[len(commits)-1], field)
			continue
		}
		if name := strings.TrimPrefix(field, "\n"); name != "" {
			commits = append(commits, []string{name})
			starting = false
		}
	}
	return commits
}
