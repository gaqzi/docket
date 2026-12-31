// How what docket sends is written: the replies to the page and the sessions,
// and the values in the script of the page's shell.

package server_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestServer_the_address_cannot_put_a_script_on_the_page(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		address string
		want    string
	}{
		{"a report that closes the script", "/?report=</script><script>alert(1)", `report: "\u003c/script\u003e\u003cscript\u003ealert(1)"`},
		{"a report with an ampersand", "/?report=a%26b", `report: "a\u0026b"`},
		{"a report that is not UTF-8", "/?report=%FF", "report: \"\uFFFD\""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := fresh(t)
			plain := e.do("GET", "/", "", "")

			got := e.do("GET", tt.address, "", "")

			require.Contains(t, got.body, tt.want, "expected the report written as a string of the script")
			require.Equal(t, strings.Count(plain.body, "<script"), strings.Count(got.body, "<script"), "expected no script tag docket did not write")
		})
	}
}

// bracketsAsk is a call of one ask with angle brackets in its briefing.
const bracketsAsk = `{"session":"s1","project":"/work/shop","source":"story-1","kind":"story","briefing":"<b>",` +
	`"asks":[{"question":"Which port?","options":["8080","9090"],"recommendation":"r","why":"w"}]}`

func TestServer_a_board_has_angle_brackets_as_they_are(t *testing.T) {
	t.Parallel()
	e := fresh(t)
	posted := e.do("POST", "/api/asks", "", bracketsAsk)

	got := e.board()

	require.Equal(t, 200, posted.status, "expected the ask taken, got %q", posted.body)
	require.Contains(t, got.body, `"briefing":"<b>"`, "expected the text as it is")
}

func TestServer_a_reply_ends_with_its_last_bracket(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		send func(f *fileEnv) reply
	}{
		{"to an ask", func(f *fileEnv) reply { return f.do("POST", "/api/asks", "", bracketsAsk) }},
		{"that refuses", func(f *fileEnv) reply { return f.do("POST", "/api/asks", "", `{}`) }},
		{"with the board", func(f *fileEnv) reply { return f.board() }},
		{"with a file", func(f *fileEnv) reply { return f.open("s1", "web/cart.txt") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := startFiles(t)
			shop := f.project("shop")
			f.put(shop, "web/cart.txt", "cart")
			f.ask("s1", shop)

			got := tt.send(f)

			require.True(t, strings.HasSuffix(got.body, "}"), "expected no newline after the reply, got %q", got.body)
		})
	}
}
