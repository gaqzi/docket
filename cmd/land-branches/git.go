package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"
	"time"
)

// gitFunc runs git in the folder dir and returns what it wrote on stdout.
type gitFunc func(dir string, args ...string) ([]byte, error)

// errNotRepository is the identity of a git that failed because the folder is
// in no repository. Only git's words tell it, so gitWith has git answer in
// English: they must not be translated.
var errNotRepository = errors.New("not a git repository")

// errStatusOne is the identity of a git that ran and ended with status 1, as
// git does to say no, so that it can be told from one that could not tell.
var errStatusOne = errors.New("git ended with status 1")

// errOverdue is the identity of a git that was ended because it did not end
// within its limit.
var errOverdue = errors.New("did not end within its limit")

// gitOutputWait is how long what git left running may keep its output open once
// git has ended, before that is closed.
const gitOutputWait = time.Second

// gitWith runs the git on the PATH in env with the environment env. A git that
// is run is not cut off by a stop: it runs on when ctx is done. One that has not
// ended within limit is ended with its process group, as endGroup does, and
// gives an errOverdue with the command and the limit on its last line. git runs
// in a session of its own, so that a Ctrl-C does not reach it and it has no
// terminal to stop at. It is told to start nothing that stays, and to merge as
// the command asks: without what the owner's branch.main.mergeOptions and
// pull.twohead say, which can squash a merge or drop the work of the merged
// branch. A rebase keeps the first pull.twohead it reads, which no setting here
// replaces, so it has to name its strategy itself. While lock is armed each git
// is handed it, so that it is held for as long as git runs, also after the
// command is killed, and it is given up once git has returned. A git that ended
// with status 0 has succeeded, also when something it started still holds its
// output.
func gitWith(ctx context.Context, env []string, lock *gitLock, limit time.Duration, signal signalFunc) gitFunc {
	return func(dir string, args ...string) ([]byte, error) {
		program, err := programIn(env, "git")
		if err != nil {
			return nil, gitFailure(gitCommand(args), err.Error(), err)
		}
		var stdout, stderr bytes.Buffer
		settings := []string{
			"-c", "maintenance.auto=false", "-c", "gc.auto=0", "-c", "core.fsmonitor=false",
			"-c", "branch.main.mergeOptions=", "-c", "pull.twohead=ort",
			"-C", dir,
		}
		limited, cancel := context.WithTimeout(context.WithoutCancel(ctx), limit)
		defer cancel()
		cmd := exec.CommandContext(limited, program, append(settings, args...)...)
		// Not called once git has been waited for, so what a git that ended left
		// holding its output gets no signal. A git that ends just as the limit
		// passes can still count as overdue.
		ended := false
		var left error
		cmd.Cancel = func() error {
			ended = true
			left = endGroup(signal, cmd.Process.Pid)
			return left
		}
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		cmd.Env = append(slices.Clone(env), "LANGUAGE=en")
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		cmd.WaitDelay = gitOutputWait
		ran, locking := runHolding(cmd, lock)
		if locking != nil {
			return nil, fmt.Errorf("git -C %s %s: %w", dir, strings.Join(args, " "), locking)
		}
		// A limit that has passed before git starts keeps it from starting.
		if ended || errors.Is(ran, context.DeadlineExceeded) {
			return nil, errors.Join(left, overdueError(dir, args, limit))
		}
		if ran != nil {
			reason := gitReason(stderr.String(), stdout.String())
			if reason == "" {
				reason = fmt.Sprintf("git -C %s %s: %v", dir, strings.Join(args, " "), ran)
			}
			return nil, gitFailure(gitCommand(args), reason, ran)
		}
		return stdout.Bytes(), nil
	}
}

// runHolding runs cmd, which is handed lock when that is armed, and gives the
// lock up once cmd has returned. ran is how cmd ended, and locking why the lock
// could not be taken, so that cmd was not run, or could not be given up.
func runHolding(cmd *exec.Cmd, lock *gitLock) (ran, locking error) {
	held, err := lock.take()
	if err != nil {
		return nil, err
	}
	if held != nil {
		cmd.ExtraFiles = []*os.File{held}
	}
	ran = cmd.Run()
	// Go says this only of a program that ended with status 0.
	if errors.Is(ran, exec.ErrWaitDelay) {
		ran = nil
	}
	if held == nil {
		return ran, nil
	}
	if err := release(held); err != nil {
		return ran, errors.Join(ran, fmt.Errorf("give up git's lock: %w", err))
	}
	return ran, nil
}

// gitCommand is the git command of args, past the options that may go before
// it: the first argument that does not begin with "-".
func gitCommand(args []string) string {
	for _, arg := range args {
		if !strings.HasPrefix(arg, "-") {
			return arg
		}
	}
	return ""
}

// overdueError is the errOverdue of the git run in dir with args that did not end
// within limit. Its last line names the command, and which one of worktree's.
func overdueError(dir string, args []string, limit time.Duration) error {
	command := gitCommand(args)
	if command == "worktree" {
		command += " " + gitCommand(args[slices.Index(args, command)+1:])
	}
	failed := fmt.Errorf("git -C %s %s was ended:\ngit %s did not end within %s", dir, strings.Join(args, " "), command, spelled(limit))
	return identifiedError{failed, errOverdue}
}

// gitFailure is the error of the git command that failed for reason, where
// running it ended with the error ended.
func gitFailure(command, reason string, ended error) error {
	failed := fmt.Errorf("git %s failed:\n%s", command, reason)
	if strings.HasPrefix(reason, "fatal: not a git repository") {
		return identifiedError{failed, errNotRepository}
	}
	var exit *exec.ExitError
	if errors.As(ended, &exit) && exit.ExitCode() == 1 {
		return identifiedError{failed, errStatusOne}
	}
	return failed
}

// gitReason is the line of a failed git's output that says why: the first that
// begins with "error:" or "fatal:", stderr before stdout, and without one the
// first line that is not blank.
func gitReason(stderr, stdout string) string {
	lines := slices.Concat(strings.Split(stderr, "\n"), strings.Split(stdout, "\n"))
	for _, line := range lines {
		if strings.HasPrefix(line, "error:") || strings.HasPrefix(line, "fatal:") {
			return line
		}
	}
	for _, line := range lines {
		if strings.TrimSpace(line) != "" {
			return line
		}
	}
	return ""
}

// ownGitEnv is env without what points git at another repository than the one
// in the folder it runs in, as a hook's environment does, or lets it count
// another's objects as this one's.
func ownGitEnv(env []string) []string {
	return slices.DeleteFunc(slices.Clone(env), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		switch name {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY", "GIT_NAMESPACE",
			"GIT_ALTERNATE_OBJECT_DIRECTORIES":
			return true
		}
		return false
	})
}

// withCeiling is env with git told not to search for a repository above the
// folder dir from below it. dir goes first in the list, as git reads the entries
// after an empty one differently.
func withCeiling(env []string, dir string) []string {
	const prefix = "GIT_CEILING_DIRECTORIES="
	ceilings := dir
	var kept []string
	for _, entry := range env {
		set, found := strings.CutPrefix(entry, prefix)
		if !found {
			kept = append(kept, entry)
			continue
		}
		ceilings = dir + ":" + set
	}
	return append(kept, prefix+ceilings)
}
