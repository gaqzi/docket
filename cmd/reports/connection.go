package main

import (
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"docket/internal/log"
)

// connection is what a report's page.json tells of the page's connection: its
// loads, or that they cannot be read. The zero value is no record.
type connection struct {
	loads      []load
	unreadable bool
}

// load is one start of docket's page. Its times, like every time of a record,
// are milliseconds since 1970 in UTC.
type load struct {
	Page     string `json:"page"`
	AtMillis int64  `json:"at"`
	How      string `json:"how"`
	Served   string `json:"served"`
	Answered *int64 `json:"answered"`

	entries []loadEntry
}

// loadEntry is one thing that happened in a load: kind is hidden, shown, reload
// or failed, run is set for failed and at for the others.
type loadEntry struct {
	kind     string
	atMillis int64
	run      failedRun
}

// failedRun is a stretch of failed checks.
type failedRun struct {
	First    int64  `json:"first"`
	Last     int64  `json:"last"`
	Answered *int64 `json:"answered"`
	Tests    tests  `json:"-"`

	outcomes map[string]outcome
}

type outcome struct {
	Count    int64 `json:"count"`
	Shortest int64 `json:"shortest"`
	Longest  int64 `json:"longest"`
}

type tests struct {
	Made       int64  `json:"made"`
	Offline    int64  `json:"offline"`
	Worker     int64  `json:"worker"`
	Other      int64  `json:"other"`
	OtherFirst *int64 `json:"otherFirst"`
}

// The most loads a record holds, and the most entries a load holds: the page
// never writes more, and a longer listing would bury the other reports.
const (
	maxLoads   = 8
	maxEntries = 20
)

// The fixed words of a record, each with what the listing says for it.
var (
	howWords = map[string]string{
		"navigate": "navigate", "reload": "reload", "back_forward": "back_forward", "other": "other",
	}
	servedWords = map[string]string{
		"docket":             "page from docket, no worker",
		"worker":             "page from docket through its worker",
		"kept-late":          "kept page as docket did not reply in 3 s",
		"kept-network-error": "kept page after a network error",
		"kept-5xx":           "kept page after a status 5xx",
		"kept-other":         "kept page after another failure",
	}
	entryWords = map[string]string{"hidden": "hidden", "shown": "shown", "reload": "Reload pressed"}
	// outcomeKinds is in the order the listing tells them.
	outcomeKinds = []struct{ key, words string }{
		{"timeout", "timeout"},
		{"network-error", "network error"},
		{"5xx", "status 5xx"},
	}
)

// readConnection reads the connection record of the report's page.json. A
// report without a page.json has none, and the record of a page.json that is
// there and cannot be read is unreadable.
func readConnection(folder, id string) connection {
	page, err := os.ReadFile(filepath.Join(folder, id, "page.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return connection{}
	}
	if err != nil {
		return connection{unreadable: true}
	}
	return parseConnection(page)
}

// parseConnection takes the connection record out of a page.json. A record that
// is not in the record's shape all through, or is longer than the page writes,
// is unreadable.
func parseConnection(page []byte) connection {
	// A page stored by an older docket may hold a name twice, half a character
	// or a byte that is not UTF-8, and is read as the server reads it.
	page, err := log.Clean(page)
	if err != nil {
		return connection{unreadable: true}
	}
	var members map[string]jsontext.Value
	if err := json.Unmarshal(page, &members); err != nil {
		return connection{unreadable: true}
	}
	raw, ok := members["connection"]
	if !ok {
		return connection{}
	}
	var rawLoads []jsontext.Value
	if err := json.Unmarshal(raw, &rawLoads); err != nil || len(rawLoads) > maxLoads {
		return connection{unreadable: true}
	}
	loads := make([]load, len(rawLoads))
	for i, rawLoad := range rawLoads {
		if loads[i], ok = parseLoad(rawLoad); !ok {
			return connection{unreadable: true}
		}
	}
	return connection{loads: loads}
}

// decodeShape decodes raw into into when raw is an object of exactly these keys,
// compared by case, with null only as the time of an answer.
func decodeShape(raw jsontext.Value, into any, keys ...string) bool {
	var members map[string]jsontext.Value
	if err := json.Unmarshal(raw, &members); err != nil || len(members) != len(keys) {
		return false
	}
	for _, key := range keys {
		value, ok := members[key]
		if !ok || (string(value) == "null" && key != "answered" && key != "otherFirst") {
			return false
		}
	}
	return json.Unmarshal(raw, into) == nil
}

func parseLoad(raw jsontext.Value) (load, bool) {
	var l struct {
		load

		Entries []jsontext.Value `json:"entries"`
	}
	if !decodeShape(raw, &l, "page", "at", "how", "served", "answered", "entries") {
		return load{}, false
	}
	if howWords[l.How] == "" || servedWords[l.Served] == "" || len(l.Entries) > maxEntries {
		return load{}, false
	}
	for _, rawEntry := range l.Entries {
		e, ok := parseEntry(rawEntry)
		if !ok {
			return load{}, false
		}
		l.entries = append(l.entries, e)
	}
	return l.load, true
}

// parseEntry takes an entry, an object of one member named for its kind.
func parseEntry(raw jsontext.Value) (loadEntry, bool) {
	var members map[string]jsontext.Value
	if err := json.Unmarshal(raw, &members); err != nil || len(members) != 1 {
		return loadEntry{}, false
	}
	kind := slices.Collect(maps.Keys(members))[0]
	value := members[kind]
	if kind == "failed" {
		r, ok := parseRun(value)
		return loadEntry{kind: kind, run: r}, ok
	}
	if entryWords[kind] == "" || string(value) == "null" {
		return loadEntry{}, false
	}
	e := loadEntry{kind: kind}
	return e, json.Unmarshal(value, &e.atMillis) == nil
}

func parseRun(raw jsontext.Value) (failedRun, bool) {
	var r struct {
		failedRun

		Outcomes map[string]jsontext.Value `json:"outcomes"`
		Tests    jsontext.Value            `json:"tests"`
	}
	if !decodeShape(raw, &r, "first", "last", "answered", "outcomes", "tests") {
		return failedRun{}, false
	}
	if !decodeShape(r.Tests, &r.failedRun.Tests, "made", "offline", "worker", "other", "otherFirst") {
		return failedRun{}, false
	}
	r.outcomes = map[string]outcome{}
	for _, kind := range outcomeKinds {
		rawOutcome, happened := r.Outcomes[kind.key]
		if !happened {
			continue
		}
		var o outcome
		if !decodeShape(rawOutcome, &o, "count", "shortest", "longest") {
			return failedRun{}, false
		}
		r.outcomes[kind.key] = o
	}
	// An outcome left over has a name the record does not allow.
	return r.failedRun, len(r.outcomes) == len(r.Outcomes)
}

// hasTrouble reports whether a check of the load failed, Reload was pressed in
// it or its page was a kept one.
func hasTrouble(l load) bool {
	return strings.HasPrefix(l.Served, "kept-") || slices.ContainsFunc(l.entries, func(e loadEntry) bool {
		return e.kind == "failed" || e.kind == "reload"
	})
}

// connectionLines tells the record: each load with trouble and the load right
// after each, in the order they started, or one line when there is none to tell.
func connectionLines(c connection) string {
	switch {
	case c.unreadable:
		return "connection: cannot be read\n"
	case len(c.loads) == 0:
		return "connection: not recorded\n"
	}
	loads := slices.Clone(c.loads)
	slices.SortStableFunc(loads, func(a, b load) int { return cmp.Compare(a.AtMillis, b.AtMillis) })
	var told strings.Builder
	leftOut := 0
	afterTrouble := false
	for _, l := range loads {
		trouble := hasTrouble(l)
		if trouble || afterTrouble {
			writeLoad(&told, l)
		} else {
			leftOut++
		}
		afterTrouble = trouble
	}
	switch {
	case told.Len() == 0 && leftOut == 1:
		return "connection: no failed check in the last page load\n"
	case told.Len() == 0:
		return fmt.Sprintf("connection: no failed check in the last %d page loads\n", leftOut)
	}
	heading := "connection, by the device's clock:\n"
	switch {
	case leftOut == 1:
		heading += "  (1 page load with no trouble left out)\n"
	case leftOut > 1:
		heading += fmt.Sprintf("  (%d page loads with no trouble left out)\n", leftOut)
	}
	return heading + told.String()
}

// writeLoad writes the line of a load and a line for each of its entries.
func writeLoad(b *strings.Builder, l load) {
	answer := "no answer"
	if l.Answered != nil {
		answer = "first answer " + clockTime(*l.Answered)
	}
	fmt.Fprintf(b, "  %s loaded (%s), %s, %s\n", clockTime(l.AtMillis), howWords[l.How], servedWords[l.Served], answer)
	for _, e := range l.entries {
		if e.kind == "failed" {
			fmt.Fprintf(b, "  %s\n", runLine(e.run, l.Served))
			continue
		}
		fmt.Fprintf(b, "  %s %s\n", clockTime(e.atMillis), entryWords[e.kind])
	}
}

// runLine tells a run of a load whose page was served as served.
func runLine(r failedRun, served string) string {
	var outcomes []string
	for _, kind := range outcomeKinds {
		if o, happened := r.outcomes[kind.key]; happened {
			outcomes = append(outcomes, fmt.Sprintf("%d %s (%d-%d ms)", o.Count, kind.words, o.Shortest, o.Longest))
		}
	}
	line := fmt.Sprintf("%s checks failed until %s: %s", clockTime(r.First), clockTime(r.Last), strings.Join(outcomes, ", "))
	if r.Tests.Made != 0 {
		line += "; " + testsPart(r.Tests, served)
	}
	if r.Answered != nil {
		return line + "; then answered " + clockTime(*r.Answered)
	}
	return line + "; then no answer"
}

// testsPart tells the tests of a run of a load whose page was served as served.
func testsPart(t tests, served string) string {
	noun := "tests"
	if t.Made == 1 {
		noun = "test"
	}
	worker := fmt.Sprintf("worker answered %d", t.Worker)
	if served == "docket" {
		worker = "no worker"
	}
	part := fmt.Sprintf("%d %s: no network %d, %s, other route answered %d", t.Made, noun, t.Offline, worker, t.Other)
	if t.OtherFirst != nil {
		part += " (first " + clockTime(*t.OtherFirst) + ")"
	}
	return part
}

// clockTime writes a time of a record as UTC to the second.
func clockTime(milliseconds int64) string {
	return time.UnixMilli(milliseconds).UTC().Format(time.RFC3339)
}
