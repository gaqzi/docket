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

// The ways a branch comes back from a run that could try it, as land-branches
// says them.
const (
	// Failed is a branch whose checks failed.
	Failed = "failed"
	// Conflict is a branch that conflicts with main.
	Conflict = "conflict"
)

// Outcome is what a run says came of a branch: Returned is "" when the branch is
// on main, else why it is not. Tests is how many times its tests were run.
type Outcome struct {
	Returned string
	// Commit is the one main has with a branch that landed.
	Commit string
	Tests  int
	// Onto is the commit of main that a branch not landed was tried on, Files
	// those in conflict with it and Log the file that the failed checks wrote.
	Onto  string
	Files []string
	Log   string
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
// repository's main branch, and returns what came of it. It has landed when the
// run says so, however the run then ends. A branch that failed or conflicts is
// said by a run that neither ended with status 2 or 4 nor was ended by a signal,
// and is no error. When ctx ends, land-branches gets SIGTERM, and is killed once
// Grace has passed. Every other end is a failure, whose text is the last line the
// run wrote to stderr, else how it ended, else why it could not be started.
func (p Program) Land(ctx context.Context, repo, branch string) (Outcome, error) {
	path, err := p.path()
	if err != nil {
		return Outcome{}, err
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
	if said, ok := outcomeIn(stdout.String(), branch); ok && (said.Returned == "" || !brokeOff(cmd.ProcessState)) {
		return said, nil
	}
	if cmd.ProcessState == nil {
		return Outcome{}, err
	}
	return Outcome{}, errors.New(cmp.Or(lastLine(stderr.String()), cmd.ProcessState.String()))
}

// brokeOff says that the run ended with the status of a branch that could not be
// tried or of a run that could not go on, or by a signal.
func brokeOff(state *os.ProcessState) bool {
	code := state.ExitCode()
	return code == 2 || code == 4 || code < 0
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

// outcomeIn is what the outcome line in stdout says of branch, when there is one
// that says it landed, failed or conflicts.
func outcomeIn(stdout, branch string) (Outcome, bool) {
	for line := range strings.Lines(stdout) {
		var said struct {
			Outcome string   `json:"outcome"`
			Branch  string   `json:"branch"`
			Commit  string   `json:"commit"`
			Tests   int      `json:"tests"`
			Onto    string   `json:"onto"`
			Files   []string `json:"files"`
			Log     string   `json:"log"`
		}
		// A line that is no JSON is no outcome line.
		if err := json.Unmarshal([]byte(line), &said); err != nil || said.Branch != branch {
			continue
		}
		got := Outcome{Returned: said.Outcome, Commit: said.Commit, Tests: said.Tests, Onto: said.Onto, Files: said.Files, Log: said.Log}
		switch said.Outcome {
		case "landed":
			got.Returned = ""
			return got, true
		case Failed, Conflict:
			return got, true
		}
	}
	return Outcome{}, false
}

// lastLine is the last line of s that is not blank, trimmed.
func lastLine(s string) string {
	s = strings.TrimSpace(s)
	return strings.TrimSpace(s[strings.LastIndex(s, "\n")+1:])
}
