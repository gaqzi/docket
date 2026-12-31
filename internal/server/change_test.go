// A change the page or a session sends with a Docket-Change header is applied
// once, however often it is resent. The one black-box case here is the resend of
// an answer whose first reply was lost; the header's values, each endpoint,
// restarts, refusals, copies arriving at once, two tabs sending one stored change
// and the log's format are one rule each. A session's resent asks, which notify
// the phone once, are in repeat_test.go.

package server_test

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"io"
	"maps"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/server"
)

const changeHeader = "Docket-Change"

func pageRequest(path, body string) request {
	return request{method: "POST", path: path, headers: map[string]string{"Content-Type": "application/json", "Docket-Page": "p1"}, body: body}
}

func answerRequest(card, answer string) request {
	return pageRequest("/api/threads/"+card+"/answer", `{"answer":"`+answer+`"}`)
}

func laterRequest(card string) request { return pageRequest("/api/threads/"+card+"/park", "") }

func undoRequest(body string) request { return pageRequest("/api/undo", body) }

func sendRequest(session string) request { return pageRequest("/api/sessions/"+session+"/send", "") }

// reportRequest is a multipart report of the text and the usual page.
func reportRequest(t *testing.T, words string) request {
	t.Helper()
	return multipartReport(t, text(words), page(pageJSON))
}

// multipartReport is page p1's report of the parts, none of them a file.
func multipartReport(t *testing.T, parts ...part) request {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	for _, p := range parts {
		require.NoError(t, w.WriteField(p.name, p.content), "expected the report's field %s to be written", p.name)
	}
	require.NoError(t, w.Close(), "expected the report's form to close")
	return request{method: "POST", path: "/api/reports", headers: map[string]string{"Content-Type": w.FormDataContentType(), "Docket-Page": "p1"}, body: body.String()}
}

// changed is r sent with the Docket-Change id.
func changed(id string, r request) request {
	r.headers = maps.Clone(r.headers)
	r.headers[changeHeader] = id
	return r
}

// given applies each request and requires it to succeed.
func (e *env) given(requests ...request) {
	e.t.Helper()
	for _, r := range requests {
		got := e.exec(r)
		require.Equal(e.t, 200, got.status, "expected the setup request %s to succeed, got %s", r.path, got.body)
	}
}

// twoCards is a server with the open cards c1 of session s1 and c2 of s2.
func twoCards(t *testing.T) *env {
	t.Helper()
	e := fresh(t)
	e.post("s1", "story-1", "Which port?")
	e.post("s2", "story-2", "Which host?")
	return e
}

// loggedData is the data of each line that carries the change id.
func (e *env) loggedData(id string) []map[string]any {
	e.t.Helper()
	var found []map[string]any
	for _, l := range e.logged() {
		if data := decodeMap(e.t, string(l.Data)); data["change"] == id {
			found = append(found, data)
		}
	}
	return found
}

// lastData is the data of the last line logged.
func (e *env) lastData() map[string]any {
	e.t.Helper()
	lines := e.logged()
	return decodeMap(e.t, string(lines[len(lines)-1].Data))
}

// requireReportFolders requires the reports folder to hold exactly these, so no
// staging folder is left behind.
func (e *env) requireReportFolders(want ...string) {
	e.t.Helper()
	require.Equal(e.t, want, e.reportFolderNames(), "expected the folders under the reports folder")
}

func TestServer_an_answer_resent_after_its_reply_was_lost_is_applied_once(t *testing.T) {
	t.Parallel()
	e := twoCards(t)
	answer := changed("p1:4", answerRequest("c1", "yes"))
	e.exec(answer) // the page never sees this reply

	resent := e.exec(answer)
	lines := e.logged()
	undone := e.exec(undoRequest(""))
	undoneAgain := e.exec(undoRequest(""))

	e.requireJSON(`{}`, resent, 200)
	require.Len(t, lines, 3, "expected two asks and one answered line")
	e.requireJSON(`{"card":"c1"}`, undone, 200)
	e.requireRefused(undoneAgain, 409, "nothing to undo")
}

func TestServer_a_stored_change_sent_by_two_tabs_is_logged_once(t *testing.T) {
	t.Parallel()
	e := twoCards(t)
	first := changed("p1:1", answerRequest("c1", "yes"))
	first.headers["Docket-Page"] = "p2"
	second := changed("p1:1", answerRequest("c1", "yes"))
	second.headers["Docket-Page"] = "p3"

	got := []reply{e.exec(first), e.exec(second)}

	e.requireEachJSON(`{}`, got, 200)
	require.Len(t, e.logged(), 3, "expected two asks and one answered line")
	require.Equal(t, []map[string]any{{"card": "c1", "answer": "yes", "change": "p1:1", "format": "change"}}, e.loggedData("p1:1"), "expected the one card.answered line for c1")
}

func TestServer_a_change_resent_with_the_same_id_is_answered_as_before_and_logged_once(t *testing.T) {
	open := []request{}
	answered := []request{answerRequest("c1", "yes")}
	tests := []struct {
		name    string
		state   []request
		first   request
		reply   string
		folders []string
	}{
		{"an answer", open, answerRequest("c1", "yes"), `{}`, nil},
		{"a later", open, laterRequest("c1"), `{}`, nil},
		{"a send", answered, sendRequest("s1"), `{"batch":"b1"}`, nil},
		{"an undo", answered, undoRequest(""), `{"card":"c1"}`, nil},
		{"an undo that names its card", answered, undoRequest(`{"card":"c1"}`), `{"card":"c1"}`, nil},
		{"a report", open, reportRequest(t, "slow on bus"), `{"id":"r1"}`, []string{"r1"}},
		{"a withdraw", open, withdrawRequest(`{"cards":["c1"]}`), `{"withdrawn":["c1"]}`, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := twoCards(t)
			e.given(tt.state...)
			logStart := e.logged()

			first := e.exec(changed("p1:4", tt.first))
			before := e.logged()
			resent := e.exec(changed("p1:4", tt.first))

			e.requireJSON(tt.reply, first, 200)
			e.requireJSON(tt.reply, resent, 200)
			require.Len(t, before, len(logStart)+1, "expected one line logged by the first request")
			require.Equal(t, before, e.logged(), "expected nothing logged by the resend")
			require.Len(t, e.loggedData("p1:4"), 1, "expected one line with change p1:4")
			e.requireReportFolders(tt.folders...)
		})
	}
}

func TestServer_a_logged_change_id_gets_the_first_reply_whatever_the_request_carries(t *testing.T) {
	answer := answerRequest("c1", "yes")
	send := sendRequest("s1")
	report := reportRequest(t, "slow on bus")
	notJSON := pageRequest("/api/threads/c1/answer", `{"answer":`)
	notMultipart := pageRequest("/api/reports", "not a form")
	tests := []struct {
		name    string
		state   []request
		first   request
		again   request
		reply   string
		folders []string
	}{
		{"another answer to the card", nil, answer, answerRequest("c1", "no"), `{}`, nil},
		{"another card", nil, answer, answerRequest("c2", "yes"), `{}`, nil},
		{"a card that does not exist", nil, answer, answerRequest("c9", "yes"), `{}`, nil},
		{"an empty answer", nil, answer, answerRequest("c1", ""), `{}`, nil},
		{"an answer body that cannot be parsed", nil, answer, notJSON, `{}`, nil},
		{"a later", nil, answer, laterRequest("c1"), `{}`, nil},
		{"an undo", nil, answer, undoRequest(""), `{}`, nil},
		{"an undo body that cannot be parsed", nil, answer, undoRequest("{"), `{}`, nil},
		{"an undo naming a card that is not last", nil, answer, undoRequest(`{"card":"c2"}`), `{}`, nil},
		{"a send", nil, answer, send, `{}`, nil},
		{"a report", nil, answer, report, `{}`, nil},
		{"a report body that cannot be parsed", nil, answer, notMultipart, `{}`, nil},
		{"an answer after a send", []request{answer}, send, answerRequest("c2", "yes"), `{"batch":"b1"}`, nil},
		{"an answer after a report", nil, report, answer, `{"id":"r1"}`, []string{"r1"}},
		{"a report body that cannot be parsed after a report", nil, report, notMultipart, `{"id":"r1"}`, []string{"r1"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := twoCards(t)
			e.given(tt.state...)
			e.given(changed("p1:4", tt.first))
			boardBefore, logBefore := e.board(), e.logged()

			got := e.exec(changed("p1:4", tt.again))

			e.requireJSON(tt.reply, got, 200)
			e.requireUnchanged(boardBefore, logBefore)
			e.requireReportFolders(tt.folders...)
		})
	}
}

// Each row applies a second change of the same kind before the restart, so the
// reply has to come from the first one's own line.
func TestServer_a_change_resent_after_a_restart_is_still_answered_once(t *testing.T) {
	bothAnswered := []request{answerRequest("c1", "yes"), answerRequest("c2", "yes")}
	tests := []struct {
		name    string
		state   []request
		first   request
		second  request
		reply   string
		folders []string
	}{
		{"an answer", nil, answerRequest("c1", "yes"), answerRequest("c2", "yes"), `{}`, nil},
		{"a later", nil, laterRequest("c1"), laterRequest("c2"), `{}`, nil},
		{"a send", bothAnswered, sendRequest("s1"), sendRequest("s2"), `{"batch":"b1"}`, nil},
		{"an undo", bothAnswered, undoRequest(""), undoRequest(""), `{"card":"c2"}`, nil},
		{"a report", nil, reportRequest(t, "slow on bus"), reportRequest(t, "second"), `{"id":"r1"}`, []string{"r1", "r2"}},
		{"asks", nil, asksRequest(okCall(okAsk("Which port?"), okAsk("Which host?"))), asksRequest(okCall(okAsk("Which disk?"))), `{"ids":["c3","c4"],"url":"` + docketURL + `"}`, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := twoCards(t)
			e.given(tt.state...)
			e.given(changed("p1:4", tt.first), changed("p1:5", tt.second))
			boardBefore := e.board()
			e = e.restart()
			before := e.logged()

			got := e.exec(changed("p1:4", tt.first))

			e.requireJSON(tt.reply, got, 200)
			require.Equal(t, boardBefore, e.board(), "expected the board as it was before the restart and the resend")
			require.Equal(t, before, e.logged(), "expected nothing logged by the resend")
			require.Len(t, e.loggedData("p1:4"), 1, "expected one line with change p1:4")
			e.requireReportFolders(tt.folders...)
		})
	}
}

func TestServer_a_refused_change_is_not_remembered(t *testing.T) {
	sent := []request{answerRequest("c1", "yes"), sendRequest("s1")}
	answer := answerRequest("c2", "yes")
	tests := []struct {
		name    string
		state   []request
		refused request
		status  int
		error   string
		logFail bool
	}{
		{"an answer to a sent card", sent, answerRequest("c1", "yes"), 409, "thread c1 already sent", false},
		{"a later of a sent card", sent, laterRequest("c1"), 409, "thread c1 already sent", false},
		{"a send with nothing to send", nil, sendRequest("s1"), 409, "nothing to send", false},
		{"an undo with nothing to undo", nil, undoRequest(""), 409, "nothing to undo", false},
		{"an undo naming a card that is not last", []request{answerRequest("c1", "yes")}, undoRequest(`{"card":"c2"}`), 409, "thread c2 is not the last change; c1 is", false},
		{"an answer body that cannot be parsed", nil, pageRequest("/api/threads/c1/answer", "{"), 400, "", false},
		{"a report with no text", nil, reportRequest(t, " "), 400, "a report needs text or a file", false},
		{"an answer whose log write fails", nil, answerRequest("c1", "yes"), 500, "cannot write the log", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := twoCards(t)
			e.given(tt.state...)
			e.log.fail = tt.logFail

			first := e.exec(changed("p1:5", tt.refused))
			second := e.exec(changed("p1:5", tt.refused))
			e.log.fail = false
			applied := e.exec(changed("p1:5", answer))

			e.requireRefused(first, tt.status, tt.error)
			e.requireRefused(second, tt.status, tt.error)
			e.requireJSON(`{}`, applied, 200)
			require.Equal(t, []map[string]any{{"card": "c2", "answer": "yes", "change": "p1:5", "format": "change"}}, e.loggedData("p1:5"), "expected only the change that was applied to be logged")
		})
	}
}

// sendAtOnce sends copies of r together and returns their replies.
func (e *env) sendAtOnce(r request, copies int) []reply {
	e.t.Helper()
	requests := make([]*http.Request, copies)
	for i := range requests {
		requests[i] = e.newRequest(r, strings.NewReader(r.body))
	}
	release := make(chan struct{})
	// One place for each copy, so that no sender waits for the reader.
	replies := make(chan sentReply, copies)
	var group sync.WaitGroup
	for _, req := range requests {
		group.Go(func() {
			<-release
			replies <- e.roundTrip(req)
		})
	}
	close(release)
	got := make([]reply, copies)
	for i := range got {
		got[i] = e.received(replies)
	}
	group.Wait()
	return got
}

type sentReply struct {
	reply reply
	err   error
}

func (e *env) newRequest(r request, body io.Reader) *http.Request {
	e.t.Helper()
	req, err := http.NewRequestWithContext(e.t.Context(), r.method, e.srv.URL+r.path, body)
	require.NoError(e.t, err, "expected the request %s %s to be made", r.method, r.path)
	for k, v := range r.headers {
		req.Header.Set(k, v)
	}
	req.Host = r.host
	return req
}

// roundTrip is safe to call off the test's goroutine.
func (e *env) roundTrip(req *http.Request) sentReply {
	res, err := e.srv.Client().Do(req)
	if err != nil {
		return sentReply{err: err}
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	return sentReply{reply: reply{status: res.StatusCode, body: string(body)}, err: err}
}

func (e *env) received(replies <-chan sentReply) reply {
	e.t.Helper()
	select {
	case got := <-replies:
		require.NoError(e.t, got.err, "expected the request to be answered")
		return got.reply
	case <-time.After(10 * time.Second):
		require.FailNow(e.t, "expected a reply within 10 seconds")
		return reply{}
	}
}

func (e *env) requireEachJSON(want string, got []reply, status int) {
	e.t.Helper()
	for _, r := range got {
		e.requireJSON(want, r, status)
	}
}

func TestServer_copies_of_a_change_arriving_at_once_log_one_line(t *testing.T) {
	tests := []struct {
		name    string
		state   []request
		send    request
		reply   string
		folders []string
	}{
		{"answers", nil, answerRequest("c1", "yes"), `{}`, nil},
		{"sends", []request{answerRequest("c1", "yes")}, sendRequest("s1"), `{"batch":"b1"}`, nil},
		{"reports", nil, reportRequest(t, "slow on bus"), `{"id":"r1"}`, []string{"r1"}},
		{"asks", nil, asksRequest(okCall(okAsk("Which disk?"))), `{"ids":["c3"],"url":"` + docketURL + `"}`, nil},
		{"withdraws", nil, withdrawRequest(`{"cards":["c1"]}`), `{"withdrawn":["c1"]}`, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := twoCards(t)
			e.given(tt.state...)

			got := e.sendAtOnce(changed("p1:4", tt.send), 20)

			e.requireEachJSON(tt.reply, got, 200)
			require.Len(t, e.loggedData("p1:4"), 1, "expected one line with change p1:4")
			e.requireReportFolders(tt.folders...)
		})
	}
}

// awaitStaging waits until an upload has its staging folder.
func (e *env) awaitStaging() {
	e.t.Helper()
	var mu sync.Mutex
	var unreadable error
	require.Eventually(e.t, func() bool {
		// Off the test's goroutine: only a folder that is not there yet is tried
		// again; any other error ends the wait and is asserted on below.
		entries, err := os.ReadDir(e.reports)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			mu.Lock()
			defer mu.Unlock()
			unreadable = err
			return true
		}
		return slices.ContainsFunc(entries, func(entry os.DirEntry) bool { return strings.Contains(entry.Name(), ".staging-") })
	}, 10*time.Second, time.Millisecond, "expected a staging folder within 10 seconds")
	mu.Lock()
	defer mu.Unlock()
	require.NoError(e.t, unreadable, "expected the reports folder to be readable")
}

func (e *env) write(w io.Writer, content string) {
	e.t.Helper()
	_, err := io.WriteString(w, content)
	require.NoError(e.t, err, "expected the upload to take the content")
}

func TestServer_a_report_copy_still_uploading_when_the_other_is_filed_gets_that_reply(t *testing.T) {
	t.Parallel()
	e := fresh(t)
	report := changed("p1:r1", reportRequest(t, "slow on bus"))
	half := len(report.body) / 2
	body, upload := io.Pipe()
	t.Cleanup(func() { _ = upload.Close() })
	slow := e.newRequest(report, body)
	replies := make(chan sentReply, 1)
	var group sync.WaitGroup
	group.Go(func() { replies <- e.roundTrip(slow) })
	e.write(upload, report.body[:half])
	e.awaitStaging()

	quick := e.sendAtOnce(report, 1)
	e.write(upload, report.body[half:])
	require.NoError(t, upload.Close(), "expected the upload to close")
	late := e.received(replies)
	group.Wait()

	e.requireEachJSON(`{"id":"r1"}`, quick, 200)
	e.requireJSON(`{"id":"r1"}`, late, 200)
	require.Len(t, e.logged(), 1, "expected one report line")
	e.requireReportFolders("r1")
}

func TestServer_a_logged_line_carries_the_change_id_and_its_format_only_when_the_header_was_sent(t *testing.T) {
	answered := []request{answerRequest("c1", "yes")}
	report := func(data map[string]any) map[string]any {
		maps.Copy(data, wantLine("r1", "slow on bus"))
		return data
	}
	asked := decodeMap(t, `{"format":"kind","project":"/work/shop","source":"story-1","kind":"story","briefing":"`+briefing+`","asks":[{"id":"c3","question":"Which disk?","options":["8080","9090"],`+
		`"recommendation":"Use 8080","why":"It is free on every machine.","details":[{"title":"Today","body":"We log everything at info."}]}]}`)
	ownMark := withdrawRequest(`{"cards":["c1"],"change":"k9","format":"change"}`)
	tests := []struct {
		name  string
		state []request
		send  request
		want  map[string]any
		// format is the line's format when the header was sent.
		format string
	}{
		{"an answer", nil, answerRequest("c1", "yes"), map[string]any{"card": "c1", "answer": "yes"}, "change"},
		{"a later", nil, laterRequest("c1"), map[string]any{"card": "c1"}, "change"},
		{"an undo", answered, undoRequest(""), map[string]any{"card": "c1"}, "change"},
		{"a send", answered, sendRequest("s1"), map[string]any{"session": "s1", "batch": "b1", "format": "answers",
			"answers": []any{map[string]any{"card": "c1", "answer": "yes", "reply": "yes"}}}, "answers-change"},
		{"a report", nil, reportRequest(t, "slow on bus"), report(map[string]any{}), "page-commit-change"},
		{"asks", nil, asksRequest(okCall(okAsk("Which disk?"))), asked, "kind-change"},
		{"a withdraw whose body names a change", nil, ownMark, map[string]any{"cards": []any{"c1"}}, "change"},
	}
	for _, tt := range tests {
		t.Run(tt.name+" without the header", func(t *testing.T) {
			t.Parallel()
			e := twoCards(t)
			e.given(tt.state...)

			e.given(tt.send)

			require.Equal(t, tt.want, e.lastData(), "expected the line's data as it is with no change id")
		})
		t.Run(tt.name+" with the header", func(t *testing.T) {
			t.Parallel()
			e := twoCards(t)
			e.given(tt.state...)
			want := maps.Clone(tt.want)
			maps.Copy(want, map[string]any{"change": "p1:4", "format": tt.format})

			e.given(changed("p1:4", tt.send))

			require.Equal(t, want, e.lastData(), "expected the line's data with its change and format")
		})
	}
}

func TestServer_an_answer_sent_twice_without_the_header_is_logged_twice(t *testing.T) {
	t.Parallel()
	e := twoCards(t)

	e.given(answerRequest("c1", "yes"), answerRequest("c1", "yes"))

	require.Len(t, e.logged(), 4, "expected two asks and two answered lines")
}

func TestServer_accepts_a_change_id_of_1_to_80_of_its_characters(t *testing.T) {
	tests := []struct {
		name string
		id   string
	}{
		{"one character", "a"},
		{"80 characters", strings.Repeat("a", 80)},
		{"the ends of each range, a colon and a hyphen", "AZaz09:-"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := twoCards(t)

			got := e.exec(changed(tt.id, answerRequest("c1", "yes")))

			e.requireJSON(`{}`, got, 200)
			require.Len(t, e.loggedData(tt.id), 1, "expected the line to carry the id")
		})
	}
}

func TestServer_refuses_a_change_id_that_is_not_valid_and_logs_nothing(t *testing.T) {
	answered := []request{answerRequest("c1", "yes")}
	answer := answerRequest("c2", "yes")
	tests := []struct {
		name  string
		state []request
		send  request
		id    string
	}{
		{"an empty value", nil, answer, ""},
		{"81 characters", nil, answer, strings.Repeat("a", 81)},
		{"a space", nil, answer, "p1 4"},
		{"an underscore", nil, answer, "p1_4"},
		{"a dot", nil, answer, "p1.4"},
		{"a slash", nil, answer, "p1/4"},
		{"a semicolon", nil, answer, "p1;4"},
		{"an at sign", nil, answer, "p1@4"},
		{"a letter outside ASCII", nil, answer, "p1é"},
		{"on a later", nil, laterRequest("c1"), "p1_4"},
		{"on an undo", answered, undoRequest(""), "p1_4"},
		{"on a send", answered, sendRequest("s1"), "p1_4"},
		{"on a report", nil, reportRequest(t, "slow on bus"), "p1_4"},
		{"on asks", nil, asksRequest(okCall(okAsk("Which disk?"))), "p1_4"},
		{"on a withdraw", nil, withdrawRequest(`{"cards":["c1"]}`), "p1_4"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := twoCards(t)
			e.given(tt.state...)
			boardBefore, logBefore := e.board(), e.logged()

			got := e.exec(changed(tt.id, tt.send))

			e.requireJSON(`{"error":"Docket-Change is not valid"}`, got, 400)
			e.requireUnchanged(boardBefore, logBefore)
			e.requireReportFolders()
		})
	}
}

func TestServer_undo_naming_a_card_takes_back_only_the_last_change(t *testing.T) {
	t.Parallel()
	e := fresh(t)
	e.postCall(okCall(okAsk("q1"), okAsk("q2"), okAsk("q3"), okAsk("q4"), okAsk("q5"), okAsk("q6"), okAsk("q7")))
	e.given(answerRequest("c5", "yes"), answerRequest("c7", "yes"))
	boardBefore, logBefore := e.board(), e.logged()

	earlier := e.exec(undoRequest(`{"card":"c5"}`))
	boardAfter, logAfter := e.board(), e.logged()
	last := e.exec(undoRequest(`{"card":"c7"}`))

	e.requireJSON(`{"error":"thread c5 is not the last change; c7 is"}`, earlier, 409)
	require.Equal(t, boardBefore, boardAfter, "expected the board unchanged by the refused undo")
	require.Equal(t, logBefore, logAfter, "expected nothing logged by the refused undo")
	e.requireJSON(`{"card":"c7"}`, last, 200)
	require.Equal(t, map[string]any{"card": "c7"}, e.lastData(), "expected the undo of c7 to be logged")
}

// postedLine is an asks.posted line of the cards c1 and c2.
const postedLine = `{"seq":1,"at":"2026-12-17T10:00:00Z","session":"s1","action":"asks.posted","data":{"project":"/work/shop","source":"story-1","briefing":"b","asks":[` +
	`{"id":"c1","question":"q1","options":["8080","9090"],"recommendation":"r","why":"w","details":[]},` +
	`{"id":"c2","question":"q2","options":["8080","9090"],"recommendation":"r","why":"w","details":[]}]}}` + "\n"

// answeredLine is a card.answered line whose data is data.
func answeredLine(seq, data string) string {
	return `{"seq":` + seq + `,"at":"2026-12-17T10:00:00Z","session":"p1","action":"card.answered","data":` + data + `}` + "\n"
}

// statuses is the status of each card on the board, by id.
func (e *env) statuses() map[string]string {
	e.t.Helper()
	var board struct {
		Sessions []struct {
			Cards []struct {
				ID     string `json:"id"`
				Status string `json:"status"`
			} `json:"cards"`
		} `json:"sessions"`
	}
	require.NoError(e.t, json.Unmarshal([]byte(e.board().body), &board), "expected a JSON board")
	found := map[string]string{}
	for _, s := range board.Sessions {
		for _, c := range s.Cards {
			found[c.ID] = c.Status
		}
	}
	return found
}

func TestServer_starts_on_a_log_of_lines_from_before_and_after_the_change_format(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "log.jsonl")
	writeFile(t, path, postedLine+
		answeredLine("2", `{"card":"c1","answer":"yes"}`)+
		answeredLine("3", `{"card":"c2","answer":"yes","change":"p1:4","format":"change"}`))

	e := start(t, path)

	require.Equal(t, map[string]string{"c1": "answered", "c2": "answered"}, e.statuses(), "expected both cards answered")
}

func TestServer_New_refuses_a_line_of_a_format_it_does_not_know(t *testing.T) {
	line := func(action, data string) string {
		return `{"seq":3,"at":"2026-12-17T10:00:00Z","session":"p1","action":"` + action + `","data":` + data + `}` + "\n"
	}
	tests := []struct {
		name string
		line string
	}{
		{"an answered line", line("card.answered", `{"card":"c2","answer":"yes","change":"p1:4","format":"later-format"}`)},
		{"an answered line naming the format of asks", line("card.answered", `{"card":"c2","answer":"yes","format":"kind"}`)},
		{"an answered line naming the format of reports", line("card.answered", `{"card":"c2","answer":"yes","pageCommit":"abc123","format":"page-commit"}`)},
		{"an answered line naming the format of reports with a change", line("card.answered", `{"card":"c2","answer":"yes","pageCommit":"abc123","change":"p1:4","format":"page-commit-change"}`)},
		{"a later line", line("card.later", `{"card":"c2","change":"p1:4","format":"later-format"}`)},
		{"an undone line", line("card.undone", `{"card":"c1","change":"p1:4","format":"later-format"}`)},
		{"a sent line", line("session.sent", `{"session":"s1","batch":"b1","change":"p1:4","format":"later-format"}`)},
		{"a report line", line("report.filed", `{"id":"r1","text":"look","build":"abc123","attachments":[],"page":"folder","change":"p1:4","format":"later-format"}`)},
		{"a report line naming the format of asks", line("report.filed", `{"id":"r2","page":"folder","format":"kind"}`)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			path := filepath.Join(dir, "log.jsonl")
			writeFile(t, path, postedLine+answeredLine("2", `{"card":"c1","answer":"yes"}`)+tt.line)
			l, err := log.Open(path, func(int, int) {})
			require.NoError(t, err, "expected the log to open")

			_, err = server.New(l, &testClock{}, docketURL, filepath.Join(dir, "reports"), pathBd, pathGit, noRex, http.DefaultClient, server.WithBuild(reportBuild))

			requireErrorPrefix(t, err, "cannot read log line 3:")
		})
	}
}

func requireErrorPrefix(t *testing.T, err error, prefix string) {
	t.Helper()
	require.Error(t, err, "expected an error beginning %q", prefix)
	require.True(t, strings.HasPrefix(err.Error(), prefix), "expected an error beginning %q, got %v", prefix, err)
}

// changeSeq sends the change r, requires it to succeed and returns the reply's
// Docket-Seq.
func (e *env) changeSeq(r request) string {
	e.t.Helper()
	res, err := e.srv.Client().Do(e.newRequest(r, strings.NewReader(r.body)))
	require.NoError(e.t, err, "expected the change %s to be answered", r.path)
	defer func() { _ = res.Body.Close() }()
	require.Equal(e.t, 200, res.StatusCode, "expected the change %s to succeed", r.path)
	return res.Header.Get("Docket-Seq")
}

// Another change is logged before the resend, so the resend's seq has to come
// from the first one's own line.
func TestServer_a_change_reply_carries_the_seq_of_its_log_line_on_a_resend_too(t *testing.T) {
	answered := []request{answerRequest("c1", "yes")}
	tests := []struct {
		name  string
		state []request
		send  request
		want  string
	}{
		{"an answer", nil, answerRequest("c1", "yes"), "3"},
		{"a later", nil, laterRequest("c1"), "3"},
		{"an undo", answered, undoRequest(""), "4"},
		{"a send", answered, sendRequest("s1"), "4"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := twoCards(t)
			e.given(tt.state...)

			first := e.changeSeq(changed("p1:4", tt.send))
			e.given(answerRequest("c2", "yes"))
			resent := e.changeSeq(changed("p1:4", tt.send))

			require.Equal(t, []string{tt.want, tt.want}, []string{first, resent}, "expected Docket-Seq of the first reply and of the resend")
		})
	}
}

func TestServer_New_refuses_a_status_line_whose_standing_it_cannot_decode_naming_the_line(t *testing.T) {
	t.Parallel()
	status := `{"seq":3,"at":"2026-12-17T10:00:00Z","session":"s1","action":"status","data":{"unit":"dk-9","project":7}}` + "\n"

	err := refusedStart(t, postedLine+answeredLine("2", `{"card":"c1","answer":"yes"}`)+status)

	require.ErrorContains(t, err, "cannot read log line 3:", "expected New to refuse the line by its number")
	require.ErrorContains(t, err, "project", "expected the reason to name the field that cannot be decoded")
}
