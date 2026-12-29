// Command land-branches puts a branch of a git repository on its main branch,
// only when the repository's script/test passes on the two together. It rebases
// the branch's commit onto main in a worktree of its own, runs script/test
// there and fast-forwards main to what was tested. When main has moved
// meanwhile, it does this again on the new main, without testing a commit twice.
// What came of the branch is one JSON line on stdout.
//
// It exits with status 0 when the branch landed, 1 when it conflicts with main
// or its checks failed, 2 for a mistake in the command line or a branch that
// cannot be tried and 4 when it could not go on, with the reason last on
// stderr.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
)

const usage = "usage: land-branches [--repo <folder>] <branch>"

const (
	statusLanded    = 0
	statusNotLanded = 1
	statusRefused   = 2
	statusStopped   = 4
)

// command is what the command line asks for.
type command struct {
	repo   string
	branch string
}

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Environ(), os.UserCacheDir, os.Stdout, os.Stderr))
}

// run executes one command line with the environment env, working below the
// folder userCacheDir finds, and returns the exit status. It writes the outcome
// to stdout, and to stderr the warnings and then, last, the error that stopped
// it, if one did.
func run(ctx context.Context, args, env []string, userCacheDir func() (string, error), stdout, stderr io.Writer) int {
	status, err := attempt(ctx, args, env, userCacheDir, stdout, stderr)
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
func attempt(ctx context.Context, args, env []string, userCacheDir func() (string, error), stdout, stderr io.Writer) (int, error) {
	asked, err := parseArgs(args)
	if err != nil {
		return statusRefused, fmt.Errorf("%w\n%s", err, usage)
	}
	cacheDir, err := userCacheDir()
	if err != nil {
		return statusStopped, fmt.Errorf("find the cache folder: %w", err)
	}
	git := gitWith(ctx, withCeiling(ownGitEnv(env), ownFolder(cacheDir)))
	check := scriptTest(ctx, scriptEnv(env))
	got, err := land(git, check, cacheDir, asked.repo, asked.branch, stderr)
	if err != nil {
		return errorStatus(err), err
	}
	if err := json.NewEncoder(stdout).Encode(got); err != nil {
		return statusStopped, fmt.Errorf("write that %s %s: %w", got.Branch, got.Outcome, err)
	}
	return exitStatus(got), nil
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
