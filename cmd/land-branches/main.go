// Command land-branches puts a branch of a git repository on its main branch,
// only when the repository's script/test passes on the two together. It rebases
// the branch's commit onto main in a worktree of its own, runs script/test
// there and fast-forwards main to what was tested. When main has moved
// meanwhile, it does this again on the new main, without testing a commit twice.
// What came of the branch is one JSON line on stdout.
//
// SIGTERM, SIGINT and a SIGHUP that was not ignored stop a run: script/test and
// all it started in its process group are ended, and main is not moved. A stop
// that comes once main has moved changes nothing.
//
// What does not end is given up. A run of script/test that takes more than 30
// minutes is ended as a stop ends it, and has failed. A git command that takes
// more than 5 minutes is ended with its process group, and counts as one that
// failed: a merge that left main with the tested commit has still landed the
// branch. A stop does not end git.
//
// One run at a time works on a repository: a second one says that it waits, and
// takes its turn once the first has ended. A stop ends the wait, and the limits
// do not count it. A run that was killed can leave its script/test running and
// its worktree; the next run that tries a branch ends the one and removes the
// other. It ends a process group only when it can tell that it is the killed
// run's, and stops with the reason when it cannot.
// While a git of a killed run, or something that git started, still holds git's
// lock, the next run stops and names the lock.
//
// It exits with status 0 when the branch landed, 1 when it conflicts with main
// or its checks failed, 2 for a mistake in the command line or a branch that
// cannot be tried and 4 when it could not go on or was stopped before the branch
// landed, with the reason last on stderr.
package main

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
)

const usage = "usage: land-branches [--repo <folder>] <branch>"

const (
	statusLanded    = 0
	statusNotLanded = 1
	statusRefused   = 2
	statusStopped   = 4
)

// limits are how long what a run starts may take before it is ended.
type limits struct {
	script time.Duration // each run of script/test
	git    time.Duration // each git command
}

// builtLimits are the limits of the built command.
var builtLimits = limits{script: 30 * time.Minute, git: 5 * time.Minute}

// command is what the command line asks for.
type command struct {
	repo   string
	branch string
}

func main() {
	ctx, unregister := stopContext(context.Background(), signal.Ignored)
	status := run(ctx, os.Args[1:], os.Environ(), os.UserCacheDir, builtLimits, os.Stdout, os.Stderr)
	unregister()
	os.Exit(status)
}

// stopContext is parent, done also at the first of the stopSignals. The returned
// function gives the signals up and must be called.
func stopContext(parent context.Context, ignored func(os.Signal) bool) (context.Context, context.CancelFunc) {
	return signal.NotifyContext(parent, stopSignals(ignored)...)
}

// stopSignals are the signals that stop a run: SIGTERM, SIGINT and, unless
// ignored says the command was started ignoring it, as with nohup, SIGHUP.
func stopSignals(ignored func(os.Signal) bool) []os.Signal {
	stops := []os.Signal{syscall.SIGTERM, syscall.SIGINT}
	if !ignored(syscall.SIGHUP) {
		stops = append(stops, syscall.SIGHUP)
	}
	return stops
}

// run executes one command line with the environment env, working below the
// folder userCacheDir finds, and returns the exit status. It writes the outcome
// to stdout, and to stderr the warnings and then, last, the error that stopped
// it, if one did. Once ctx is done the run is stopped: unless the branch has
// landed, the status is 4 and the last line says so, unless the error is
// errAfterMerge: then the last line gives the reason of its own.
func run(ctx context.Context, args, env []string, userCacheDir func() (string, error), within limits, stdout, stderr io.Writer) int {
	status, err := attempt(ctx, args, env, userCacheDir, within, stdout, stderr)
	if err != nil {
		report(stderr, err)
	}
	return status
}

// report writes the error that stopped the command to stderr, and says on the
// process's own stderr when it cannot.
func report(stderr io.Writer, stopped error) {
	if _, err := fmt.Fprintln(stderr, stopped); err != nil {
		fmt.Fprintln(os.Stderr, "land-branches: could not write the reason:", err, stopped)
	}
}

// attempt is run without the report: it returns the error that stopped the
// command along with the exit status.
func attempt(ctx context.Context, args, env []string, userCacheDir func() (string, error), within limits, stdout, stderr io.Writer) (int, error) {
	got, status, err := landAsked(ctx, args, env, userCacheDir, within, stderr)
	if ctx.Err() != nil && got.Outcome != outcomeLanded && !errors.Is(err, errAfterMerge) {
		// A stop outweighs the rest, and is alone on the last line.
		if errors.Is(err, errStopped) {
			return statusStopped, err
		}
		return statusStopped, errors.Join(err, errStopped)
	}
	if err != nil {
		return status, err
	}
	if err := writeOutcome(stdout, got); err != nil {
		return statusStopped, err
	}
	return exitStatus(got), nil
}

// printed keeps what is read of the outcome line in the bytes it always had: <,
// >, & and U+2028 escaped, and U+FFFD for a byte of a name that is not UTF-8.
var printed = json.JoinOptions(jsontext.EscapeForHTML(true), jsontext.EscapeForJS(true), jsontext.AllowInvalidUTF8(true))

// writeOutcome writes to stdout the line that says what came of a branch, in one
// write.
func writeOutcome(stdout io.Writer, got outcome) error {
	data, err := json.Marshal(got, printed)
	if err == nil {
		_, err = stdout.Write(append(data, '\n'))
	}
	if err != nil {
		return fmt.Errorf("write that %s %s: %w", got.Branch, got.Outcome, err)
	}
	return nil
}

// landAsked lands what the command line args asks for. With an error it also
// returns the exit status that error calls for.
func landAsked(ctx context.Context, args, env []string, userCacheDir func() (string, error), within limits, stderr io.Writer) (outcome, int, error) {
	asked, err := parseArgs(args)
	if err != nil {
		return outcome{}, statusRefused, fmt.Errorf("%w\n%s", err, usage)
	}
	found, err := userCacheDir()
	if err != nil {
		return outcome{}, statusStopped, fmt.Errorf("find the cache folder: %w", err)
	}
	// git and script/test run in other folders, where a relative path would name
	// another place.
	cacheDir, err := filepath.Abs(found)
	if err != nil {
		return outcome{}, statusStopped, fmt.Errorf("make the cache folder %s absolute: %w", found, err)
	}
	lock := &workLock{}
	procs := psControl(env)
	git := gitWith(ctx, withCeiling(ownGitEnv(env), ownFolder(cacheDir)), &lock.git, within.git, procs.signal)
	check := scriptTest(ctx, scriptEnv(env), procs, within.script)
	got, err := land(ctx, git, check, procs, lock, cacheDir, asked.repo, asked.branch, stderr)
	if err != nil {
		return outcome{}, errorStatus(err), err
	}
	return got, 0, nil
}

func errorStatus(stopped error) int {
	if _, refused := errors.AsType[refusal](stopped); refused {
		return statusRefused
	}
	return statusStopped
}

func exitStatus(got outcome) int {
	if got.Outcome == outcomeLanded {
		return statusLanded
	}
	return statusNotLanded
}

// parseArgs reads the command line: the folder of the repository, the current
// one when left out, and exactly one branch.
func parseArgs(args []string) (command, error) {
	var asked command
	flags := flag.NewFlagSet("land-branches", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&asked.repo, "repo", ".", "any folder of the repository")
	if err := flags.Parse(args); err != nil {
		return command{}, err
	}
	// git -C "" would mean the current folder.
	if asked.repo == "" {
		return command{}, fmt.Errorf("expected a folder for --repo, got %q", asked.repo)
	}
	if flags.NArg() != 1 {
		return command{}, fmt.Errorf("expected one branch, got %q", flags.Args())
	}
	asked.branch = flags.Arg(0)
	return asked, nil
}
