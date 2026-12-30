// Package landbranches runs land-branches for one branch, and says what came of
// it. What belongs here is which land-branches is run, what it is started with,
// how it is ended, and what of its end can be read from the run alone. When a
// branch is landed, and what becomes of the answer, is for the package that
// runs it.
package landbranches

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"docket/internal/process"
)

const name = "land-branches"

// grace is the Grace of a Program that gives none.
const grace = 10 * time.Second

// Landed is a branch that is on main: the commit main has with it, and how many
// times its tests were run to get it there.
type Landed struct {
	Commit string
	Tests  int
}

// Program is the land-branches in the folder Beside, or the one on PATH when
// Beside is empty or has none.
type Program struct {
	Beside string
	// Grace is how long a run has to end after SIGTERM before it is killed.
	// Zero means 10 seconds.
	Grace time.Duration
	// Environ is the environment of a run, without the marks of docket's dev
	// shell. Nil means docket's own.
	Environ []string
}

// Land lands branch of the repository that the folder repo is in on the
// repository's main branch, and returns what landed. It has landed when the run
// says so, however the run then ends. When ctx ends, land-branches gets SIGTERM,
// and is killed once Grace has passed. The text of a failure is the last line
// the run wrote to stderr, else how it ended, else why it could not be started.
func (p Program) Land(ctx context.Context, repo, branch string) (Landed, error) {
	path, err := p.path()
	if err != nil {
		return Landed{}, err
	}
	cmd := process.Command(ctx, path, "--repo", repo, "--", branch)
	cmd.Env = p.environ()
	// SIGTERM to land-branches alone: it ends script/test itself, and lets its
	// git finish.
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = cmp.Or(p.Grace, grace)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	if landed, ok := landedIn(stdout.String(), branch); ok {
		return landed, nil
	}
	if cmd.ProcessState == nil {
		return Landed{}, err
	}
	return Landed{}, errors.New(cmp.Or(lastLine(stderr.String()), cmd.ProcessState.String()))
}

// path is the land-branches to run.
func (p Program) path() (string, error) {
	if p.Beside != "" {
		if beside, err := exec.LookPath(filepath.Join(p.Beside, name)); err == nil {
			return beside, nil
		}
	}
	return exec.LookPath(name)
}

// environ is the environment of a run. With the marks of docket's dev shell,
// the scripts of a docket repository would take themselves to be in it.
func (p Program) environ() []string {
	environ := p.Environ
	if environ == nil {
		environ = os.Environ()
	}
	return slices.DeleteFunc(slices.Clone(environ), func(entry string) bool {
		variable, _, _ := strings.Cut(entry, "=")
		return variable == "FLAKE_DEV_SHELL" || variable == "DOCKET_DEV_SHELL_ENTERED"
	})
}

// landedIn is what the outcome line in stdout says of branch, when it says that
// the branch landed.
func landedIn(stdout, branch string) (Landed, bool) {
	for line := range strings.Lines(stdout) {
		var said struct {
			Outcome string `json:"outcome"`
			Branch  string `json:"branch"`
			Commit  string `json:"commit"`
			Tests   int    `json:"tests"`
		}
		// A line that is no JSON is no outcome line.
		if err := json.Unmarshal([]byte(line), &said); err != nil {
			continue
		}
		if said.Outcome == "landed" && said.Branch == branch {
			return Landed{Commit: said.Commit, Tests: said.Tests}, true
		}
	}
	return Landed{}, false
}

// lastLine is the last line of s that is not blank, trimmed.
func lastLine(s string) string {
	s = strings.TrimSpace(s)
	return strings.TrimSpace(s[strings.LastIndex(s, "\n")+1:])
}
