package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// scriptTest runs a tree's script/test with the environment env. What it writes
// goes to a new log.
func scriptTest(ctx context.Context, env []string) checkFunc {
	return func(tree, logs string) (verdict, error) {
		log, err := newLog(logs)
		if err != nil {
			return verdict{}, err
		}
		got, runErr := runScript(ctx, env, tree, log)
		if err := log.Close(); err != nil {
			return verdict{}, errors.Join(runErr, fmt.Errorf("close the log %s: %w", log.Name(), err))
		}
		return got, runErr
	}
}

func newLog(logs string) (*os.File, error) {
	if err := os.MkdirAll(logs, 0o700); err != nil {
		return nil, fmt.Errorf("make the folder of logs %s: %w", logs, err)
	}
	log, err := os.CreateTemp(logs, "*.log")
	if err != nil {
		return nil, fmt.Errorf("make a log in %s: %w", logs, err)
	}
	return log, nil
}

// runScript runs the tree's script/test once. Every end but status 0 is a
// failed check, and so is a script that cannot be started.
func runScript(ctx context.Context, env []string, tree string, log *os.File) (verdict, error) {
	script := filepath.Join(tree, "script", "test")
	cmd := exec.CommandContext(ctx, script)
	cmd.Dir = tree
	cmd.Env = envIn(env, tree)
	cmd.Stdout = log
	cmd.Stderr = log
	if err := cmd.Start(); err != nil {
		return notStarted(log, err)
	}
	err := cmd.Wait()
	if _, ended := errors.AsType[*exec.ExitError](err); ended {
		return verdict{passed: false, log: log.Name(), runs: 1}, nil
	}
	if err != nil {
		return verdict{}, fmt.Errorf("wait for %s: %w", script, err)
	}
	return verdict{passed: true, log: log.Name(), runs: 1}, nil
}

// envIn is env for a program run in the folder dir: PWD names dir, and there is
// no OLDPWD. exec.Cmd sets PWD itself only when it is given no environment.
func envIn(env []string, dir string) []string {
	kept := slices.DeleteFunc(slices.Clone(env), func(entry string) bool {
		return strings.HasPrefix(entry, "PWD=") || strings.HasPrefix(entry, "OLDPWD=")
	})
	return append(kept, "PWD="+dir)
}

// notStarted writes to the log why script/test could not be started.
func notStarted(log *os.File, reason error) (verdict, error) {
	if _, err := io.WriteString(log, reason.Error()+"\n"); err != nil {
		return verdict{}, fmt.Errorf("write %q to the log %s: %w", reason, log.Name(), err)
	}
	return verdict{passed: false, log: log.Name(), runs: 0}, nil
}

// scriptEnv is what script/test is given of env: all but git's variables, and
// CI=1. envIn then sets PWD and drops OLDPWD for the folder it runs in.
func scriptEnv(env []string) []string {
	kept := slices.DeleteFunc(slices.Clone(env), func(entry string) bool {
		return strings.HasPrefix(entry, "GIT_") || strings.HasPrefix(entry, "CI=")
	})
	return append(kept, "CI=1")
}
