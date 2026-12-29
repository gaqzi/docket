package project

import (
	"fmt"
	"slices"
	"strings"
)

// SortedPrefixes lists the distinct prefixes of the projects, sorted; never nil.
func SortedPrefixes(byProject map[string]string) []string {
	out := []string{}
	for _, p := range byProject {
		out = append(out, p)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// PrefixOf returns the known prefix the id is made of: the prefix, "-", then
// letters and digits, then any number of "." and digits.
func PrefixOf(id string, prefixes []string) (string, bool) {
	for _, p := range prefixes {
		if rest, ok := strings.CutPrefix(id, p+"-"); ok && isIDTail(rest) {
			return p, true
		}
	}
	return "", false
}

func isIDTail(s string) bool {
	head, dotted, _ := strings.Cut(s, ".")
	if head == "" || strings.Trim(head, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789") != "" {
		return false
	}
	if dotted == "" {
		return !strings.Contains(s, ".")
	}
	for part := range strings.SplitSeq(dotted, ".") {
		if part == "" || strings.Trim(part, "0123456789") != "" {
			return false
		}
	}
	return true
}

// ForPrefix picks the project that reads an id of the prefix: the asked
// project when it uses the prefix, else the first by path.
func ForPrefix(prefix, asked string, byProject map[string]string) (string, bool) {
	if byProject[asked] == prefix && asked != "" {
		return asked, true
	}
	found := ""
	for project, p := range byProject {
		if p == prefix && (found == "" || project < found) {
			found = project
		}
	}
	return found, found != ""
}

// unknownPrefix is the part of the id before its last "-", which is its prefix
// whether or not a project is known to use it.
func unknownPrefix(id string) string {
	if i := strings.LastIndex(id, "-"); i >= 0 {
		return id[:i]
	}
	return id
}

// Refusal says why no project's bd is run for a bead. NotYet says that docket
// may yet learn whose it is, so that the same asked again can fare otherwise.
type Refusal struct {
	Text   string
	NotYet bool
}

// PrefixPending says that docket may yet learn the project's prefix: a lookup
// runs, or the first units scan has not ended, which scanned false says.
func (l Lookups) PrefixPending(scanned bool) bool {
	return len(l.Running) > 0 || !scanned
}

// Owner picks the project whose beads the bead id is one of, for a change to
// it: the asked one when its prefix fits the id, or, with none asked, the
// first by path that uses the id's prefix. When there is none, it refuses: not
// yet while a lookup that could still supply one is running, or, with no
// project named or one docket has not seen, while scanned is false, which says
// that the first units scan has not ended, and for good otherwise.
func (l Lookups) Owner(id, asked string, scanned bool) (project string, refused *Refusal) {
	notYet := &Refusal{Text: fmt.Sprintf("docket does not know the beads of %s yet", unknownPrefix(id)), NotYet: true}
	if asked == "" {
		if prefix, ok := PrefixOf(id, SortedPrefixes(l.Prefixes)); ok {
			first, _ := ForPrefix(prefix, "", l.Prefixes)
			return first, nil
		}
		if l.PrefixPending(scanned) {
			return "", notYet
		}
		return "", &Refusal{Text: "docket does not know the beads of " + unknownPrefix(id)}
	}
	if prefix, ok := l.Prefixes[asked]; ok {
		if _, fits := PrefixOf(id, []string{prefix}); fits {
			return asked, nil
		}
	}
	if l.Running[asked] > 0 || (!l.Seen[asked] && !scanned) {
		return "", notYet
	}
	return "", &Refusal{Text: fmt.Sprintf("docket cannot confirm that %s is a bead of %s", id, asked)}
}

// SplitByPrefix splits items into those whose bead id, as id gives it, is of the
// prefix and the others.
func SplitByPrefix[T any](items []T, prefix string, id func(T) string) (own, others []T) {
	for _, item := range items {
		if _, ok := PrefixOf(id(item), []string{prefix}); ok {
			own = append(own, item)
		} else {
			others = append(others, item)
		}
	}
	return own, others
}
