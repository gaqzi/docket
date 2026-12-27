package main

import (
	"cmp"
	"fmt"
	"io"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
)

// The cutoffs of the pairs: a pair is listed from minSharedCommits shared
// commits and minSharedPercent, and a commit touching more than
// maxCommitFiles code files links nothing.
const (
	minSharedCommits = 5
	minSharedPercent = 30
	maxCommitFiles   = 30
)

// pair is two files or two folders changed by the same commits, a before b.
type pair struct {
	a, b   string
	shared int
	// percent is the shared commits of the average of both sides' commits,
	// rounded to the nearest whole number.
	percent int
}

// sides names a pair.
type sides struct{ a, b string }

// tally is what the commits say of a pair: how many touched both sides, and
// how many touched each, added up.
type tally struct {
	sides

	shared int
	total  int
}

// filePairs returns the pairs of code files with a side at or below the named
// path, ranked. With no name it returns those of the whole repo.
func filePairs(files []file, commits [][]string, named string) []pair {
	return rankPairs(tallyPairs(codeChanges(files, commits)), named)
}

// folderPairs is filePairs for the folders holding the code files a commit
// touched directly, the repo's root being ".".
func folderPairs(files []file, commits [][]string, named string) []pair {
	changes := codeChanges(files, commits)
	for i, touched := range changes {
		changes[i] = foldersOf(touched)
	}
	return rankPairs(tallyPairs(changes), named)
}

// codeChanges returns, for each commit that links something, the code files of
// files it touched, in alphabetical order.
func codeChanges(files []file, commits [][]string) [][]string {
	code := codeFiles(files)
	var changes [][]string
	for _, commit := range commits {
		if linked := linkedFiles(code, commit); len(linked) > 0 {
			changes = append(changes, linked)
		}
	}
	return changes
}

// codeFiles returns the names of the code files among files.
func codeFiles(files []file) map[string]bool {
	code := map[string]bool{}
	for _, f := range files {
		if kindOf(f.path) == kindCode {
			code[f.path] = true
		}
	}
	return code
}

// linkedFiles returns the code files a commit links, in alphabetical order:
// those among the names it touched, and none when they are more than
// maxCommitFiles.
func linkedFiles(code map[string]bool, names []string) []string {
	touched := map[string]bool{}
	for _, name := range names {
		if code[name] {
			touched[name] = true
		}
	}
	if len(touched) > maxCommitFiles {
		return nil
	}
	return slices.Sorted(maps.Keys(touched))
}

// foldersOf returns the folders holding the names, each once, in alphabetical
// order.
func foldersOf(names []string) []string {
	folders := map[string]bool{}
	for _, name := range names {
		folders[path.Dir(name)] = true
	}
	return slices.Sorted(maps.Keys(folders))
}

// tallyPairs returns the pairs within the cutoffs of the names each change
// touched, which are in alphabetical order.
func tallyPairs(changes [][]string) []tally {
	commits := map[string]int{}
	shared := map[sides]int{}
	for _, touched := range changes {
		for i, a := range touched {
			commits[a]++
			for _, b := range touched[i+1:] {
				shared[sides{a: a, b: b}]++
			}
		}
	}
	var tallies []tally
	for s, n := range shared {
		total := commits[s.a] + commits[s.b]
		if n >= minSharedCommits && 200*n >= minSharedPercent*total {
			tallies = append(tallies, tally{sides: s, shared: n, total: total})
		}
	}
	return tallies
}

// rankPairs returns the pairs with a side at or below the named path, the
// highest percentage first, then the most shared commits, then by path.
func rankPairs(tallies []tally, named string) []pair {
	slices.SortFunc(tallies, func(x, y tally) int {
		return cmp.Or(
			// x.shared/x.total against y.shared/y.total, without rounding.
			cmp.Compare(y.shared*x.total, x.shared*y.total),
			cmp.Compare(y.shared, x.shared),
			strings.Compare(x.a, y.a),
			strings.Compare(x.b, y.b),
		)
	})
	top := cmp.Or(named, ".")
	var pairs []pair
	for _, t := range tallies {
		if below(top, t.a) || below(top, t.b) {
			// 200*shared/total, rounded half up.
			percent := (400*t.shared + t.total) / (2 * t.total)
			pairs = append(pairs, pair{a: t.a, b: t.b, shared: t.shared, percent: percent})
		}
	}
	return pairs
}

// layPairs lays the pairs out under the heading and the column names, and says
// "none" under the heading when there are none.
func layPairs(heading string, pairs []pair) string {
	if len(pairs) == 0 {
		return heading + "\nnone\n"
	}
	lines := [][]string{{"shared", "percent", "a", "b"}}
	for _, p := range pairs {
		lines = append(lines, []string{strconv.Itoa(p.shared), strconv.Itoa(p.percent) + "%", quote(p.a), quote(p.b)})
	}
	const numberColumns = 2
	return layPart(heading, lines, numberColumns)
}

func writePairs(w io.Writer, heading string, pairs []pair) error {
	if _, err := io.WriteString(w, layPairs(heading, pairs)); err != nil {
		return fmt.Errorf("write the %s: %w", strings.ToLower(heading), err)
	}
	return nil
}
