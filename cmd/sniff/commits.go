package main

import (
	"cmp"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"
)

// commitFormat is what starts each commit in the log: the committer's unix
// time, the full hash, the short hash and the subject.
const commitFormat = "%x00%ct %H %h %s"

// commit is one commit and the names it touched.
type commit struct {
	at      time.Time
	hash    string
	short   string
	subject string
	names   []string
}

// writeShared writes the commits not before since that the two paths, read from
// dir, share.
func writeShared(w io.Writer, git gitFunc, root, dir string, paths []string, since time.Time) error {
	a, b, err := namedSides(root, dir, paths)
	if err != nil {
		return err
	}
	files, err := readFiles(git, root)
	if err != nil {
		return err
	}
	for i, named := range []string{a, b} {
		if err := checkSide(files, named, paths[i]); err != nil {
			return err
		}
	}
	commits, err := readCommits(git, root)
	if err != nil {
		return err
	}
	if _, err := io.WriteString(w, layCommits(sharedCommits(files, commitsSince(commits, since), a, b))); err != nil {
		return fmt.Errorf("write the commits %s and %s share: %w", quote(a), quote(b), err)
	}
	return nil
}

// namedSides returns the paths from the repo's root of the two typed paths,
// and a usageError when both name the same one.
func namedSides(root, dir string, paths []string) (string, string, error) {
	a, err := namedPath(root, dir, paths[:1])
	if err != nil {
		return "", "", err
	}
	b, err := namedPath(root, dir, paths[1:])
	if err != nil {
		return "", "", err
	}
	if a == b {
		return "", "", usageError{msg: "the same path twice: " + quoteAll(paths) + "\n" + usage}
	}
	return a, b, nil
}

// checkSide refuses a side that holds no counted file, or is a test or docs
// file, which forms no pair.
func checkSide(files []file, named, typed string) error {
	if err := checkHolds(files, named, []string{typed}); err != nil {
		return err
	}
	isNamed := func(f file) bool { return f.path == named }
	if slices.ContainsFunc(files, isNamed) && kindOf(named) != kindCode {
		return fmt.Errorf("%s: only code files form pairs", quote(typed))
	}
	return nil
}

// parseCommits reads the commits of a log in commitFormat, as parseLog splits
// it: each header first, then the names, the first one after a newline.
func parseCommits(log [][]string) ([]commit, error) {
	commits := make([]commit, 0, len(log))
	for _, fields := range log {
		header := strings.SplitN(fields[0], " ", 4)
		if len(header) != 4 {
			return nil, fmt.Errorf("read the commit %s: not a time, two hashes and a subject", quote(fields[0]))
		}
		seconds, err := strconv.ParseInt(header[0], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("read the time of the commit %s: %w", quote(fields[0]), err)
		}
		names := slices.Clone(fields[1:])
		if len(names) > 0 {
			names[0] = strings.TrimPrefix(names[0], "\n")
		}
		commits = append(commits, commit{
			at:      time.Unix(seconds, 0).UTC(),
			hash:    header[1],
			short:   header[2],
			subject: header[3],
			names:   names,
		})
	}
	return commits, nil
}

// touchedNames returns the names each commit touched.
func touchedNames(commits []commit) [][]string {
	names := make([][]string, len(commits))
	for i, c := range commits {
		names[i] = c.names
	}
	return names
}

// sharedCommits returns the commits that link both a and b, each a code file
// or the folder of code files directly in it: the newest first, and those of
// the same instant by hash.
func sharedCommits(files []file, commits []commit, a, b string) []commit {
	code := codeFiles(files)
	var shared []commit
	for _, c := range commits {
		linked := linkedFiles(code, c.names)
		sides := append(foldersOf(linked), linked...)
		if slices.Contains(sides, a) && slices.Contains(sides, b) {
			shared = append(shared, c)
		}
	}
	slices.SortFunc(shared, func(x, y commit) int {
		return cmp.Or(y.at.Compare(x.at), strings.Compare(x.hash, y.hash))
	})
	return shared
}

// layCommits lays out one line for each commit, its UTC day, short hash and
// subject, and says "none" when there are none.
func layCommits(commits []commit) string {
	if len(commits) == 0 {
		return "none\n"
	}
	var b strings.Builder
	for _, c := range commits {
		fmt.Fprintf(&b, "%s  %s  %s\n", c.at.Format(time.DateOnly), c.short, quote(c.subject))
	}
	return b.String()
}
