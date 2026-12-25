// The server's half of the connection record a report's page carries: the
// server takes it when it is an array, keeps it in page.json as sent and reads
// nothing else of it. Black-box budget: none here, as the page gains no
// interaction. What a record holds is checked by script/reports, and tested in
// cmd/reports. What the page records and sends is tested on the page.

package server_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// oneLoad is a connection of one load, p1.
const oneLoad = `[{"page":"p1","at":1798207200000,"how":"navigate","served":"worker","answered":1798207201000,"entries":[{"hidden":1798207800000}]}]`

// pageWith is a page sent whole with member appended after its scroll.
func pageWith(member string) string {
	return `{"model":{},"messages":[],"scroll":{}` + member + `}`
}

func TestServer_a_reports_connection_is_kept_in_page_json_and_served_with_the_report(t *testing.T) {
	t.Parallel()
	e := freshAtCommit(t, "def456")

	got := e.fileReport(text("cards jump"), page(pageWith(`,"connection":`+oneLoad)))
	restored := e.do("GET", "/api/reports/r1", "p1", "")

	e.requireJSON(`{"id":"r1"}`, got, 200)
	require.Equal(t, decodeMap(t, pageWith(`,"connection":`+oneLoad)), e.storedPage("r1"), "expected page.json to hold the connection as sent")
	require.Equal(t, e.storedPage("r1")["connection"], decodeMap(t, restored.body)["connection"], "expected the report read back to hold the connection")
	wantLine := map[string]any{"id": "r1", "text": "cards jump", "build": "def456", "pageCommit": "unknown", "attachments": []any{}, "page": "folder", "format": "page-commit"}
	require.Equal(t, wantLine, e.lastData(), "expected the report's line to hold nothing of the connection")
}

func TestServer_stores_a_reports_connection_array_as_sent_and_null_as_none(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		member string
		want   string
	}{
		{"an empty array", `,"connection":[]`, pageWith(`,"connection":[]`)},
		{"an array of what is no load", `,"connection":[1,"x",{"other":true}]`, pageWith(`,"connection":[1,"x",{"other":true}]`)},
		{"null", `,"connection":null`, pageWith(``)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := fresh(t)

			got := e.fileReport(text("cards jump"), page(pageWith(tt.member)))

			e.requireJSON(`{"id":"r1"}`, got, 200)
			require.Equal(t, decodeMap(t, tt.want), e.storedPage("r1"), "expected page.json for this connection")
		})
	}
}

func TestServer_a_report_sent_by_reference_keeps_its_connection(t *testing.T) {
	t.Parallel()
	e := withPortAsked(t)
	sent := modelPage(t, e.getBoard("", "").etag, boardOf(1, `{"cardRef":"c1","status":"open","answer":""}`), "")

	got := e.fileReport(text("cards jump"), page(strings.TrimSuffix(sent, "}")+`,"connection":`+oneLoad+`}`))

	e.requireJSON(`{"id":"r1"}`, got, 200)
	want := `{"model":{"page":"p1","board":` + boardOf(1, shopCard("c1", "Which port?", "open", "")) + `},"restoreFrom":"model","messages":[],"scroll":{"x":0,"y":0},"connection":` + oneLoad + `}`
	require.Equal(t, decodeMap(t, want), e.storedPage("r1"), "expected page.json with docket's card and the connection as sent")
}

func TestServer_a_report_whose_connection_is_not_an_array_gets_400_and_files_nothing(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		connection string
	}{
		{"an object", `{}`},
		{"a text", `"p1"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := fresh(t)

			got := e.fileReport(text("cards jump"), page(pageWith(`,"connection":`+tt.connection)))

			e.requireJSON(`{"error":"page is not valid: connection is not an array"}`, got, 400)
			require.Empty(t, e.logged(), "expected no line in the log")
			e.requireReportFolders()
		})
	}
}
