// The black-box test of the feed is the story's browser test, which posts an
// entry, marks it read and reloads. Each test here is one
// server rule of POST /api/feed, of marking an entry read, of the board's feed or
// of starting docket on what keeps it. What feed.json holds after each line is in
// internal/things.

package server_test

import (
	"encoding/json/v2"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/server"
)

const (
	entryTitle = "Landed shop-12 on main"
	entryText  = "All green."
)

// entryBody is the body of a post of the session's entry.
func entryBody(session, project, title, text string) string {
	return mustJSONString(map[string]string{"session": session, "project": project, "title": title, "text": text})
}

// entryRequest is the mod's call for the session, with no change id for "".
func entryRequest(change, session string) request {
	r := jsonRequest("POST", "/api/feed", "", entryBody(session, "/work/shop", entryTitle, entryText))
	if change == "" {
		return r
	}
	return changed(change, r)
}

// readRequest is page p1 marking the entry read.
func readRequest(change, id string) request {
	return changed(change, pageRequest("/api/feed/"+id+"/read", ""))
}

// postedEntry puts an entry of s1 on the feed, which is to get the id.
func (e *env) postedEntry(id string) {
	e.t.Helper()
	e.requireJSON(`{"id":"`+id+`"}`, e.exec(entryRequest("", "s1")), 200)
}

// feedAt is the feed of the board at path.
func (e *env) feedAt(path string) []map[string]any {
	e.t.Helper()
	got := e.do("GET", path, "", "")
	require.Equal(e.t, 200, got.status, "expected a board from %s, got %q", path, got.body)
	var b struct {
		Feed []map[string]any `json:"feed"`
	}
	require.NoError(e.t, json.Unmarshal([]byte(got.body), &b), "expected a JSON board from %s, got %q", path, got.body)
	return b.Feed
}

// feedIDs is the ids of the entries on the feed, in their order.
func (e *env) feedIDs() []string {
	e.t.Helper()
	ids := []string{}
	for _, entry := range e.feedAt("/api/snapshot") {
		id, ok := entry["id"].(string)
		require.True(e.t, ok, "expected each entry to have an id, got %v", entry)
		ids = append(ids, id)
	}
	return ids
}

func TestServer_an_entry_is_answered_with_its_id_and_logged_with_its_data_under_its_session(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		rows   []row
		change string
		want   map[string]any
	}{
		{"of a session with no name, sent with no change id", otherRows(1), "",
			map[string]any{"id": "f1", "project": "/work/shop", "name": "", "title": entryTitle, "text": entryText}},
		{"of a named session, sent with a change id", []row{{"s1", "session.named", `{"name":"Fix fonts"}`}}, "s1:1",
			map[string]any{"change": "s1:1", "id": "f1", "project": "/work/shop", "name": "Fix fonts", "title": entryTitle, "text": entryText}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := start(t, datedLog(t, tt.rows...))

			got := e.exec(entryRequest(tt.change, "s1"))

			e.requireJSON(`{"id":"f1"}`, got, 200)
			lines := e.logged()
			require.Len(t, lines, 2, "expected one line for the entry")
			require.Equal(t, []string{"s1", "feed.posted"}, []string{lines[1].Session, lines[1].Action}, "expected the line tagged with the session")
			require.Equal(t, tt.want, e.lastData(), "expected the line's data")
		})
	}
}

func TestServer_takes_an_entry_of_a_session_that_is_gone(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		gone row
	}{
		{"the owner removed it", row{"p1", "session.removed", `{"session":"s1"}`}},
		{"it has ended", row{"s1", "session.ended", `{}`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := start(t, datedLog(t, askRow("c1"), tt.gone))

			got := e.exec(entryRequest("", "s1"))

			e.requireJSON(`{"id":"f1"}`, got, 200)
			require.Equal(t, []string{"f1"}, e.feedIDs(), "expected the entry on the feed")
		})
	}
}

func TestServer_an_entry_sent_again_is_held_once_and_answered_as_the_first(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		between func(e *env) *env
	}{
		{"sent again at once", func(e *env) *env { return e }},
		{"after a docket restart", func(e *env) *env { return e.restartDaily() }},
		{"after a new log file and a restart", func(e *env) *env {
			e.startNewFile()
			return e.restartDaily()
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := freshDaily(t)
			first := e.exec(entryRequest("s1:1", "s1"))
			e = tt.between(e)
			lines := e.logged()

			got := e.exec(entryRequest("s1:1", "s1"))

			e.requireJSON(`{"id":"f1"}`, first, 200)
			require.Equal(t, first, got, "expected the first reply")
			require.Equal(t, lines, e.logged(), "expected nothing logged")
			require.Equal(t, []string{"f1"}, e.feedIDs(), "expected the entry once")
		})
	}
}

func TestServer_refuses_an_entry_that_is_not_well_formed(t *testing.T) {
	t.Parallel()
	const badSession = "session must be 1 to 128 letters, digits, dots, underscores or hyphens"
	body := func(title, text string) string { return entryBody("s1", "/work/shop", title, text) }
	asJSON := map[string]string{"Content-Type": "application/json"}
	tests := []struct {
		name    string
		headers map[string]string
		body    string
		status  int
		want    string
	}{
		{"not posted as JSON", map[string]string{"Content-Type": "text/plain"}, body("Landed", "Done"), 415, "Content-Type must be application/json"},
		{"a change id that is not one", map[string]string{"Content-Type": "application/json", changeHeader: "a b"}, body("Landed", "Done"), 400, "Docket-Change is not valid"},
		{"a body that is not JSON", asJSON, `{"title":`, 400, "invalid JSON"},
		{"no session", asJSON, entryBody("", "/work/shop", "Landed", "Done"), 400, badSession},
		{"a session id that is not one", asJSON, entryBody("a b", "/work/shop", "Landed", "Done"), 400, badSession},
		{"an empty project", asJSON, entryBody("s1", "", "Landed", "Done"), 400, "project is empty"},
		{"a project of 1001 bytes", asJSON, entryBody("s1", "/"+strings.Repeat("a", 1000), "Landed", "Done"), 400, "project is 1001 bytes; the limit is 1000."},
		{"no title", asJSON, `{"session":"s1","project":"/work/shop","text":"Done"}`, 400, "title must not be blank"},
		{"a title of white space", asJSON, body(" \t ", "Done"), 400, "title must not be blank"},
		{"a title of two lines", asJSON, body("Landed\nshop-12", "Done"), 400, "title must not contain control characters such as line breaks or tabs."},
		{"a title of 201 bytes", asJSON, body(strings.Repeat("é", 100)+"a", "Done"), 400, "title is 201 bytes; the limit is 200."},
		{"no text", asJSON, `{"session":"s1","project":"/work/shop","title":"Landed"}`, 400, "text must not be blank"},
		{"a text of white space", asJSON, body("Landed", " \n "), 400, "text must not be blank"},
		{"a text of 20,001 bytes", asJSON, body("Landed", strings.Repeat("a", 20001)), 400, "text is 20001 bytes; the limit is 20000."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := fresh(t)

			got := e.exec(request{method: "POST", path: "/api/feed", headers: tt.headers, body: tt.body})

			e.requireRefused(got, tt.status, tt.want)
			require.Empty(t, e.logged(), "expected nothing logged")
		})
	}
}

func TestServer_takes_an_entry_with_each_field_at_its_byte_limit(t *testing.T) {
	t.Parallel()
	e := fresh(t)
	body := entryBody("s1", "/"+strings.Repeat("a", 999), strings.Repeat("é", 100), strings.Repeat("é", 10000))

	got := e.do("POST", "/api/feed", "", body)

	e.requireJSON(`{"id":"f1"}`, got, 200)
}

// The second session posts from a worktree, has no name and says markdown in
// both fields; the first is renamed after it posted, then ends and is removed.
const feedLog = `{"seq":1,"at":"2026-12-25T23:00:00Z","session":"s1","action":"session.named","data":{"name":"Fix fonts"}}
{"seq":2,"at":"2026-12-25T23:59:00Z","session":"s1","action":"feed.posted","data":{"id":"f1","project":"/w/shop","name":"Fix fonts","title":"Landed shop-12 on main","text":"All green."}}
{"seq":3,"at":"2026-12-26T09:00:00Z","session":"s1","action":"session.named","data":{"name":"Other"}}
{"seq":4,"at":"2026-12-26T10:00:00Z","session":"s1","action":"session.ended","data":{}}
{"seq":5,"at":"2026-12-26T10:01:00Z","session":"p1","action":"session.removed","data":{"session":"s1"}}
{"seq":6,"at":"2026-12-27T14:43:00Z","session":"s2","action":"feed.posted","data":{"id":"f2","project":"/w/blog/.claude/worktrees/agent-1","name":"","title":"Landed **blog-3**","text":"**20 px** headings"}}
`

func TestServer_the_board_holds_the_unread_entries_oldest_first(t *testing.T) {
	t.Parallel()
	const want = `[
		{"id":"f1","at":1798243140000,"session":"s1","name":"Fix fonts","project":"/w/shop","projectName":"shop","title":"Landed shop-12 on main",
		"titleDoc":[{"kind":"paragraph","inlines":[{"kind":"text","text":"Landed shop-12 on main"}]}],
		"doc":[{"kind":"paragraph","inlines":[{"kind":"text","text":"All green."}]}]},
		{"id":"f2","at":1798382580000,"session":"s2","name":"","project":"/w/blog/.claude/worktrees/agent-1","projectName":"blog","title":"Landed **blog-3**",
		"titleDoc":[{"kind":"paragraph","inlines":[{"kind":"text","text":"Landed **blog-3**"}]}],
		"doc":[{"kind":"paragraph","inlines":[{"kind":"strong","inlines":[{"kind":"text","text":"20 px"}]},{"kind":"text","text":" headings"}]}]}]`
	tests := []struct {
		name, path string
	}{
		{"in a first load", "/api/snapshot"},
		{"in a changes reply with nothing new", "/api/snapshot?since=6"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "log.jsonl")
			writeFile(t, path, feedLog)
			e := start(t, path)

			got := e.feedAt(tt.path)

			require.JSONEq(t, want, mustJSONString(got), "expected the feed of %s", tt.path)
		})
	}
}

func TestServer_the_board_tag_changes_when_the_feed_does(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		change request
	}{
		{"an entry posted", entryRequest("", "s1")},
		{"an entry marked read", readRequest("p1:1", "f1")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := fresh(t)
			e.postedEntry("f1")
			before := e.getBoard("", "")
			e.given(tt.change)

			got := e.getBoard("", before.etag)

			require.Equal(t, 200, got.status, "expected the board again for the tag from before")
			require.NotEqual(t, before.etag, got.etag, "expected a new tag")
		})
	}
}

func TestServer_marking_an_entry_read_takes_it_off_the_feed_and_logs_a_line_of_the_page(t *testing.T) {
	t.Parallel()
	e := fresh(t)
	e.postedEntry("f1")
	e.postedEntry("f2")

	got := e.exec(readRequest("p1:1", "f1"))

	e.requireJSON(`{}`, got, 200)
	lines := e.logged()
	require.Len(t, lines, 3, "expected one line for the read")
	require.Equal(t, []string{"p1", "feed.read"}, []string{lines[2].Session, lines[2].Action}, "expected the line tagged with the page")
	require.Equal(t, map[string]any{"change": "p1:1", "id": "f1"}, e.lastData(), "expected the line's data")
	require.Equal(t, []string{"f2"}, e.feedIDs(), "expected only the other entry left")
}

func TestServer_a_read_sent_again_is_logged_once_and_answered_as_the_first(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		between func(e *env) *env
	}{
		{"sent again at once", func(e *env) *env { return e }},
		{"after a docket restart", func(e *env) *env { return e.restart() }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := fresh(t)
			e.postedEntry("f1")
			firstSeq := e.changeSeq(readRequest("p1:1", "f1"))
			e = tt.between(e)
			lines := e.logged()

			seq := e.changeSeq(readRequest("p1:1", "f1"))

			require.Equal(t, []string{"2", "2"}, []string{firstSeq, seq}, "expected the Docket-Seq of the read's line both times")
			require.Equal(t, lines, e.logged(), "expected nothing logged")
			require.Empty(t, e.feedIDs(), "expected the entry gone")
		})
	}
}

func TestServer_refuses_a_read_it_cannot_take(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		request request
		status  int
		want    string
	}{
		{"an id never given", readRequest("p1:2", "f9"), 404, "unknown entry f9"},
		{"an entry another page has read", readRequest("p2:1", "f1"), 404, "unknown entry f1"},
		{"no page named", request{method: "POST", path: "/api/feed/f2/read", headers: map[string]string{changeHeader: "p1:2"}}, 400, "missing Docket-Page header"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := fresh(t)
			e.postedEntry("f1")
			e.postedEntry("f2")
			e.given(readRequest("p1:1", "f1"))
			lines := e.logged()

			got := e.exec(tt.request)

			e.requireJSON(`{"error":"`+tt.want+`"}`, got, tt.status)
			require.Equal(t, lines, e.logged(), "expected nothing logged")
		})
	}
}

func TestServer_an_entry_sends_no_push_notification(t *testing.T) {
	t.Parallel()
	e, p := notifying(t)
	e.turnOn("p1:1", p.device(t, "phone"))

	e.postedEntry("f1")

	p.requireQuiet(t)
}

// postEntries puts an entry of each session on the feed.
func (e *env) postEntries(sessions ...string) {
	e.t.Helper()
	for _, session := range sessions {
		got := e.exec(entryRequest("", session))
		require.Equal(e.t, 200, got.status, "expected the entry of %s to be taken, got %s", session, got.body)
	}
}

// besideFeed is the board a page loads, without the feed and the seq.
func (e *env) besideFeed() map[string]any {
	e.t.Helper()
	shown := e.visible()
	delete(shown, "feed")
	delete(shown, "seq")
	return shown
}

// everyRow has sessions that are idle, waiting, removed, landing and landed.
func TestServer_an_entry_changes_nothing_else_on_the_board(t *testing.T) {
	t.Parallel()
	e := start(t, datedLog(t, everyRow()...))
	want := e.besideFeed()

	e.postEntries("s1", "s2", "s3", "s8", "s9", "s11", "s14")

	require.Equal(t, want, e.besideFeed(), "expected threads, lands and what each session does as before")
}

func TestServer_knows_the_project_folder_of_an_entry_as_that_of_an_ask(t *testing.T) {
	t.Parallel()
	b := startBead(t, "")
	shop := b.project("shop", "sh")
	b.bead(shop, "sh-1", "Fix fonts")

	b.requireJSON(`{"id":"f1"}`, b.do("POST", "/api/feed", "", entryBody("s1", shop, "Landed sh-1", entryText)), 200)

	b.awaitPrefixes("sh")
	require.Equal(t, http.StatusOK, b.do("GET", "/api/beads/sh-1", "", "").status, "expected the entry's bead to be found")
}

func TestServer_the_page_at_feed_is_the_board_shell_with_the_feed_view(t *testing.T) {
	t.Parallel()
	e := fresh(t)

	got := e.do("GET", "/feed", "", "")

	require.Equal(t, 200, got.status, "expected the shell to be served, got body %s", got.body)
	require.Equal(t, []bool{true, true, true}, []bool{pageFlag.MatchString(got.body), strings.Contains(got.body, `view: "feed"`), strings.Contains(got.body, `feed: "/feed"`)},
		"expected a page id, the feed view in the flags and the feed's path among the screens")
}

func TestServer_the_feed_and_its_numbering_outlive_a_log_file(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		read []request
		want []string
		next string
	}{
		{"with an entry unread", []request{readRequest("p1:1", "f1")}, []string{"f2"}, "f3"},
		{"with every entry read", []request{readRequest("p1:1", "f1"), readRequest("p1:2", "f2")}, []string{}, "f3"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := freshDaily(t)
			e.postedEntry("f1")
			e.postedEntry("f2")
			e.given(tt.read...)
			want := e.feedAt("/api/snapshot")
			e.startNewFile()
			e.srv.Close()
			removeAny(t, filepath.Dir(e.path), []string{"log-*.jsonl"})

			got := e.restartDaily()

			require.Equal(t, tt.want, got.feedIDs(), "expected the unread entries")
			require.Equal(t, want, got.feedAt("/api/snapshot"), "expected each entry as before")
			got.postedEntry(tt.next)
		})
	}
}

// A docket from before the feed wrote no feed.json.
func TestServer_starts_silently_with_an_empty_feed_on_state_from_before_it(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// newFile says that docket has gone on in a second log file.
		newFile bool
	}{
		{"in the first log file", false},
		{"on a copy without feed.json and no older log file", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := freshDaily(t)
			e.post("s1", "story-1", "Which port?")
			e.requireOK(e.withdraw("s1", `["c1"]`))
			e.startNewFileWhen(tt.newFile)
			e.srv.Close()
			folder := filepath.Dir(e.path)
			removeAny(t, folder, []string{"projection/feed.json", "log.from-*/feed.json", "log-*.jsonl"})
			stderr := &syncBuffer{}

			got := e.restartDaily(server.WithStderr(stderr))
			empty := got.feedIDs()
			got.postedEntry("f1")
			got = got.restartDaily(server.WithStderr(stderr))
			restarted := got.feedIDs()
			got.startNewFile()
			got = got.restartDaily(server.WithStderr(stderr))

			require.Empty(t, empty, "expected an empty feed")
			require.Equal(t, []string{"f1"}, restarted, "expected the entry after a restart")
			require.Equal(t, []string{"f1"}, got.feedIDs(), "expected the entry after a new log file")
			require.Empty(t, stderr.String(), "expected nothing told")
		})
	}
}

func TestServer_builds_a_feed_json_it_cannot_use_again_from_the_log(t *testing.T) {
	t.Parallel()
	const missing = "docket built its state files again from the log: feed.json is missing or empty\n"
	tests := []struct {
		name    string
		newFile bool
		// gone is what is removed from the log's folder, and text, unless gone
		// holds feed.json, what is put in its place.
		gone   []string
		text   string
		stderr string
	}{
		{"missing, with the copy holding it", true, []string{"projection/feed.json"}, "", missing},
		{"missing, with the copy gone and an older log file kept", true, []string{"projection/feed.json", "log.from-*"}, "", missing},
		{"missing in the first log file", false, []string{"projection/feed.json"}, "", missing},
		{"of zero bytes", true, nil, "", missing},
		{"cut off", true, nil, `{"format":2,"se`, "docket built its state files again from the log: feed.json is not whole JSON\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := freshDaily(t)
			e.postedEntry("f1")
			e.postedEntry("f2")
			e.given(readRequest("p1:1", "f1"))
			e.startNewFileWhen(tt.newFile)
			e.postedEntry("f3")
			want := e.feedAt("/api/snapshot")
			e.srv.Close()
			folder := filepath.Dir(e.path)
			damageFeed(t, folder, tt.gone, tt.text)
			stderr := &syncBuffer{}

			got := e.restartDaily(server.WithStderr(stderr))

			require.Equal(t, tt.stderr, stderr.String(), "expected stderr to say so")
			require.Equal(t, want, got.feedAt("/api/snapshot"), "expected the feed as before")
			got.postedEntry("f4")
		})
	}
}

// startNewFileWhen starts a new log file when told to.
func (e *env) startNewFileWhen(start bool) {
	e.t.Helper()
	if start {
		e.startNewFile()
	}
}

// damageFeed removes what gone matches from the folder, or with nothing in it
// puts text in place of feed.json.
func damageFeed(t *testing.T, folder string, gone []string, text string) {
	t.Helper()
	if len(gone) == 0 {
		replaceState(t, folder, "feed.json", text)
		return
	}
	remove(t, folder, gone)
}

// entryShown is who the board says each entry is from, and its title.
func (e *env) entryShown() [][]any {
	e.t.Helper()
	shown := [][]any{}
	for _, entry := range e.feedAt("/api/snapshot") {
		shown = append(shown, []any{entry["id"], entry["session"], entry["name"], entry["projectName"], entry["title"]})
	}
	return shown
}

// The words of each entry of docket's and the lines that take it off are in
// internal/feed.
func TestServer_a_landing_cut_short_is_on_the_feed_until_the_session_is_landed_again(t *testing.T) {
	t.Parallel()
	e, _ := landedEnv(t)
	lines := len(e.lines())

	e.ends("claude-1")
	ended, entries := e.newActions(lines), e.entryShown()
	e.reportsBack("claude-1")
	lines = len(e.lines())
	e.landed("claude-1")

	require.Equal(t, []string{"session.ended", "feed.noted"}, ended, "expected the entry's line right after the end")
	require.Equal(t, [][]any{{"f1", "claude-1", "", "docket", "claude-1 ended before its landing was finished"}}, entries, "expected the entry")
	require.Equal(t, []string{"land.requested", "land.typed", "feed.settled"}, e.newActions(lines), "expected the entry taken off by the land typed")
	require.Empty(t, e.feedIDs(), "expected the feed empty")
}

// firstAsk holds each send until both asks are on their way, and then has docket
// stop before the push service says it no longer knows the device.
type firstAsk struct {
	next   http.RoundTripper
	sent   *sync.WaitGroup
	before func()
}

func (f firstAsk) RoundTrip(r *http.Request) (*http.Response, error) {
	f.sent.Done()
	f.sent.Wait()
	f.before()
	return f.next.RoundTrip(r)
}

func TestServer_a_device_gone_for_two_asks_on_their_way_is_on_the_feed_once_though_docket_is_stopping(t *testing.T) {
	t.Parallel()
	p := newPushService(t)
	sent := &sync.WaitGroup{}
	// Each of the two asks goes to each of the two devices.
	sent.Add(4)
	ready, stop := make(chan struct{}), func() {}
	client := &http.Client{Transport: firstAsk{p.srv.Client().Transport, sent, func() { <-ready; stop() }}}
	e := startNotifying(t, filepath.Join(t.TempDir(), "log.jsonl"), p, withPush(client))
	phone := p.device(t, "phone")
	p.answer(phone, http.StatusGone)
	e.turnOn("p1:1", phone)
	e.turnOn("p1:2", p.device(t, "tablet"))
	e.ask("s1", "story-1", "Which port?")
	e.ask("s2", "story-2", "Which host?")

	stop = sync.OnceFunc(e.stopping)
	close(ready)

	require.Eventually(t, func() bool { return len(e.lines("notifications.forgotten")) == 2 }, 5*time.Second, 10*time.Millisecond, "expected both sends answered")
	require.Equal(t, [][]any{{"f1", "", "docket", "", "A device no longer gets notifications"}}, e.entryShown(), "expected one entry, of no session and no project")
	noted := e.lines("feed.noted")
	require.Len(t, noted, 1, "expected one line for the entry")
	require.Empty(t, noted[0].Session, "expected no session for a device")
}

// The session leaves the board with the line that ends it, which starts the new
// file.
func TestServer_an_entry_of_a_session_that_ends_as_a_new_log_file_starts_has_its_name_and_project(t *testing.T) {
	t.Parallel()
	e := startDaily(t, datedLog(t,
		row{"p1", "session.started", `{"token":"dk-1","window":"window:w1","project":"shop","dir":"/w/shop","mode":"auto","prompt":"Build it"}`},
		row{"s1", "session.linked", `{"tab":"dk-1"}`},
		row{"s1", "session.named", `{"name":"Fix fonts"}`},
		row{"s1", "land.requested", `{}`},
		row{"s1", "land.typed", `{}`},
	), &testClock{})
	e.clock.advance(aDayOn)

	e.requireJSON(`{}`, e.exec(endedRequest("s1")), 200)

	require.Contains(t, e.fileActions(), "log.opened", "expected a new log file")
	require.Equal(t, [][]any{{"f1", "s1", "Fix fonts", "shop", "Fix fonts ended before its landing was finished"}}, e.entryShown(), "expected the entry")
}

func TestServer_an_entry_that_cannot_be_logged_is_told_on_stderr_and_the_end_goes_on(t *testing.T) {
	t.Parallel()
	stderr := &syncBuffer{}
	e, _ := landedEnv(t, func(s *rexSetup) { s.stderr = stderr })
	lines := len(e.lines())
	e.log.onAppend = func() { e.log.fail, e.log.onAppend = true, nil }

	got := e.exec(endedRequest("claude-1"))

	e.requireJSON(`{}`, got, 200)
	require.Equal(t, []string{"session.ended"}, e.newActions(lines), "expected the end logged")
	require.Equal(t, "cannot log feed.noted: cannot write the log: disk full\n", stderr.String(), "expected one line on stderr")
}

// The owner's remove starts the new file, which the ended session does not go on
// into, so the board of then holds no time of its removal.
func TestServer_an_entry_is_off_the_feed_when_the_remove_of_its_session_starts_a_new_log_file(t *testing.T) {
	t.Parallel()
	e := startDaily(t, datedLog(t,
		row{"p1", "session.started", `{"token":"dk-1","window":"window:w1","project":"shop","dir":"/w/shop","mode":"auto","prompt":"Build it"}`},
		row{"s1", "session.linked", `{"tab":"dk-1"}`},
		row{"s1", "land.requested", `{}`},
		row{"s1", "land.typed", `{}`},
	), heldAt(time.Date(2026, 3, 10, 11, 0, 0, 0, time.UTC)))
	e.requireJSON(`{}`, e.exec(endedRequest("s1")), 200)
	ended := e.feedIDs()
	e.clock.hold(time.Date(2026, 3, 12, 11, 0, 0, 0, time.UTC))

	e.requireJSON(`{}`, e.exec(removeRequest("p1:9", "s1")), 200)

	require.Equal(t, []string{"f1"}, ended, "expected the entry of the end")
	require.Equal(t, []string{"log.opened", "session.left", "feed.settled"}, e.fileActions(), "expected the entry taken off")
	require.Empty(t, e.feedIDs(), "expected the feed empty")
}

// What feed.json and the log held before docket put entries on the feed itself.
func TestServer_starts_on_a_log_from_before_its_own_entries_with_no_entry_for_it(t *testing.T) {
	t.Parallel()
	const before = `{"format":3,"seq":7,"state":{"Last":1,"Entries":[{"ID":"f1","At":"2026-03-10T10:00:00Z","Session":"s1","Name":"","Project":"/w/shop","Title":"Landed","Text":"All green."}]}}`
	e := startDaily(t, datedLog(t,
		row{"p1", "session.started", `{"token":"dk-1","window":"window:w1","project":"shop","dir":"/w/shop","mode":"auto","prompt":"Build it"}`},
		row{"s1", "session.linked", `{"tab":"dk-1"}`},
		row{"s1", "land.requested", `{}`},
		row{"s1", "land.typed", `{}`},
		row{"s1", "restart.failed", `{"error":"no tab"}`},
		row{"docket", "notifications.forgotten", `{"endpoint":"https://push.example/a"}`},
		row{"s1", "feed.posted", `{"id":"f1","project":"/w/shop","name":"","title":"Landed","text":"All green."}`},
	), &testClock{})
	e.srv.Close()
	replaceState(t, filepath.Dir(e.path), "feed.json", before)
	stderr := &syncBuffer{}

	got := e.restartDaily(server.WithStderr(stderr))

	require.Equal(t, []string{"f1"}, got.feedIDs(), "expected the one entry")
	require.Equal(t, "docket built its state files again from the log: feed.json is of format 3\n", stderr.String(), "expected the feed.json taken as one of dk-5lb.142")
}

func TestServer_a_failed_restart_is_off_the_feed_when_the_owner_removes_the_session(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	e.writeHandOff(logDir, "claude-1", tooLargeFile)
	e.poll(0)
	failed := e.entryShown()
	lines := len(e.lines())

	e.removed("p1:9", "claude-1")

	require.Equal(t, [][]any{{"f1", "claude-1", "", "docket", "claude-1 was not restarted"}}, failed, "expected the entry")
	require.Equal(t, []string{"session.removed", "feed.settled"}, e.newActions(lines), "expected the entry taken off")
	require.Empty(t, e.feedIDs(), "expected the feed empty")
}

// notedLine is the line that puts docket's first entry, about claude-1, on the
// feed.
func (e *rexEnv) notedLine(event, title, text string) loggedLine {
	return loggedLine{"claude-1", "feed.noted", map[string]any{"event": event, "id": "f1", "name": "",
		"project": filepath.Join(e.workspace, "docket"), "title": title, "text": text}}
}

// tabOpenLine is that of a tab docket could not close, for reason.
func (e *rexEnv) tabOpenLine(reason string) loggedLine {
	return e.notedLine("tab-open", "The tab of claude-1 is still open", "The session is done, but docket could not close its tab:\n\n"+reason+
		"\n\nPress \"Close tab\" on its line on the Work tab, or close the tab yourself.")
}

// tooLargeNotedLine is that of the hand-off over 1 MiB, with the log in logDir.
func (e *rexEnv) tooLargeNotedLine(logDir string) loggedLine {
	return e.notedLine("restart-failed", "claude-1 was not restarted", "Docket could not start the session that was to go on from its hand-off:\n\n"+
		"the hand-off is larger than 1 MiB\n\nThe rest of its task is in "+handOffPath(logDir, "claude-1")+
		". To go on with it, start a session in "+filepath.Join(e.workspace, "docket")+" and tell it to read that file.")
}

// cutShortLine is that of an end before the landing was finished.
func (e *rexEnv) cutShortLine() loggedLine {
	return e.notedLine("landing-cut-short", "claude-1 ended before its landing was finished", "It was landing when it ended, and it left no finished hand-off. "+
		"Work you approved may not be on main, and what was left of its task is not written down. To look, run claude --resume claude-1 in "+
		filepath.Join(e.workspace, "docket")+".")
}

// askFailedLine is that of a hand-off docket could not ask for, for reason.
func (e *rexEnv) askFailedLine(reason string) loggedLine {
	return e.notedLine("landing-stuck", "claude-1 is stuck in its landing", "It wrote no hand-off within 10 minutes, and docket could not ask it for one:\n\n"+
		reason+"\n\nGo to its tab and tell it to finish its landing, or remove it on the Work tab.")
}
