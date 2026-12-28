package errout

import (
	"strconv"
	"strings"
	"unicode"
)

// OneLine writes each control character or line separator of s as a Go escape, so a path
// stays on one line; every other character is unchanged, and each byte that is not UTF-8
// becomes U+FFFD.
func OneLine(s string) string {
	var b strings.Builder
	for _, r := range s {
		if BreaksLine(r) {
			q := strconv.QuoteRune(r)
			b.WriteString(q[1 : len(q)-1])
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// BreaksLine reports whether c is a control character or a Unicode line or
// paragraph separator, either of which can break a one-line value.
func BreaksLine(c rune) bool {
	return unicode.IsControl(c) || unicode.In(c, unicode.Zl, unicode.Zp)
}
