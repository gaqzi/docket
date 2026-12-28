package report

import (
	"fmt"
	"slices"
	"strings"
)

// The names of what docket keeps in a report's folder beside its attachments.
const (
	// PageFile holds the saved page.
	PageFile = "page.json"
	// SeqFile holds the seq of the line that filed the report.
	SeqFile = "seq"
)

// logFile is the name of the log, which no attachment may have.
const logFile = "log.jsonl"

const (
	maxAttachments = 20
	maxNameBytes   = 200
)

// NameViolation says why a report that holds attachments of the names in held
// cannot take one of the name too, and "" when it can.
func NameViolation(name string, held []string) string {
	switch {
	case slices.Contains([]string{"", ".", "..", "/", logFile, PageFile, SeqFile}, name) || slices.Contains(held, name):
		return fmt.Sprintf("attachment names must differ and none may be %s, %s or %s", logFile, PageFile, SeqFile)
	case len(name) > maxNameBytes:
		return fmt.Sprintf("an attachment name is at most %d bytes", maxNameBytes)
	case len(held) >= maxAttachments:
		return fmt.Sprintf("a report holds at most %d attachments", maxAttachments)
	}
	return ""
}

// Violation says why a report of the text and the attachments of the names
// cannot be filed, and "" when it can.
func Violation(text string, names []string) string {
	if strings.TrimSpace(text) == "" && len(names) == 0 {
		return "a report needs text or a file"
	}
	return ""
}
