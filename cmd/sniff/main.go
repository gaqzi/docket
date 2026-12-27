// Command sniff shows how much each folder of the git repo holding the current
// directory holds and how often it changes, which code files change most, and
// which files and folders change together, and lists the commits two of them
// share, to find places to look at. It counts every commit, or with --since
// those from a day on. It reads git and the working tree and writes nothing.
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
	"time"
	"unicode"
	"unicode/utf8"

	"docket/internal/clock"
)

const usage = "usage: sniff [tree|hot|pairs] [path] [--since WHEN]\n       sniff commits A B [--since WHEN]"

const help = usage + `

Shows how much each folder of this git repo holds and how often it changes.
The results are places to look, not problems.

With no mode it prints the tree, the hotspots and then the pairs; a mode of
tree, hot or pairs prints only that one. With a path, read from the current
directory, each covers that file or folder. Write a path spelled like a mode as
./tree, ./hot, ./pairs or ./commits.

The commits mode, sniff commits A B, lists the commits that two files or folders
share, to show why they change together: the date, the short hash and the
subject of each, the newest first. A commit is shared when it touched both, a
folder meaning the code files directly in it, however few such commits there
are. A commit touching too many files for the pairs is left out here too, and a
test or docs file is refused.

With --since WHEN, before or after the other words, every mode and the plain run
count only the commits whose committer date is midnight UTC of the first day or
later. WHEN is that day, as a date such as 2026-12-20, or a number of days
before today's UTC day, such as 14d. The files and their lines are still the
present ones.

The tree lists the folders at every depth, each followed by those below it, the
most code first. With a path, it lists that file, or that folder with the files
below it.

The hotspots are places to look: the code files, neither tests nor docs, that
have commits, ranked by commits, then lines. With no mode it lists the first 10;
hot lists them all. Their lines column counts the lines the file holds now.

The pairs are the code files, and the folders, that change in the same commits.
A folder is touched by a commit that touched a code file directly in it, and the
repo's root is the folder ".". A pair is listed from %d shared commits and %d%%,
the percentage being the shared commits of the average of both sides' commits.
A commit touching more than %d code files is left out. With a path, a pair is
listed when either side is at or below it. With no mode it lists the first 10 of
each list; pairs lists them all.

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

// plainHotspots and plainPairs are how many hotspots, and pairs of each list,
// are listed when no mode is given.
const (
	plainHotspots = 10
	plainPairs    = 10
)

// command is what the command line asks for.
type command struct {
	help bool
	// mode is "tree", "hot", "pairs" or "commits", and empty when none is given.
	mode string
	// paths holds the named paths: two in the commits mode, and at most one
	// otherwise.
	paths []string
	// since is the instant before which commits are left out, and zero when
	// --since is not given.
	since time.Time
}

func main() {
	dir, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(os.Stderr, "sniff: find the current directory:", err)
		os.Exit(1)
	}
	err = run(os.Args[1:], dir, clock.System{}.Now(), gitIn(context.Background()), os.Stdout, os.Stderr)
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

// run executes one command line for a caller in dir at now, writing the results
// to stdout and the help to stderr. It returns a usageError for a mistake in the
// command line and any other error when the path is refused, git or reading a
// file fails, or the output cannot be written.
func run(args []string, dir string, now time.Time, git gitFunc, stdout, stderr io.Writer) error {
	asked, err := parseArgs(args, now)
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
	if asked.mode == "commits" {
		return writeShared(stdout, git, root, dir, asked.paths, asked.since)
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
	return writeResults(stdout, asked.mode, files, touchedNames(commitsSince(commits, asked.since)), named)
}

// writeResults writes the parts the mode asks for: with none, the tree, the
// first hotspots and the first pairs.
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
	writePairPart := func(heading string, find func([]file, [][]string, string) []pair, limit int) func(io.Writer) error {
		return func(w io.Writer) error {
			pairs := find(files, commits, named)
			return writePairs(w, heading, pairs[:min(len(pairs), limit)])
		}
	}
	pairParts := func(limit int) []func(io.Writer) error {
		return []func(io.Writer) error{
			writePairPart("FILE PAIRS", filePairs, limit),
			writePairPart("FOLDER PAIRS", folderPairs, limit),
		}
	}
	switch mode {
	case "tree":
		return writeParts(w, writeTreePart)
	case "hot":
		return writeParts(w, writeHotPart(math.MaxInt))
	case "pairs":
		return writeParts(w, pairParts(math.MaxInt)...)
	}
	plain := []func(io.Writer) error{writeTreePart, writeHotPart(plainHotspots)}
	return writeParts(w, append(plain, pairParts(plainPairs)...)...)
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

// parseArgs reads the command line, counting a number of days back from now.
// An argument starting with "-", other than "-" itself, is a flag wherever it
// stands, unless it is the value of --since, which is the argument after it.
func parseArgs(args []string, now time.Time) (command, error) {
	var asked command
	var words []string
	sinceGiven := false
	for len(args) > 0 {
		arg := args[0]
		args = args[1:]
		switch {
		case arg == "-h" || arg == "-help" || arg == "--help":
			asked.help = true
		case arg == "--since":
			if sinceGiven {
				return command{}, usageError{msg: "--since given twice\n" + usage}
			}
			if len(args) == 0 {
				return command{}, usageError{msg: "--since needs a value\n" + usage}
			}
			since, err := readSince(args[0], now)
			if err != nil {
				return command{}, err
			}
			asked.since, sinceGiven = since, true
			args = args[1:]
		case arg != "-" && strings.HasPrefix(arg, "-"):
			return command{}, usageError{msg: "unknown flag " + quote(arg) + "\n" + usage}
		default:
			words = append(words, arg)
		}
	}
	if len(words) > 0 && slices.Contains([]string{"tree", "hot", "pairs", "commits"}, words[0]) {
		asked.mode, words = words[0], words[1:]
	}
	if err := checkPaths(asked.mode, words); err != nil {
		return command{}, err
	}
	asked.paths = slices.Clone(words)
	return asked, nil
}

// checkPaths returns a usageError unless the mode takes that many paths, and
// in the commits mode when both are typed alike.
func checkPaths(mode string, paths []string) error {
	if mode == "commits" && len(paths) != 2 {
		return usageError{msg: "commits takes two paths\n" + usage}
	}
	if mode == "commits" && paths[0] == paths[1] {
		return usageError{msg: "the same path twice: " + quoteAll(paths) + "\n" + usage}
	}
	if mode != "commits" && len(paths) > 1 {
		return usageError{msg: "too many paths: " + quoteAll(paths) + "\n" + usage}
	}
	return nil
}

func writeHelp(w io.Writer) error {
	if _, err := fmt.Fprintf(w, help, minSharedCommits, minSharedPercent, maxCommitFiles); err != nil {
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
