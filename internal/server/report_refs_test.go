// The server's half of a report sent by reference. Black-box budget: none here;
// the upload step of e2e/reports/filing.spec.ts runs this boundary end to end. What
// is stored for each card, when the upload is refused and what a resent report
// gets are one rule each. That the page sends references, and resends whole
// after a 409, is tested on the page.

package server_test

import (
	"io"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

// otherLogTag is an ETag no log of these tests served.
const otherLogTag = `"0123456789abcdef"`

// taggedMessage is the BoardLoaded or BoardChanged message of a board.
func taggedMessage(t *testing.T, kind, tag, board string) string {
	t.Helper()
	return `{"type":"` + kind + `","board":` + board + `,"tag":` + jsonString(t, tag) + `}`
}

// modelPage is a page whose model holds the board under the tag.
func modelPage(t *testing.T, tag, board, messages string) string {
	t.Helper()
	return `{"model":{"page":"p1","board":` + board + `,"boardTag":` + jsonString(t, tag) + `},"restoreFrom":"model","messages":[` + messages + `],"scroll":{"x":0,"y":0}}`
}

// storedPage is the page.json of the report, decoded.
func (e *env) storedPage(id string) map[string]any {
	e.t.Helper()
	return decodeMap(e.t, e.readFile(filepath.Join(e.reports, id, "page.json")))
}

func TestServer_a_report_sent_by_reference_is_stored_with_the_cards_docket_holds(t *testing.T) {
	t.Parallel()
	e := fresh(t)
	e.postCall(okCall(okAsk("Which port?"), okAsk("Which host?"), okAsk("Which disk?"), okAsk("Which name?"), okAsk("Which colour?")))
	loaded := e.getBoard("", "").etag
	e.answer("c2", "db1")
	e.send("s1")
	e.answer("c3", "9090")
	e.answer("c5", "9090")
	e.withdraw("s1", `["c5"]`)
	current := e.getBoard("", "").etag
	refs := `{"cardRef":"c1","status":"answered","answer":"8080"},` +
		`{"cardRef":"c2","status":"sent"},` +
		`{"cardRef":"c3","status":"open","answer":""},` +
		`{"cardRef":"c4","status":"later","answer":""},` +
		`{"cardRef":"c5","status":"withdrawn"}`
	cards := []string{
		shopCard("c1", "Which port?", "answered", "8080"),
		shopCard("c2", "Which host?", "sent", "db1"),
		shopCard("c3", "Which disk?", "open", ""),
		shopCard("c4", "Which name?", "later", ""),
		shopCard("c5", "Which colour?", "withdrawn", "9090"),
	}
	whole := `{"seq":1,"sessions":[{"session":"s9","project":"/work/other","cards":[{"id":"c99","question":"Kept?","status":"open","extra":true}]}]}`
	sent := func(first, firstOfLoad, changed string) string {
		return `{"model":{"page":"p1","typed":{"c1":"maybe 80"},"board":` + withUndo(boardOf(6, first), "c3") + `,"boardTag":` + jsonString(t, current) + `},` +
			`"restoreFrom":"model","messages":[{"type":"Started"},{"type":"BoardLoaded","error":"Network error"},` +
			taggedMessage(t, "BoardLoaded", loaded, boardOf(1, firstOfLoad)) + `,` +
			taggedMessage(t, "BoardChanged", current, boardOf(6, changed)) + `,` +
			`{"type":"BoardChanged","board":` + whole + `,"tag":null}],"scroll":{"x":0,"y":120}}`
	}
	want := `{"model":{"page":"p1","typed":{"c1":"maybe 80"},"board":` + withUndo(boardOf(6, cards...), "c3") + `},` +
		`"restoreFrom":"model","messages":[{"type":"Started"},{"type":"BoardLoaded","error":"Network error"},` +
		taggedMessage(t, "BoardLoaded", loaded, boardOf(1, cards...)) + `,` +
		taggedMessage(t, "BoardChanged", current, boardOf(6, cards[1])) + `,` +
		`{"type":"BoardChanged","board":` + whole + `,"tag":null}],"scroll":{"x":0,"y":120}}`

	got := e.fileReport(text("see c2"), page(sent(refs, refs, `{"cardRef":"c2","status":"sent"}`)))

	e.requireJSON(`{"id":"r1"}`, got, 200)
	require.Equal(t, decodeMap(t, want), e.storedPage("r1"), "expected page.json with each reference stored as docket's card under the reference's status and answer, no boardTag, and all else as sent")
}

// quoting is the card JSON of a card that follows c1, quoting the answer.
func quoting(card, answer string) string {
	return strings.TrimSuffix(card, "}") + `,"follows":{"card":"c1","question":"Which port?","answer":"` + answer + `"}}`
}

func TestServer_a_report_sent_by_reference_is_stored_with_each_quote_as_its_page_held_it(t *testing.T) {
	t.Parallel()
	answered := answerRequest("c1", "8080")
	tests := []struct {
		name         string
		since        []request
		modelQuote   string
		loadedQuote  string
		modelAnswer  string
		loadedAnswer string
	}{
		{"c1 answered after the recorded board was loaded", []request{answered},
			`,"follows":{"answer":"8080"}`, `,"follows":{"answer":""}`, "8080", ""},
		{"c1 withdrawn after the page quoted its answer", []request{answered, withdrawRequest(`{"cards":["c1"]}`)},
			`,"follows":{"answer":"8080"}`, `,"follows":{"answer":"8080"}`, "8080", "8080"},
		{"references with no follows, as an older page sends them", []request{answered},
			"", "", "8080", "8080"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := withPortAsked(t)
			e.postCall(okCall(okAsk("Which host?").with(following("c1"))))
			tag := e.getBoard("", "").etag
			e.given(tt.since...)
			// c1 follows none, so the follows on its reference has nothing to change.
			first := `{"cardRef":"c1","status":"open","answer":"","follows":{"answer":"3000"}}`
			sent := modelPage(t, tag,
				boardOf(2, first, `{"cardRef":"c2","status":"open","answer":""`+tt.modelQuote+`}`),
				taggedMessage(t, "BoardLoaded", tag, boardOf(2, first, `{"cardRef":"c2","status":"sent"`+tt.loadedQuote+`}`)))

			got := e.fileReport(text("look"), page(sent))

			e.requireJSON(`{"id":"r1"}`, got, 200)
			port := shopCard("c1", "Which port?", "open", "")
			want := `{"model":{"page":"p1","board":` + boardOf(2, port, quoting(shopCard("c2", "Which host?", "open", ""), tt.modelAnswer)) + `},` +
				`"restoreFrom":"model","messages":[` +
				taggedMessage(t, "BoardLoaded", tag, boardOf(2, port, quoting(shopCard("c2", "Which host?", "sent", ""), tt.loadedAnswer))) +
				`],"scroll":{"x":0,"y":0}}`
			require.Equal(t, decodeMap(t, want), e.storedPage("r1"), "expected page.json with each c2 quoting c1's answer as its reference gives it")
		})
	}
}

func TestServer_a_report_of_a_board_with_no_cards_is_stored_without_its_boardTag(t *testing.T) {
	t.Parallel()
	e := fresh(t)
	empty := `{"seq":0,"sessions":[],"units":[],"prefixes":[]}`

	got := e.fileReport(text("nothing here"), page(modelPage(t, e.getBoard("", "").etag, empty, "")))

	e.requireJSON(`{"id":"r1"}`, got, 200)
	want := `{"model":{"page":"p1","board":` + empty + `},"restoreFrom":"model","messages":[],"scroll":{"x":0,"y":0}}`
	require.Equal(t, decodeMap(t, want), e.storedPage("r1"), "expected page.json with the board as sent and no boardTag")
}

func TestServer_a_report_whose_references_docket_cannot_resolve_gets_409_and_files_nothing(t *testing.T) {
	t.Parallel()
	ref := func(id string) string { return `{"cardRef":"` + id + `","status":"open","answer":""}` }
	type tags struct{ first, second string }
	tests := []struct {
		name string
		page func(t *testing.T, held tags) string
		want string
	}{
		{"the model's board is from another log",
			func(t *testing.T, _ tags) string {
				t.Helper()
				return modelPage(t, otherLogTag, boardOf(2, ref("c1")), "")
			},
			"page holds the board at seq 2 from another log"},
		{"the model's board carries the tag of another seq",
			func(t *testing.T, held tags) string {
				t.Helper()
				return modelPage(t, held.first, boardOf(2, ref("c1")), "")
			},
			"page holds the board at seq 2 from another log"},
		{"the model's board is at a seq docket has not reached",
			func(t *testing.T, _ tags) string {
				t.Helper()
				return modelPage(t, otherLogTag, boardOf(9, ref("c1")), "")
			},
			"page holds the board at seq 9 from another log"},
		{"a loaded board is from another log",
			func(t *testing.T, held tags) string {
				t.Helper()
				return modelPage(t, held.second, boardOf(2, ref("c1")), taggedMessage(t, "BoardLoaded", otherLogTag, boardOf(1, ref("c1"))))
			},
			"page holds the board at seq 1 from another log"},
		{"a changed board is from another log",
			func(t *testing.T, held tags) string {
				t.Helper()
				return modelPage(t, held.second, boardOf(2, ref("c1")), taggedMessage(t, "BoardChanged", otherLogTag, boardOf(3, ref("c2"))))
			},
			"page holds the board at seq 3 from another log"},
		{"the model's board names a card docket does not hold",
			func(t *testing.T, held tags) string {
				t.Helper()
				return modelPage(t, held.second, boardOf(2, ref("c9")), "")
			},
			"page names thread c9 that docket does not have"},
		{"a message's board names a card docket does not hold",
			func(t *testing.T, held tags) string {
				t.Helper()
				return modelPage(t, held.second, boardOf(2, ref("c1")), taggedMessage(t, "BoardChanged", held.second, boardOf(2, ref("c7"))))
			},
			"page names thread c7 that docket does not have"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := withPortAsked(t)
			first := e.getBoard("", "").etag
			e.post("s1", "story-1", "Which host?")
			held := tags{first: first, second: e.getBoard("", "").etag}

			got := e.fileReport(text("look"), page(tt.page(t, held)))

			e.requireJSON(`{"error":"`+tt.want+`"}`, got, 409)
			require.Len(t, e.logged(), 2, "expected only the two asks in the log")
			e.requireReportFolders()
		})
	}
}

// requireRefused requires a 400 whose body names each of the facts.
func requireRefused(t *testing.T, got reply, facts ...string) {
	t.Helper()
	require.Equal(t, 400, got.status, "expected a 400 for a card reference docket cannot use, with body "+got.body)
	for _, fact := range facts {
		require.Contains(t, got.body, fact, "expected the refusal to name it")
	}
}

func TestServer_a_report_with_a_card_reference_docket_cannot_use_gets_400_and_files_nothing(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		board string
		facts []string
	}{
		{"a status that does not decode", boardOf(1, `{"cardRef":"c1","status":7}`),
			[]string{`page is not valid: cannot decode the reference to thread \"c1\": `, `into Go string within \"/status\"`}},
		{"an answer that does not decode", boardOf(1, `{"cardRef":"c1","status":"open","answer":7}`),
			[]string{`page is not valid: cannot decode the reference to thread \"c1\": `, `into Go string within \"/answer\"`}},
		{"a status no card has", boardOf(1, `{"cardRef":"c1","status":"done"}`), []string{`page is not valid: cannot use the reference to thread \"c1\", status sent: \"done\"`}},
		{"no status", boardOf(1, `{"cardRef":"c1"}`), []string{"c1"}},
		{"a board with no seq", `{"sessions":[{"session":"s1","project":"/work/shop","cards":[{"cardRef":"c1","status":"open","answer":""}]}],"units":[],"prefixes":[]}`,
			[]string{"page is not valid: board seq"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := withPortAsked(t)
			sent := modelPage(t, e.getBoard("", "").etag, tt.board, "")

			got := e.fileReport(text("look"), page(sent))

			requireRefused(t, got, tt.facts...)
			require.Len(t, e.logged(), 1, "expected only the ask in the log")
			e.requireReportFolders()
		})
	}
}

func TestServer_a_report_refused_as_from_another_log_is_filed_when_resent_whole_under_its_id(t *testing.T) {
	t.Parallel()
	before := withPortAsked(t)
	tag := before.getBoard("", "").etag
	after := fresh(t)
	after.post("s1", "story-1", "Which colour?")
	byReference := modelPage(t, tag, boardOf(1, `{"cardRef":"c1","status":"open","answer":""}`), "")
	held := boardOf(1, shopCard("c1", "Which port?", "open", ""))
	whole := `{"model":{"page":"p1","board":` + held + `},"restoreFrom":"model","messages":[` + taggedMessage(t, "BoardLoaded", tag, held) + `],"scroll":{"x":0,"y":0}}`
	send := func(body string) reply {
		return after.exec(changed("p1:r1", multipartReport(t, text("before restart"), page(body))))
	}

	refused := send(byReference)
	resent := send(whole)

	after.requireJSON(`{"error":"page holds the board at seq 1 from another log"}`, refused, 409)
	after.requireJSON(`{"id":"r1"}`, resent, 200)
	require.Equal(t, decodeMap(t, whole), after.storedPage("r1"), "expected page.json as the whole page was sent, its card not replaced by docket's c1")
}

func TestServer_a_report_sent_by_reference_and_resent_after_its_reply_was_lost_is_filed_once(t *testing.T) {
	t.Parallel()
	e := fresh(t)
	e.post("s1", "story-1", "Which port?")
	e.post("s1", "story-1", "Which host?")
	e.answer("c2", "db1")
	e.send("s1")
	tag := e.getBoard("", "").etag
	sent := modelPage(t, tag, boardOf(4, `{"cardRef":"c2","status":"sent"}`), "")
	report := changed("p1:r1", multipartReport(t, text("slow on bus"), page(sent)))
	e.given(report)

	got := e.exec(report)

	e.requireJSON(`{"id":"r1"}`, got, 200)
	require.Len(t, e.logged(), 5, "expected one report line after the four before it")
	e.requireReportFolders("r1")
	want := `{"model":{"page":"p1","board":` + boardOf(4, shopCard("c2", "Which host?", "sent", "db1")) + `},"restoreFrom":"model","messages":[],"scroll":{"x":0,"y":0}}`
	require.Equal(t, decodeMap(t, want), e.storedPage("r1"), "expected page.json holding docket's c2 in place of its reference")
}

func TestServer_a_copy_that_cannot_be_resolved_still_uploading_when_the_report_is_filed_is_answered_as_filed(t *testing.T) {
	t.Parallel()
	e := withPortAsked(t)
	tag := e.getBoard("", "").etag
	filed := changed("p1:r1", multipartReport(t, text("slow on bus"), page(pageJSON)))
	stale := changed("p1:r1", multipartReport(t, text("slow on bus"), page(modelPage(t, tag, boardOf(1, `{"cardRef":"c9","status":"sent"}`), ""))))
	half := len(stale.body) / 2
	body, upload := io.Pipe()
	t.Cleanup(func() { _ = upload.Close() })
	slow := e.newRequest(stale, body)
	replies := make(chan sentReply, 1)
	var group sync.WaitGroup
	group.Go(func() { replies <- e.roundTrip(slow) })
	e.write(upload, stale.body[:half])
	e.awaitStaging()
	e.given(filed)

	e.write(upload, stale.body[half:])
	require.NoError(t, upload.Close(), "expected the upload to close")
	late := e.received(replies)
	group.Wait()

	e.requireJSON(`{"id":"r1"}`, late, 200)
	require.Len(t, e.logged(), 2, "expected the ask and one report line")
	e.requireReportFolders("r1")
}

func TestServer_a_part_of_a_page_docket_cannot_decode_is_stored_as_sent(t *testing.T) {
	t.Parallel()
	ref := `{"cardRef":"c1","status":"open","answer":""}`
	withModel := func(model, messages string) string {
		return `{"model":` + model + `,"messages":[` + messages + `],"scroll":{"x":0,"y":0}}`
	}
	tests := []struct {
		name string
		page string
	}{
		{"a model that is a string", withModel(`"loading"`, "")},
		{"a model that is a list", withModel(`[{"board":`+boardOf(1, ref)+`}]`, "")},
		{"messages that are not objects", withModel(`{}`, `7,"Started",["BoardLoaded"],null`)},
		{"a message whose type is not a string", withModel(`{}`, `{"type":7,"board":`+boardOf(1, ref)+`}`)},
		{"boards that are not objects", withModel(`{"board":7}`,
			`{"type":"BoardLoaded","board":"none"},{"type":"BoardChanged","board":[`+ref+`]}`)},
		{"a board whose sessions are not a list", withModel(`{"board":{"seq":1,"sessions":{"cards":[`+ref+`]}}}`, "")},
		{"a board with no sessions", withModel(`{"board":{"seq":1}}`, "")},
		{"a board with a session that is not an object", withModel(`{"board":{"seq":1,"sessions":[7,{"session":"s1","cards":[`+ref+`]}]}}`, "")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := withPortAsked(t)

			got := e.fileReport(text("look"), page(tt.page))

			e.requireJSON(`{"id":"r1"}`, got, 200)
			require.Equal(t, decodeMap(t, tt.page), e.storedPage("r1"), "expected page.json as the page was sent")
		})
	}
}

func TestServer_sessions_and_cards_docket_cannot_decode_are_stored_as_sent_beside_a_card_it_puts_back(t *testing.T) {
	t.Parallel()
	e := withPortAsked(t)
	board := func(card string) string {
		return `{"seq":1,"sessions":[null,{"session":"s2"},{"session":"s3","cards":"none"},{"session":"s4","cards":{"cardRef":"c1"}},{"session":"s5","cards":null},` +
			`{"session":"s1","cards":[7,"c1",["c1"],` + card + `]}]}`
	}
	sent := modelPage(t, e.getBoard("", "").etag, board(`{"cardRef":"c1","status":"open","answer":""}`), "")

	got := e.fileReport(text("look"), page(sent))

	e.requireJSON(`{"id":"r1"}`, got, 200)
	want := `{"model":{"page":"p1","board":` + board(shopCard("c1", "Which port?", "open", "")) + `},"restoreFrom":"model","messages":[],"scroll":{"x":0,"y":0}}`
	require.Equal(t, decodeMap(t, want), e.storedPage("r1"), "expected page.json with docket's c1 and every other session and card as sent")
}

func TestServer_a_page_with_a_character_cut_in_two_is_filed_with_U_FFFD_in_its_place(t *testing.T) {
	t.Parallel()
	e := withPortAsked(t)
	board := func(card string) string { return boardOf(1, card, `{"id":"c99","question":"cut \ud83d"}`) }
	sent := modelPage(t, e.getBoard("", "").etag, board(`{"cardRef":"c1","status":"open","answer":""}`), "")

	got := e.fileReport(text("look"), page(sent))
	served := e.do("GET", "/api/reports/r1", "p1", "")

	e.requireJSON(`{"id":"r1"}`, got, 200)
	stored := e.readFile(filepath.Join(e.reports, "r1", "page.json"))
	require.Contains(t, stored, "\"question\":\"cut \ufffd\"", "expected page.json to hold U+FFFD for the half character")
	require.Contains(t, served.body, "\"question\":\"cut \ufffd\"", "expected the served report to hold it too")
}

func TestServer_writes_the_texts_of_a_page_in_their_standard_form(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, sent, stored string
	}{
		{"a less-than, a greater-than and an ampersand", `a <b> & c`, `a <b> & c`},
		{"their escapes", `a \u003cb\u003e \u0026 c`, `a <b> & c`},
		{"an escape of a letter", `\u0041`, `A`},
		{"a byte that is not UTF-8", "a\xff", "a\ufffd"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := fresh(t)

			got := e.fileReport(text("look"), page(`{"model":{"text":"`+tt.sent+`"},"messages":["`+tt.sent+`"],"scroll":{}}`))

			e.requireJSON(`{"id":"r1"}`, got, 200)
			require.Equal(t, `{"model":{"text":"`+tt.stored+`"},"messages":["`+tt.stored+`"],"scroll":{}}`,
				e.readFile(filepath.Join(e.reports, "r1", "page.json")), "expected page.json in the standard form")
		})
	}
}

func TestServer_the_card_docket_puts_back_writes_an_empty_list_as_one(t *testing.T) {
	t.Parallel()
	e := fresh(t)
	e.postCall(okCall(okAsk("Which port?").with(func(a *ask) { a.Why = "```go\n```" })))
	sent := modelPage(t, e.getBoard("", "").etag, boardOf(1, `{"cardRef":"c1","status":"open","answer":""}`), "")

	got := e.fileReport(text("look"), page(sent))

	e.requireJSON(`{"id":"r1"}`, got, 200)
	stored := e.readFile(filepath.Join(e.reports, "r1", "page.json"))
	require.Contains(t, stored, `"whyDoc":[{"kind":"code","language":"go","tokens":[]}]`, "expected the empty list of the block as one")
}
