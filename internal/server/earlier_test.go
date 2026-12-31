// GET /api/threads/{id}: the whole of one card, held by the board or else read
// from the closed log files. Which files are closed ones, and their order, is
// the unit test of ClosedFiles in internal/log.

package server_test

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func (e *env) earlier(id string) reply {
	e.t.Helper()
	return e.do("GET", "/api/threads/"+id, "", "")
}

// boardCard is the card as GET /api/snapshot has it, without its status and answer.
func (e *env) boardCard(id string) map[string]any {
	e.t.Helper()
	var board struct {
		Sessions []struct {
			Cards []map[string]any `json:"cards"`
		} `json:"sessions"`
	}
	require.NoError(e.t, json.Unmarshal([]byte(e.board().body), &board), "expected a JSON board")
	for _, s := range board.Sessions {
		for _, c := range s.Cards {
			if c["id"] == id {
				delete(c, "status")
				delete(c, "answer")
				return c
			}
		}
	}
	require.FailNow(e.t, "expected the board to hold the card", "no card %s", id)
	return nil
}

func (e *env) requireCard(want map[string]any, got reply) {
	e.t.Helper()
	require.Equal(e.t, 200, got.status, "expected the card, got body %s", got.body)
	require.Equal(e.t, want, decodeMap(e.t, got.body), "expected the whole card with no status and no answer")
}

// richCall asks one card with marked-up texts and a detail of an option.
func richCall(question string, change ...func(*ask)) call {
	a := okAsk(question).with(func(a *ask) {
		a.Why = "It is `free` on **every** machine."
		a.Details = []detail{{Title: "Today", Body: "We use **4747**."}, {Title: "Nine", Body: "- taken\n- often", Option: "9090"}}
	})
	for _, c := range change {
		c(&a)
	}
	return okCall(a).with(func(c *call) { c.Briefing = "The server **needs** a port" })
}

func TestServer_a_held_card_is_replied_whole_with_no_status_and_no_answer(t *testing.T) {
	t.Parallel()
	first := asksRequest(richCall("Which port?"))
	followUp := asksRequest(richCall("Which host?", following("c1")))
	picked := answerRequest("c1", "9090")
	cases := []struct {
		name  string
		state []request
		card  string
	}{
		{"an open card", []request{first}, "c1"},
		{"a sent card", []request{first, picked, sendRequest("s1")}, "c1"},
		{"a withdrawn card", []request{first, picked, withdrawRequest(`{"cards":["c1"]}`)}, "c1"},
		{"a follow-up of an open card", []request{first, followUp}, "c2"},
		{"a follow-up of a sent card", []request{first, picked, sendRequest("s1"), followUp}, "c2"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e := fresh(t)
			e.given(c.state...)
			// A held card needs no file, so this one is not reached.
			writeFile(t, filepath.Join(filepath.Dir(e.path), closedName), "not a line\n")
			want, linesBefore := e.boardCard(c.card), e.logged()

			got := e.earlier(c.card)

			e.requireCard(want, got)
			require.Equal(t, linesBefore, e.logged(), "expected the read to write no line")
		})
	}
}

func TestServer_a_card_from_a_closed_file_is_replied_as_it_was_with_and_without_a_restart(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		after func(*env) *env
	}{
		{"by the server that started the new file", func(e *env) *env { return e }},
		{"by a restarted server", func(e *env) *env { return e.restartDaily() }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e := freshDaily(t)
			e.given(asksRequest(richCall("Which port?")), answerRequest("c1", "9090"), sendRequest("s1"))
			want := e.boardCard("c1")
			e.startNewFile()
			e = c.after(e)
			require.NotContains(t, e.quotes(), "c1", "expected the board not to hold c1")
			linesBefore := e.logged()

			got := e.earlier("c1")

			e.requireCard(want, got)
			require.Equal(t, linesBefore, e.logged(), "expected the read to write no line")
		})
	}
}

// startOnClosed starts a server that has given the ids c1 to c6, holds none of
// their cards and has the closed files, by name.
func startOnClosed(t *testing.T, files map[string]string) *env {
	t.Helper()
	path := datedLog(t, headRow(`"card":"c6",`))
	for name, content := range files {
		writeFile(t, filepath.Join(filepath.Dir(path), name), content)
	}
	return start(t, path)
}

// linkClosed makes the closed name a symlink to the target.
func (e *env) linkClosed(name, target string) {
	e.t.Helper()
	require.NoError(e.t, os.Symlink(target, filepath.Join(filepath.Dir(e.path), name)), "expected the link %s to be made", name)
}

// linkDeleted makes each closed name a symlink to a file that is not there.
func (e *env) linkDeleted(names ...string) {
	e.t.Helper()
	for _, name := range names {
		e.linkClosed(name, "deleted")
	}
}

const (
	olderName = "log-2026-03-08.jsonl"
	// plainDoc is the doc of the text b.
	plainDoc = `[{"kind":"paragraph","inlines":[{"kind":"text","text":"b"}]}]`
	whyDoc   = `[{"kind":"paragraph","inlines":[{"kind":"text","text":"w"}]}]`
)

// closedCard is the reply for a card of postedLine or askLine, with the id,
// question and kind and the extra members.
func closedCard(id, question, kind, extra string) string {
	return `{"id":"` + id + `","source":"story-1","briefing":"b","briefingDoc":` + plainDoc + `,"kind":"` + kind + `",` +
		`"question":"` + question + `","options":["8080","9090"],"recommendation":"r","why":"w","whyDoc":` + whyDoc + `,"details":[]` + extra + `}`
}

func TestServer_reads_a_card_from_a_closed_line_with_a_name_twice_and_a_byte_that_is_not_UTF_8(t *testing.T) {
	t.Parallel()
	line := strings.Replace(strings.Replace(postedLine, `"briefing":"b"`, `"briefing":"older","briefing":"b"`, 1), `"q1"`, "\"q\xff\"", 1)
	e := startOnClosed(t, map[string]string{closedName: line})

	got := e.earlier("c1")

	e.requireJSON(closedCard("c1", "q\uFFFD", "", ""), got, 200)
}

func TestServer_reads_a_card_of_every_line_format_from_a_closed_file(t *testing.T) {
	t.Parallel()
	blocksLine := strings.Replace(postedLine, `"briefing":"b"`, `"blocks":"b"`, 1)
	// Lines from before dk-5lb.33 hold a report's whole page.
	longLine := `{"seq":1,"at":"2026-12-17T10:00:00Z","session":"p1","action":"report.filed","data":{"id":"r1","page":"` + strings.Repeat("x", 1<<20) + `"}}` + "\n"
	kind := `"format":"kind","kind":"bug"`
	followsKind := `"format":"kind-follows","kind":"bug"`
	quoted := func(card string) string {
		return `,"follows":{"card":"` + card + `","question":"q9","answer":"one"}`
	}
	cases := []struct {
		name string
		file string
		card string
		want string
	}{
		{"no format and no kind", postedLine, "c2", closedCard("c2", "q2", "", "")},
		{"the briefing named blocks", blocksLine, "c1", closedCard("c1", "q1", "", "")},
		{"a long line before the card's", longLine + kindLine("2", "c3", kind), "c3", closedCard("c3", "q", "bug", "")},
		{"the quote the ask's line holds",
			askLine("1", "c5", `"format":"kind-change-follows","kind":"bug","change":"k1"`, `,"follows":"c9","quoted":{"question":"q9","answer":"one"}`),
			"c5", closedCard("c5", "q", "bug", quoted("c9"))},
		{"no quote and the card followed in the file",
			postedLine + askLine("2", "c4", followsKind, `,"follows":"c2"`) + answeredLine("3", `{"card":"c2","answer":"yes"}`),
			"c4", closedCard("c4", "q", "bug", `,"follows":{"card":"c2","question":"q2","answer":""}`)},
		{"no quote and the card followed not in the file",
			askLine("1", "c4", followsKind, `,"follows":"c2"`),
			"c4", closedCard("c4", "q", "bug", "")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e := startOnClosed(t, map[string]string{closedName: c.file})

			got := e.earlier(c.card)

			e.requireCard(decodeMap(t, c.want), got)
		})
	}
}

func TestServer_reads_closed_files_newest_first_until_one_holds_the_card(t *testing.T) {
	t.Parallel()
	other := kindLine("3", "c3", `"format":"kind","kind":"bug"`)
	cases := []struct {
		name  string
		files map[string]string
		// gone is the closed name of a file deleted before it is read.
		gone []string
	}{
		{"an older file that cannot be read is not reached", map[string]string{closedName: postedLine, olderName: "not a line\n"}, nil},
		{"an older file holds it and the newer does not", map[string]string{closedName: other, olderName: postedLine}, nil},
		{"a newer file is gone when it is read", map[string]string{olderName: postedLine}, []string{closedName}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e := startOnClosed(t, c.files)
			e.linkDeleted(c.gone...)

			got := e.earlier("c1")

			e.requireCard(decodeMap(t, closedCard("c1", "q1", "", "")), got)
		})
	}
}

func TestServer_replies_404_for_a_card_it_does_not_hold_and_no_closed_file_has(t *testing.T) {
	t.Parallel()
	gone := func(id string) string { return "thread " + id + " is no longer in docket's log files" }
	cases := []struct {
		name  string
		files map[string]string
		id    string
		want  string
	}{
		{"a given id and no closed file", nil, "c1", gone("c1")},
		{"the last id given, in no closed file", map[string]string{closedName: postedLine}, "c6", gone("c6")},
		{"the first id never given", map[string]string{closedName: postedLine}, "c7", "unknown thread c7"},
		{"an id far past the last", nil, "c999", "unknown thread c999"},
		{"a malformed id", nil, "x1", "unknown thread x1"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e := startOnClosed(t, c.files)

			got := e.earlier(c.id)

			e.requireJSON(`{"error":"`+c.want+`"}`, got, 404)
		})
	}
}

func TestServer_a_card_only_a_vanished_closed_file_named_is_no_longer_in_the_log_files(t *testing.T) {
	t.Parallel()
	e := startOnClosed(t, nil)
	e.linkClosed(closedName, "deleted")

	got := e.earlier("c1")

	e.requireJSON(`{"error":"thread c1 is no longer in docket's log files"}`, got, 404)
}

func TestServer_replies_500_naming_a_closed_file_it_has_to_read_and_cannot(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		make func(e *env)
	}{
		{"a line that is not JSON", func(e *env) {
			writeFile(e.t, filepath.Join(filepath.Dir(e.path), closedName), "not a line\n")
		}},
		{"a name that leads to a folder", func(e *env) { e.linkClosed(closedName, ".") }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e := startOnClosed(t, map[string]string{olderName: postedLine})
			c.make(e)

			got := e.earlier("c1")

			require.Contains(t, e.errorText(got, 500), closedName, "expected the error to name the file")
		})
	}
}

func TestServer_answers_the_board_while_it_reads_a_closed_file(t *testing.T) {
	t.Parallel()
	e := startOnClosed(t, nil)
	pipe := filepath.Join(filepath.Dir(e.path), closedName)
	require.NoError(t, syscall.Mkfifo(pipe, 0o600), "expected the pipe to be made")
	var (
		group  sync.WaitGroup
		got    reply
		gotErr error
	)
	group.Go(func() { got, gotErr = e.tryExec(jsonRequest("GET", "/api/threads/c1", "", "")) })
	// Opening the pipe to write succeeds once the server has it open to read,
	// and the read then lasts until the writer closes.
	var writer *os.File
	require.Eventually(t, func() bool {
		f, err := os.OpenFile(pipe, os.O_WRONLY|syscall.O_NONBLOCK, 0)
		writer = f
		return err == nil
	}, 5*time.Second, 5*time.Millisecond, "expected GET /api/threads/c1 to read the closed file")
	t.Cleanup(func() { _ = writer.Close() })
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, e.srv.URL+"/api/snapshot", nil)
	require.NoError(t, err, "expected a request for the board")

	res, err := e.srv.Client().Do(req)

	require.NoError(t, err, "expected GET /api/snapshot to be answered during the read")
	require.NoError(t, res.Body.Close(), "expected the board's body to close")
	require.NoError(t, writer.Close(), "expected the pipe to close")
	group.Wait()
	require.NoError(t, gotErr, "expected GET /api/threads/c1 to be answered")
	e.requireJSON(`{"error":"thread c1 is no longer in docket's log files"}`, got, 404)
}
