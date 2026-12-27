// Command sniff shows how much each folder of the git repo holding the current
// directory holds and how often it changes, to find places to look at. It reads
// git and the working tree and writes nothing.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const usage = "usage: sniff [tree] [path]"

const help = usage + `

Shows how much each folder of this git repo holds and how often it changes.
The results are places to look, not problems.

With a mode of tree, or none, it lists the folders at every depth, each followed
by those below it, the most code first. With a path, read from the current
directory, it lists that file, or that folder with the files below it. Write a
path spelled like a mode as ./tree.

Files are those git tracks and the working tree holds, without symlinks, binary
files and lockfiles. The columns:

  code     lines of the files that are neither tests nor docs
  tests    lines of the files under test, tests, e2e, testdata or testsetup, or
           named *_test.go, *.test.* or *.spec.*
  docs     lines of the other files named *.md
  files    how many files it holds
  commits  commits reachable from HEAD, without merges, that touched a file it
           holds now; renames are not followed
  path     from the repo's root
  largest  the code file below it with the most lines, and those lines
`

// usageError is a mistake in the command line, which exits with status 2.
type usageError struct{ msg string }

func (e usageError) Error() string { return e.msg }

// command is what the command line asks for.
type command struct {
	help bool
	// paths holds the named path, and is empty when none is named.
	paths []string
}

func main() {
	dir, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(os.Stderr, "sniff: find the current directory:", err)
		os.Exit(1)
	}
	err = run(os.Args[1:], dir, gitIn(context.Background()), os.Stdout, os.Stderr)
	if err != nil {
		fmt.Fprintln(os.Stderr, "sniff:", err)
	}
	os.Exit(exitStatus(err))
}

// exitStatus is the status sniff exits with: 0 without an error, 2 for a
// mistake in the command line and 1 for any other error.
func exitStatus(err error) int {
	if err == nil {
		return 0
	}
	if _, ok := errors.AsType[usageError](err); ok {
		return 2
	}
	return 1
}

// run executes one command line for a caller in dir, writing the tree to stdout
// and the help to stderr. It returns a usageError for a mistake in the command
// line and any other error when the path is refused, git or reading a file
// fails, or the output cannot be written.
func run(args []string, dir string, git gitFunc, stdout, stderr io.Writer) error {
	asked, err := parseArgs(args)
	if err != nil {
		return err
	}
	if asked.help {
		return writeHelp(stderr)
	}
	root, err := repoRoot(git, dir)
	if err != nil {
		return err
	}
	named, err := namedPath(root, dir, asked.paths)
	if err != nil {
		return err
	}
	files, err := readFiles(git, root)
	if err != nil {
		return err
	}
	if err := checkHolds(files, named, asked.paths); err != nil {
		return err
	}
	commits, err := readCommits(git, root)
	if err != nil {
		return err
	}
	return writeTree(stdout, tree(files, commits, named))
}

// parseArgs reads the command line. An argument starting with "-", other than
// "-" itself, is a flag wherever it stands.
func parseArgs(args []string) (command, error) {
	var asked command
	var words []string
	for _, arg := range args {
		switch {
		case arg == "-h" || arg == "-help" || arg == "--help":
			asked.help = true
		case arg != "-" && strings.HasPrefix(arg, "-"):
			return command{}, usageError{msg: "unknown flag " + quote(arg) + "\n" + usage}
		default:
			words = append(words, arg)
		}
	}
	if len(words) > 0 && words[0] == "tree" {
		words = words[1:]
	}
	if len(words) > 1 {
		return command{}, usageError{msg: "too many paths: " + quoteAll(words) + "\n" + usage}
	}
	asked.paths = slices.Clone(words)
	return asked, nil
}

func writeHelp(w io.Writer) error {
	if _, err := io.WriteString(w, help); err != nil {
		return fmt.Errorf("write the help: %w", err)
	}
	return nil
}

// quote returns s quoted when it is not valid UTF-8 or holds a control
// character or a line or paragraph separator, so that it cannot forge a line or
// drive the terminal, and s unchanged otherwise.
func quote(s string) string {
	if !utf8.ValidString(s) {
		return strconv.Quote(s)
	}
	for _, c := range s {
		if unicode.IsControl(c) || unicode.In(c, unicode.Zl, unicode.Zp) {
			return strconv.Quote(s)
		}
	}
	return s
}

func quoteAll(names []string) string {
	quoted := make([]string, len(names))
	for i, name := range names {
		quoted[i] = quote(name)
	}
	return strings.Join(quoted, " ")
}
