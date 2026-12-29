package main

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"slices"
	"strings"
)

// gitFunc runs git in the folder dir and returns what it wrote on stdout.
type gitFunc func(dir string, args ...string) ([]byte, error)

// gitWith runs the git on PATH with the environment env.
func gitWith(ctx context.Context, env []string) gitFunc {
	return func(dir string, args ...string) ([]byte, error) {
		var stdout, stderr bytes.Buffer
		cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
		cmd.Env = env
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			reason := gitReason(stderr.String(), stdout.String())
			if reason == "" {
				reason = fmt.Sprintf("git -C %s %s: %v", dir, strings.Join(args, " "), err)
			}
			return nil, fmt.Errorf("git %s failed:\n%s", args[0], reason)
		}
		return stdout.Bytes(), nil
	}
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
