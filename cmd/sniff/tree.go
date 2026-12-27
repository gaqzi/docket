package main

import (
	"cmp"
	"fmt"
	"io"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// row is one line of the tree: a folder, or a file when isFile is set.
type row struct {
	path    string
	code    int
	tests   int
	docs    int
	files   int
	commits int
	// largest is the code file with the most lines below a folder, and zero
	// for a file and a folder holding no code.
	largest file
	isFile  bool
}

// tree returns the rows of the named file or folder: its own row and then the
// files and folders below it, each folder followed by what it holds. With no
// name it returns the total and the folders only.
func tree(files []file, commits [][]string, named string) []row {
	top := cmp.Or(named, ".")
	rows := sumFiles(files, top)
	countCommits(rows, commits, top)
	children := map[string][]*row{}
	for name, r := range rows {
		if name != top && (named != "" || !r.isFile) {
			children[path.Dir(name)] = append(children[path.Dir(name)], r)
		}
	}
	ordered := appendBranch(nil, rows[top], children)
	if named == "" {
		ordered[0].path = "total"
	}
	return ordered
}

// below reports whether name is the folder or file top, or is under it.
func below(top, name string) bool {
	return top == "." || name == top || strings.HasPrefix(name, top+"/")
}

// chain is name and each folder holding it, up to top.
func chain(name, top string) []string {
	names := []string{name}
	for name != top {
		name = path.Dir(name)
		names = append(names, name)
	}
	return names
}

// sumFiles returns, by path, the rows of the files below top and of the folders
// holding them up to top.
func sumFiles(files []file, top string) map[string]*row {
	rows := map[string]*row{top: {path: top}}
	for _, f := range files {
		if !below(top, f.path) {
			continue
		}
		names := chain(f.path, top)
		own := &row{path: f.path, isFile: true}
		own.addLines(f)
		rows[f.path] = own
		for _, folder := range names[1:] {
			if rows[folder] == nil {
				rows[folder] = &row{path: folder}
			}
			rows[folder].addLines(f)
			rows[folder].addFile(f)
		}
	}
	return rows
}

func (r *row) addLines(f file) {
	switch kindOf(f.path) {
	case kindTest:
		r.tests += f.lines
	case kindDocs:
		r.docs += f.lines
	case kindCode:
		r.code += f.lines
	}
}

// addFile counts f among the files of the folder r.
func (r *row) addFile(f file) {
	r.files++
	if kindOf(f.path) != kindCode {
		return
	}
	if r.largest.path == "" || cmp.Or(cmp.Compare(f.lines, r.largest.lines), strings.Compare(r.largest.path, f.path)) > 0 {
		r.largest = f
	}
}

// countCommits adds each commit once to every row holding a counted file it
// touched.
func countCommits(rows map[string]*row, commits [][]string, top string) {
	for _, commit := range commits {
		touched := map[string]bool{}
		for _, name := range commit {
			if r := rows[name]; r == nil || !r.isFile {
				continue
			}
			for _, held := range chain(name, top) {
				touched[held] = true
			}
		}
		for name := range touched {
			rows[name].commits++
		}
	}
}

// appendBranch appends r and what is below it, rows beside each other ordered
// by code lines, largest first, then by path.
func appendBranch(ordered []row, r *row, children map[string][]*row) []row {
	ordered = append(ordered, *r)
	beside := children[r.path]
	slices.SortFunc(beside, func(a, b *row) int {
		return cmp.Or(cmp.Compare(b.code, a.code), strings.Compare(a.path, b.path))
	})
	for _, child := range beside {
		ordered = appendBranch(ordered, child, children)
	}
	return ordered
}

// cells are the columns of a row as printed.
func cells(r row) []string {
	files, largest := strconv.Itoa(r.files), "-"
	if r.isFile {
		files = "-"
	}
	if r.largest.path != "" {
		largest = quote(r.largest.path) + " " + strconv.Itoa(r.largest.lines)
	}
	return []string{
		strconv.Itoa(r.code), strconv.Itoa(r.tests), strconv.Itoa(r.docs),
		files, strconv.Itoa(r.commits), quote(r.path), largest,
	}
}

// layTree lays the rows out under the heading and the column names, numbers
// aligned to the right and paths to the left.
func layTree(rows []row) string {
	lines := [][]string{{"code", "tests", "docs", "files", "commits", "path", "largest"}}
	for _, r := range rows {
		lines = append(lines, cells(r))
	}
	widths := make([]int, len(lines[0]))
	for _, line := range lines {
		for i, cell := range line {
			widths[i] = max(widths[i], utf8.RuneCountInString(cell))
		}
	}
	const pathColumn, largestColumn = 5, 6
	var b strings.Builder
	b.WriteString("TREE\n")
	for _, line := range lines {
		for i, cell := range line[:largestColumn] {
			width := widths[i]
			if i == pathColumn {
				width = -width
			}
			fmt.Fprintf(&b, "%*s  ", width, cell)
		}
		b.WriteString(line[largestColumn] + "\n")
	}
	return b.String()
}

func writeTree(w io.Writer, rows []row) error {
	if _, err := io.WriteString(w, layTree(rows)); err != nil {
		return fmt.Errorf("write the tree: %w", err)
	}
	return nil
}
