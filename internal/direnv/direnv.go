// Package direnv runs direnv and says what came of it. What belongs here is how
// a command is run in a folder's direnv environment. Which command, and in
// which folder, is for the package that runs it.
package direnv

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"docket/internal/process"
)

// Program is the direnv program.
type Program struct{ Path string }

// Within returns command as it is to be run so that it has the direnv
// environment of dir, an absolute path: command itself when neither dir nor a
// folder above it has an .envrc, and then direnv is not run. It runs nothing of
// the .envrc. It fails when direnv would not load it, as not allowed or denied.
func (x Program) Within(ctx context.Context, dir string, command []string) ([]string, error) {
	if !hasEnvrc(dir) {
		return command, nil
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
		return nil, fmt.Errorf("direnv cannot check %s: %w", dir, process.StartError(cmd, err))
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
	if err := json.Unmarshal(stdout.Bytes(), &status); err != nil {
		return nil, fmt.Errorf("direnv cannot check %s: cannot read its status %q: %w", dir, stdout.String(), err)
	}
	found := status.State.Found
	if found == nil {
		return command, nil
	}
	if found.Allowed == nil {
		return nil, fmt.Errorf("direnv cannot check %s: its status does not say whether %s is allowed", dir, found.Path)
	}
	if *found.Allowed != 0 {
		return nil, fmt.Errorf("direnv has not allowed the .envrc in %[1]s: run 'direnv allow' in %[1]s", filepath.Dir(found.Path))
	}
	return append([]string{x.Path, "exec", dir}, command...), nil
}

// hasEnvrc reports whether dir or a folder above it has an .envrc.
func hasEnvrc(dir string) bool {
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
