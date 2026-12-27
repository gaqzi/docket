package main

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// layPart lays one part of the output out: the heading, then the lines, the
// column names first. The first numberColumns columns are aligned to the right
// and the others to the left, the last one unpadded.
func layPart(heading string, lines [][]string, numberColumns int) string {
	widths := make([]int, len(lines[0]))
	for _, line := range lines {
		for i, cell := range line {
			widths[i] = max(widths[i], utf8.RuneCountInString(cell))
		}
	}
	last := len(widths) - 1
	var b strings.Builder
	b.WriteString(heading + "\n")
	for _, line := range lines {
		for i, cell := range line[:last] {
			width := widths[i]
			if i >= numberColumns {
				width = -width
			}
			fmt.Fprintf(&b, "%*s  ", width, cell)
		}
		b.WriteString(line[last] + "\n")
	}
	return b.String()
}
