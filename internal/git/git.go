// Package git runs git in a folder, and says what came of it. What belongs here
// is how a run of git is made, and why a failed one failed, as far as that can
// be said from the run alone. Why git is run, what becomes of what it answers
// and what the page reads of a failure are for the package that runs it.
package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"
	"time"

	"docket/internal/process"
)

// Program is the git at Path.
type Program struct {
	Path string
	// Limit ends each run.
	Limit time.Duration
}

// Run runs git with an argument list in dir, under the time limit, and returns
// its stdout. It is started by process.Command, so what git started is killed
// with it. git gets the process's environment without what points it at
// another repository than the one dir is in, and is told to answer in English. A
// failure is an *Error.
func (p Program) Run(ctx context.Context, dir string, args ...string) ([]byte, error) {
	args = append([]string{"-c", "core.fsmonitor=false"}, args...)
	ctx, cancel := context.WithTimeout(ctx, p.Limit)
	defer cancel()
	cmd := process.Command(ctx, p.Path, args...)
	cmd.Dir = dir
	// NotRepository tells git's words apart, so they must not be translated.
	cmd.Env = append(ownRepositoryEnv(cmd.Environ()), "LANGUAGE=en")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, &Error{Args: args, Stderr: "git did not answer in time", Cause: ctx.Err()}
		}
		return nil, &Error{Args: args, Stderr: stderr.String(), Cause: process.StartError(cmd, err)}
	}
	return stdout.Bytes(), nil
}

// ownRepositoryEnv is env without what points git at another repository than
// the one in the folder it runs in, as a hook's or a shell alias's environment
// does, or lets it count another's objects as this one's. It changes env.
func ownRepositoryEnv(env []string) []string {
	return slices.DeleteFunc(env, func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		switch name {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY", "GIT_NAMESPACE",
			"GIT_ALTERNATE_OBJECT_DIRECTORIES":
			return true
		}
		return false
	})
}

// MainCheckout returns the folder of the main checkout of the repository that
// dir is in, which is the same from every worktree of it. It is false when dir
// is in no git repository, also when dir does not exist or is no folder. A
// failure is an *Error.
func (p Program) MainCheckout(ctx context.Context, dir string) (string, bool, error) {
	// git cannot be run in what is no folder, which would read as its failure.
	info, err := os.Stat(dir)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) || err == nil && !info.IsDir() {
		return "", false, nil
	}
	args := []string{"worktree", "list", "--porcelain", "-z"}
	out, err := p.Run(ctx, dir, args...)
	if failed, ok := errors.AsType[*Error](err); ok && failed.NotRepository() {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	// The main checkout is listed first, and each attribute ends with a NUL.
	first, _, _ := strings.Cut(string(out), "\x00")
	main, ok := strings.CutPrefix(first, "worktree ")
	if !ok {
		return "", false, &Error{Args: args, Stderr: "git listed no worktree", Cause: fmt.Errorf("unexpected worktree list in %s: %q", dir, first)}
	}
	return main, true, nil
}

// BranchCommit returns the full id of the commit of the branch, in the
// repository that dir is in. The branch is the name of refs/heads/<branch>
// exactly: no revision syntax is read. It is false when there is no such
// branch. A failure is an *Error.
func (p Program) BranchCommit(ctx context.Context, dir, branch string) (string, bool, error) {
	// No ref has a NUL byte, and no program can be given one.
	if strings.ContainsRune(branch, 0) {
		return "", false, nil
	}
	ref := "refs/heads/" + branch
	out, err := p.Run(ctx, dir, "for-each-ref", "--format=%(objectname) %(refname)", ref)
	if err != nil {
		return "", false, err
	}
	commit, found := commitOf(string(out), ref)
	return commit, found, nil
}

// commitOf is the commit of ref in lines of a commit and a ref each.
// for-each-ref also lists the refs below a name, and those a pattern matches.
func commitOf(list, ref string) (string, bool) {
	for line := range strings.Lines(list) {
		commit, name, _ := strings.Cut(strings.TrimSuffix(line, "\n"), " ")
		if name == ref {
			return commit, true
		}
	}
	return "", false
}

// MainHasScript reports whether the commit of the branch main has a file
// script/test, in the repository that dir is in. It is false when there is no
// branch main. A failure is an *Error.
func (p Program) MainHasScript(ctx context.Context, dir string) (bool, error) {
	commit, found, err := p.BranchCommit(ctx, dir, "main")
	if err != nil || !found {
		return false, err
	}
	out, err := p.Run(ctx, dir, "ls-tree", "--full-tree", "--format=%(objecttype)", commit, "--", "script/test")
	if err != nil {
		return false, err
	}
	return strings.TrimSuffix(string(out), "\n") == "blob", nil
}

// MergeCommit returns the full id of the newest merge commit that commit has and
// the branch main does not, in the repository that dir is in, or "" when there
// is none. A failure, one for no branch main included, is an *Error.
func (p Program) MergeCommit(ctx context.Context, dir, commit string) (string, error) {
	out, err := p.Run(ctx, dir, "rev-list", "--merges", "--date-order", "--max-count=1", commit, "^refs/heads/main")
	if err != nil {
		return "", err
	}
	return strings.TrimSuffix(string(out), "\n"), nil
}

// Error is a failed run of git: the arguments git was given, what it wrote to
// stderr, and what ended the run. Of a run that its context ended, Stderr says
// that git did not answer in time.
type Error struct {
	Args   []string
	Stderr string
	Cause  error
}

func (e *Error) Error() string {
	return fmt.Sprintf("git %s failed: %v: %s", strings.Join(e.Args, " "), e.Cause, e.Stderr)
}

// Unwrap returns what ended the run.
func (e *Error) Unwrap() error { return e.Cause }

// NotRepository tells that git exited non-zero because the folder is in no
// work tree.
func (e *Error) NotRepository() bool {
	var exited *exec.ExitError
	return errors.As(e.Cause, &exited) && strings.Contains(e.Stderr, "not a git repository")
}
