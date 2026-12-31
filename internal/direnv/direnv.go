// Package direnv runs direnv and says what came of it. What belongs here is how
// a command is run in a folder's direnv environment. Which command, and in
// which folder, is for the package that runs it.
package direnv

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"docket/internal/process"
)

// Program is the direnv program.
type Program struct{ Path string }

// LoadError is an .envrc, in the folder Dir, that did not load. Printed is the
// end of what direnv and the shell printed while loading it, without colours, or
// how direnv ended when they printed nothing.
type LoadError struct{ Dir, Printed string }

func (e *LoadError) Error() string { return e.Summary() + ":\n" + e.Printed }

// Summary is Error without what was printed.
func (e *LoadError) Summary() string { return "the .envrc in " + e.Dir + " did not load" }

// UnfinishedError is a load of the .envrc in the folder Dir that its context
// ended, with Cause.
type UnfinishedError struct {
	Dir   string
	Cause error
}

func (e *UnfinishedError) Error() string {
	return "the .envrc in " + e.Dir + " was not loaded: " + e.Cause.Error()
}

// Unwrap returns Cause.
func (e *UnfinishedError) Unwrap() error { return e.Cause }

// Within returns command as it is to be run so that it has the direnv
// environment of dir, an absolute path: command itself when neither dir nor a
// folder above it has an .envrc, and then direnv is not run. It runs nothing of
// the .envrc. It fails when direnv would not load it, as not allowed or denied.
func (x Program) Within(ctx context.Context, dir string, command []string) ([]string, error) {
	rc, err := x.allowedEnvrc(ctx, dir)
	if err != nil {
		return nil, err
	}
	if rc == "" {
		return command, nil
	}
	return append([]string{x.Path, "exec", dir}, command...), nil
}

// Load loads the environment of dir, to see that it does load, and fails with a
// *LoadError when it does not. It fails as Within does, running nothing, for an
// .envrc direnv would not load.
func (x Program) Load(ctx context.Context, dir string) error {
	rc, err := x.allowedEnvrc(ctx, dir)
	if err != nil || rc == "" {
		return err
	}
	return x.load(ctx, dir, rc)
}

// allowedEnvrc returns the folder of the .envrc that dir has, "" when neither
// dir nor a folder above it has one, and then direnv is not run. It fails for one
// that is not allowed.
func (x Program) allowedEnvrc(ctx context.Context, dir string) (string, error) {
	if !HasEnvrc(dir) {
		return "", nil
	}
	cmd := process.Command(ctx, x.Path, "status", "--json")
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			err = context.Cause(ctx)
		} else if message := strings.TrimSpace(stderr.String()); message != "" {
			err = errors.New(message)
		}
		return "", fmt.Errorf("direnv cannot check %s: %w", dir, process.StartError(cmd, err))
	}
	var status struct {
		State struct {
			Found *struct {
				// Allowed is 0 for allowed, 1 for not allowed and 2 for denied.
				Allowed *int   `json:"allowed"`
				Path    string `json:"path"`
			} `json:"foundRC"`
		} `json:"state"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &status, jsontext.AllowInvalidUTF8(true)); err != nil {
		return "", fmt.Errorf("direnv cannot check %s: cannot read its status %q: %w", dir, stdout.String(), err)
	}
	found := status.State.Found
	if found == nil {
		return "", nil
	}
	if found.Allowed == nil {
		return "", fmt.Errorf("direnv cannot check %s: its status does not say whether %s is allowed", dir, found.Path)
	}
	if *found.Allowed != 0 {
		return "", fmt.Errorf("direnv has not allowed the .envrc in %[1]s: run 'direnv allow' in %[1]s", filepath.Dir(found.Path))
	}
	return filepath.Dir(found.Path), nil
}

// strict is what the bash that loads an .envrc reads first, so that the load
// ends at the first command that fails. Unset at once, it reaches no program
// the .envrc runs.
const strict = "unset BASH_ENV\nset -e\n"

// load runs the .envrc that dir has, in the folder rc, and fails with a
// *LoadError when any of it fails. It goes by how direnv ends: an .envrc that
// leaves a process behind has loaded.
func (x Program) load(ctx context.Context, dir, rc string) (failed error) {
	rules, err := writeStrict()
	if err != nil {
		return fmt.Errorf("direnv cannot check %s: %w", dir, err)
	}
	defer func() {
		if err := os.Remove(rules); err != nil {
			failed = errors.Join(failed, fmt.Errorf("direnv cannot check %s: %w", dir, err))
		}
	}()
	cmd := process.Command(ctx, x.Path, "exec", dir, "true")
	cmd.Dir = dir
	// nix-direnv would otherwise give the last environment that did load.
	cmd.Env = append(os.Environ(), "BASH_ENV="+rules, "_nix_direnv_allow_fallback=0")
	var printed bytes.Buffer
	cmd.Stdout, cmd.Stderr = &printed, &printed
	err = cmd.Run()
	switch {
	case err == nil || errors.Is(err, exec.ErrWaitDelay):
		return nil
	case ctx.Err() != nil:
		return &UnfinishedError{Dir: rc, Cause: context.Cause(ctx)}
	}
	said := end(printed.String())
	if said == "" {
		said = process.StartError(cmd, err).Error()
	}
	return &LoadError{Dir: rc, Printed: said}
}

// terminalCode is a sequence that colours a terminal's text or moves in it.
var terminalCode = regexp.MustCompile(`\x1b\[[0-?]*[ -/]*[@-~]`)

// printedLines is how many of the last lines of a failed load are kept.
const printedLines = 20

// end returns the last printedLines lines of printed, without terminal codes.
func end(printed string) string {
	lines := strings.Split(strings.TrimRight(terminalCode.ReplaceAllString(printed, ""), "\n"), "\n")
	return strings.Join(lines[max(0, len(lines)-printedLines):], "\n")
}

// writeStrict writes strict to a new file and returns its path.
func writeStrict() (string, error) {
	file, err := os.CreateTemp("", "docket-strict-*.sh")
	if err != nil {
		return "", fmt.Errorf("cannot write the rules of a load: %w", err)
	}
	_, err = file.WriteString(strict)
	if err = errors.Join(err, file.Close()); err != nil {
		return "", fmt.Errorf("cannot write the rules of a load: %w", errors.Join(err, os.Remove(file.Name())))
	}
	return file.Name(), nil
}

// HasEnvrc reports whether dir or a folder above it has an .envrc.
func HasEnvrc(dir string) bool {
	for {
		if _, err := os.Stat(filepath.Join(dir, ".envrc")); err == nil {
			return true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return false
		}
		dir = parent
	}
}
