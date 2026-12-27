package main

import (
	"cmp"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
)

// hotspot is a code file with commits.
type hotspot struct {
	path    string
	lines   int
	commits int
}

// hotspots returns the code files at or below the named path that have commits,
// the most commits first, then the most lines, then by path. With no name it
// returns those of the whole repo.
func hotspots(files []file, commits [][]string, named string) []hotspot {
	top := cmp.Or(named, ".")
	rows := sumFiles(files, top)
	countCommits(rows, commits, top)
	var spots []hotspot
	for name, r := range rows {
		if r.isFile && kindOf(name) == kindCode && r.commits > 0 {
			spots = append(spots, hotspot{path: name, lines: r.code, commits: r.commits})
		}
	}
	slices.SortFunc(spots, func(a, b hotspot) int {
		return cmp.Or(cmp.Compare(b.commits, a.commits), cmp.Compare(b.lines, a.lines), strings.Compare(a.path, b.path))
	})
	return spots
}

// layHot lays the hotspots out under the heading and the column names, and says
// "none" under the heading when there are none.
func layHot(spots []hotspot) string {
	const heading = "HOTSPOTS"
	if len(spots) == 0 {
		return heading + "\nnone\n"
	}
	lines := [][]string{{"commits", "lines", "path"}}
	for _, s := range spots {
		lines = append(lines, []string{strconv.Itoa(s.commits), strconv.Itoa(s.lines), quote(s.path)})
	}
	const numberColumns = 2
	return layPart(heading, lines, numberColumns)
}

func writeHot(w io.Writer, spots []hotspot) error {
	if _, err := io.WriteString(w, layHot(spots)); err != nil {
		return fmt.Errorf("write the hotspots: %w", err)
	}
	return nil
}
