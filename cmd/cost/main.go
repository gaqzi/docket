// Command cost prints what each closed bead of the current project took in time
// and tokens, one JSON line a bead, read from Claude Code's transcripts. It
// reads bd, git and the transcripts and writes nothing.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"docket/internal/clock"
	"docket/internal/cost"
)

const usage = "usage: cost [ID...] [--since WHEN]"

// usageError is a mistake in the command line, which exits with status 2.
type usageError struct{ msg string }

func (e usageError) Error() string { return e.msg + "\n" + usage }

func main() {
	err := runHere(context.Background(), os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "cost:", err)
	}
	os.Exit(exitStatus(err))
}

// exitStatus is the status cost exits with: 0 without an error, 2 for a mistake
// in the command line and 1 for any other error.
func exitStatus(err error) int {
	if err == nil {
		return 0
	}
	if _, ok := errors.AsType[usageError](err); ok {
		return 2
	}
	return 1
}

// runHere runs one command line for the project of the current directory.
func runHere(ctx context.Context, args []string) error {
	asked, err := parseArgs(args, clock.System{}.Now())
	if err != nil {
		return err
	}
	projects, err := projectsDir(os.Getenv("CLAUDE_CONFIG_DIR"))
	if err != nil {
		return err
	}
	root, err := mainCheckout(ctx)
	if err != nil {
		return err
	}
	beads, err := listBeads(ctx, root)
	if err != nil {
		return err
	}
	picked, missing := pickBeads(beads, asked)
	found, err := cost.Find(projects, root, beads)
	if err != nil {
		return fmt.Errorf("find the transcripts of %s: %w", root, err)
	}
	return errors.Join(missing, writeLines(os.Stdout, os.Stderr, found, picked))
}

// projectsDir is the folder of Claude Code's transcripts: projects in
// configDir, or in ~/.claude when that is empty.
func projectsDir(configDir string) (string, error) {
	if configDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("find Claude Code's folder: %w", err)
		}
		configDir = filepath.Join(home, ".claude")
	}
	return filepath.Join(configDir, "projects"), nil
}
