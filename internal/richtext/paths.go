package richtext

import (
	"regexp"
	"slices"
	"strings"
)

// pathRuns finds each longest stretch of the characters a path is made of.
var pathRuns = regexp.MustCompile(`[A-Za-z0-9_./-]+`)

// Paths gives the path of each file link the page makes of text, in order and
// with repeats, each without its line number; nil when there is none. project is
// the folder an absolute path must lie under, "" for none. It is the rule of
// web/src/Kit/Linkify.elm, and both are tested by web/tests/Kit/PathCases.elm.
func Paths(project, text string) []string {
	var paths []string
	for _, run := range pathRuns.FindAllStringIndex(text, -1) {
		start, end := run[0], run[1]
		// So "see:web/a.go" and the tail of a url are not paths.
		if strings.HasSuffix(text[:start], ":") {
			continue
		}
		if path := strings.TrimRight(text[start:end], "."); isFilePath(project, path) {
			paths = append(paths, path)
		}
	}

	return paths
}

// isFilePath reports whether path has a "/" and no empty part, ends in a name
// with an extension and, when absolute, lies under project.
func isFilePath(project, path string) bool {
	below, absolute := strings.CutPrefix(path, "/")
	if absolute && (project == "" || !strings.HasPrefix(path, project+"/")) {
		return false
	}
	parts := strings.Split(below, "/")
	return len(parts) >= 2 && !slices.Contains(parts, "") && hasExtension(parts[len(parts)-1])
}

// hasExtension reports whether name has a dot with an ASCII letter or digit
// right after the last one.
func hasExtension(name string) bool {
	dot := strings.LastIndexByte(name, '.')
	if dot < 0 || dot == len(name)-1 {
		return false
	}
	first := name[dot+1]

	return first >= 'a' && first <= 'z' || first >= 'A' && first <= 'Z' || first >= '0' && first <= '9'
}

// SearchedTexts gives the texts of a tree that the page searches for paths, in
// order: its runs of text, its inline code and each code block as a whole. The
// label of a link is not searched. web/src/Kit/RichView.elm draws them so.
func SearchedTexts(blocks []Block) []string {
	var texts []string
	for _, b := range blocks {
		switch b := b.(type) {
		case paragraph:
			texts = append(texts, inlineTexts(b.Inlines)...)
		case heading:
			texts = append(texts, inlineTexts(b.Inlines)...)
		case list:
			for _, item := range b.Items {
				texts = append(texts, SearchedTexts(item.Blocks)...)
			}
		case quote:
			texts = append(texts, SearchedTexts(b.Blocks)...)
		case code:
			texts = append(texts, joined(b.Tokens))
		case table:
			texts = append(texts, cellTexts(b.Head)...)
			for _, row := range b.Rows {
				texts = append(texts, cellTexts(row)...)
			}
		}
	}

	return texts
}

func cellTexts(cells [][]Inline) []string {
	var texts []string
	for _, cell := range cells {
		texts = append(texts, inlineTexts(cell)...)
	}

	return texts
}

func inlineTexts(inlines []Inline) []string {
	var texts []string
	for _, in := range inlines {
		switch in := in.(type) {
		case textRun:
			texts = append(texts, in.Text)
		case inlineCode:
			texts = append(texts, in.Text)
		case styled:
			texts = append(texts, inlineTexts(in.Inlines)...)
		}
	}

	return texts
}

func joined(tokens []Token) string {
	var text strings.Builder
	for _, token := range tokens {
		text.WriteString(token.Text)
	}

	return text.String()
}
