package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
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

// identifiedError is a git failure with an identity and the failure's own
// message.
type identifiedError struct {
	error

	identity error
}

func (e identifiedError) Is(target error) bool { return target == e.identity }

// gitWith runs the git on PATH with the environment env.
func gitWith(ctx context.Context, env []string) gitFunc {
	return func(dir string, args ...string) ([]byte, error) {
		var stdout, stderr bytes.Buffer
		cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(slices.Clone(env), "LANGUAGE=en")
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			reason := gitReason(stderr.String(), stdout.String())
			if reason == "" {
				reason = fmt.Sprintf("git -C %s %s: %v", dir, strings.Join(args, " "), err)
			}
			return nil, gitFailure(gitCommand(args), reason, err)
		}
		return stdout.Bytes(), nil
	}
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
// in the folder it runs in, as a hook's environment does.
func ownGitEnv(env []string) []string {
	return slices.DeleteFunc(slices.Clone(env), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		switch name {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY", "GIT_NAMESPACE":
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
