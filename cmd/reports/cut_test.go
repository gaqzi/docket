// A log or a page.json from before can hold a character cut in two, and the
// listing shows its report all the same.

package main

import (
	"bytes"
	"io"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// The older line holds the saved page, a name twice and half a character.
func TestRun_lists_an_older_log_with_characters_cut_in_two(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "log.jsonl")
	writeReportFile(t, logPath,
		`{"seq":1,"at":"A","session":"s1","action":"notifications.on","data":{"host":"pad","label":"cut \ud83d"}}`+"\n"+
			`{"seq":2,"at":"B","session":"s1","action":"report.filed","data":{"id":"r1","model":{"a":1},"text":"x","build":"def456",`+
			`"messages":["m"],"text":"cut \ud83d","scroll":{"y":3}}}`+"\n"+
			`{"seq":3,"at":"C","session":"s1","action":"report.filed","data":{"id":"r2","text":"next","build":"def456"}}`+"\n")
	var stdout bytes.Buffer

	err := run([]string{"--log", logPath}, &stdout, io.Discard)

	require.NoError(t, err, "expected the listing")
	require.Equal(t, "r1 B def456 cut \ufffd\npage commit: unknown\nconnection: not recorded\nactions before it:\n"+
		"  1 A notifications.on s1 (host pad)\n"+
		"r2 C def456 next\npage commit: unknown\nconnection: not recorded\nactions before it:\n"+
		"  1 A notifications.on s1 (host pad)\n"+
		`  2 B report.filed s1 {"id":"r1","text":"x","build":"def456","text":"cut \ud83d"}`+"\n",
		stdout.String(), "expected both reports, and the older one's fields in their order without the saved page")
}

func TestRun_tells_the_connection_of_a_page_with_characters_cut_in_two(t *testing.T) {
	load := `{"page":"p \ud83d","at":0,"how":"navigate","served":"worker","answered":0,"entries":[{"hidden":0}]}`
	page := `{"model":{"text":"cut \ud83d"},"connection":[` + load + `]}`

	got := connectionListed(t, page)

	require.Equal(t, "connection: no failed check in the last page load\n", got, "expected the connection told")
}
