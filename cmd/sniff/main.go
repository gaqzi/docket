// Command sniff shows how much each folder of the git repo holding the current
// directory holds and how often it changes, and which code files change most, to
// find places to look at. It reads git and the working tree and writes nothing.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const usage = "usage: sniff [tree|hot] [path]"

const help = usage + `

Shows how much each folder of this git repo holds and how often it changes.
The results are places to look, not problems.

With no mode it prints the tree and then the hotspots; a mode of tree or hot
prints only that one. With a path, read from the current directory, each covers
that file or folder. Write a path spelled like a mode as ./tree or ./hot.

The tree lists the folders at every depth, each followed by those below it, the
most code first. With a path, it lists that file, or that folder with the files
below it.

The hotspots are places to look: the code files, neither tests nor docs, that
have commits, ranked by commits, then lines. With no mode it lists the first 10;
hot lists them all. Their lines column counts the lines the file holds now.

Files are those git tracks and the working tree holds, without symlinks, binary
files and lockfiles. The columns of the tree:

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

// plainHotspots is how many hotspots are listed when no mode is given.
const plainHotspots = 10

// command is what the command line asks for.
type command struct {
	help bool
	// mode is "tree" or "hot", and empty when none is given.
	mode string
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

// run executes one command line for a caller in dir, writing the results to
// stdout and the help to stderr. It returns a usageError for a mistake in the
// command line and any other error when the path is refused, git or reading a
// file fails, or the output cannot be written.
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
	return writeResults(stdout, asked.mode, files, commits, named)
}

// writeResults writes the parts the mode asks for: with none, the tree and the
// first hotspots.
func writeResults(w io.Writer, mode string, files []file, commits [][]string, named string) error {
	writeTreePart := func(w io.Writer) error {
		return writeTree(w, tree(files, commits, named))
	}
	writeHotPart := func(limit int) func(io.Writer) error {
		return func(w io.Writer) error {
			spots := hotspots(files, commits, named)
			return writeHot(w, spots[:min(len(spots), limit)])
		}
	}
	switch mode {
	case "tree":
		return writeParts(w, writeTreePart)
	case "hot":
		return writeParts(w, writeHotPart(math.MaxInt))
	}
	return writeParts(w, writeTreePart, writeHotPart(plainHotspots))
}

// writeParts writes the parts in turn, with a blank line between two.
func writeParts(w io.Writer, parts ...func(io.Writer) error) error {
	for i, writePart := range parts {
		if i > 0 {
			if _, err := io.WriteString(w, "\n"); err != nil {
				return fmt.Errorf("write the line between two parts: %w", err)
			}
		}
		if err := writePart(w); err != nil {
			return err
		}
	}
	return nil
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
	if len(words) > 0 && (words[0] == "tree" || words[0] == "hot") {
		asked.mode, words = words[0], words[1:]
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
