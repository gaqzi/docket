// Black-box budget: one bead opened from its id is the happy path of the bead
// boundary, and an id no known project can answer (404, and no bd run) is the
// unhappy path. Each further rule is one test: prefixes on the board, one
// lookup per project per run, a failed lookup not retried, which project reads
// an id, ids that are never run, a bd failure (502) and a slow bd (502).
//
// bd is a stand-in shell script that answers from files in its working
// directory: ".prefix" for config get issue_prefix ("not set", as bd says it,
// without one), a ".prefixfail" file holds the stderr text of a failing lookup,
// a ".prefixfailonce" file that of a lookup that fails once and holds the next
// one, "<id>.json" for show, a
// ".fail" file holds the stderr text of a failing show and a ".slow" file makes
// show take 3 s, past slowBdLimit, and print nothing when it is let run to the
// end, and a ".slowprefix" file makes the prefix lookup take 1 s, past it too,
// and then answer if it was let run; a
// ".failprefix" file makes config get print the prefix and then fail; a
// ".block" file holds show back until a ".release" file is there. A ".hangshow"
// file makes show add its process id to ".hungshows" and hang. list answers
// ".list.json" ([] without one) when asked for JSON with no limit, and a
// ".listfail" file holds the stderr text of a failing list. ready answers
// ".ready.json" the same way. A ".holdprefix", ".holdlist" or ".holdready" file
// holds the lookup, the list or ready until the file is removed or the process
// that started bd is gone. A ".hanglist"
// file makes list start a child, add its own process id and the child's to
// ".hunglists" and hang. update
// succeeds; an ".updatefail" file holds the stderr text of a failing one, which
// exits with the status in ".updatestatus" (1 without one), and a
// ".holdupdate" file holds it the same way. A ".hangupdate" file
// makes update add its process id to ".hungupdates" and hang, and an
// ".updatesignal" file names a signal update ends itself by; where an
// ".updatetrap" file is not empty, update catches the signal instead, writes the
// file to stderr and exits 1. ".listslow" and
// ".readyslow" make list and ready take 3 s, a ".readyfail" file
// holds the stderr text of a failing ready, and ".slowupdate" makes update
// outlast slowBdLimit and keep its output open after it is killed, through a
// child outside its process group whose id it adds to ".holders". Every call is
// appended to a log.

package server_test

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/logline"
	"docket/internal/server"

	"docket/internal/testsetup"
)

const standInBd = `#!/bin/sh
# Until the file is removed, or the process that started bd is gone: a killed test
# run removes nothing.
hold() { while [ -f "$1" ] && kill -0 $PPID 2>/dev/null; do sleep 0.02; done; }
echo "$PWD|$*" >> "$BD_LOG"
if [ "$1" = config ] && [ "$2" = get ]; then
  if [ -f .slowprefix ]; then sleep 1; fi
  hold .holdprefix
  if [ -f .prefixfailonce ]; then mv .prefixfailonce .prefixfailed; : > .holdprefix; cat .prefixfailed >&2; exit 1; fi
  if [ -f .prefixfail ]; then cat .prefixfail >&2; exit 1; fi
  if [ -f .prefix ]; then cat .prefix; if [ -f .failprefix ]; then exit 1; fi; exit 0; fi
  echo "issue_prefix (not set)"
  exit 0
fi
if [ "$1" = show ]; then
  for id; do :; done
  if [ -f .slow ]; then exec sleep 3; fi
  if [ -f .hangshow ]; then echo $$ >> .hungshows; exec sleep 30; fi
  if [ -f .block ]; then
    i=0
    while [ ! -f .release ] && [ $i -lt 200 ]; do sleep 0.05; i=$((i+1)); done
  fi
  if [ -f .fail ]; then cat .fail >&2; exit 1; fi
  if [ -f "$id.json" ]; then cat "$id.json"; exit 0; fi
  echo "Error: no issue found matching $id not found" >&2
  exit 1
fi
if [ "$1" = list ]; then
  case " $* " in *" --json "*) ;; *) echo "Error: list without --json" >&2; exit 2 ;; esac
  case " $* " in *" --limit 0 "*) ;; *) echo "Error: list without --limit 0" >&2; exit 2 ;; esac
  if [ -f .hanglist ]; then sleep 30 & echo "$$ $!" >> .hunglists; wait; fi
  hold .holdlist
  if [ -f .listslow ]; then exec sleep 3; fi
  if [ -f .listfail ]; then cat .listfail >&2; exit 1; fi
  if [ -f .list.json ]; then cat .list.json; exit 0; fi
  echo '[]'
  exit 0
fi
if [ "$1" = ready ]; then
  case " $* " in *" --json "*) ;; *) echo "Error: ready without --json" >&2; exit 2 ;; esac
  case " $* " in *" --limit 0 "*) ;; *) echo "Error: ready without --limit 0" >&2; exit 2 ;; esac
  hold .holdready
  if [ -f .readyslow ]; then exec sleep 3; fi
  if [ -f .readyfail ]; then cat .readyfail >&2; exit 1; fi
  if [ -f .ready.json ]; then cat .ready.json; exit 0; fi
  echo '[]'
  exit 0
fi
if [ "$1" = update ]; then
  hold .holdupdate
  if [ -f .hangupdate ]; then echo $$ >> .hungupdates; exec sleep 30; fi
  # env resets the signal, which a shell cannot when it inherited it ignored.
  if [ -f .updatesignal ]; then
    ulimit -c 0
    exec env --default-signal="$(cat .updatesignal)" sh -c 'if [ -s .updatetrap ]; then trap "cat .updatetrap >&2; exit 1" "$0"; fi; kill -s "$0" $$' "$(cat .updatesignal)"
  fi
  # Job control gives the sleep a process group of its own, which ending bd
  # does not reach: it holds the output on past the kill.
  if [ -f .slowupdate ]; then bash -c 'set -m; sleep 3 & echo $! >> .holders; wait'; fi
  if [ -f .updatefail ]; then
    cat .updatefail >&2
    if [ -f .updatestatus ]; then exit "$(cat .updatestatus)"; fi
    exit 1
  fi
  exit 0
fi
echo "Error: unknown command" >&2
exit 2
`

// The starts of a logged call's arguments that tell its kind.
const (
	showCall   = "|show\x00"
	lookupCall = "|config\x00"
	listCall   = "|list\x00"
	readyCall  = "|ready\x00"
	updateKind = "|update\x00"
)

// The limits of a server's bd runs, chosen by what a test needs of them.
const (
	// slowBdLimit is for a test whose bd run has to outlast its limit.
	slowBdLimit = 500 * time.Millisecond
	// bdLimit is for a bd run that is to answer, however busy the machine.
	bdLimit = 5 * time.Second
	// heldBdLimit is long enough that a held bd run ends only when its test
	// releases it, or closes the server.
	heldBdLimit = 20 * time.Second
)

// beadEnv is a server with the stand-in bd and the log of its calls.
type beadEnv struct {
	*env

	root    string
	log     string
	handler http.Handler
	// limit ends each of the server's bd runs.
	limit time.Duration
	// reads are the goroutines of the requests sent off the test's goroutine.
	reads sync.WaitGroup
}

// prefixWait is how long a test waits for what a prefix lookup brings: longer
// than the server's limit, so that a lookup that runs late has failed, and says
// why, before the wait gives up.
func (b *beadEnv) prefixWait() time.Duration { return b.limit + 5*time.Second }

// startBead starts a server whose bd is the stand-in, with bdLimit ending each
// bd run; the stand-in's log path is baked into the script, so the tests stay
// parallel without PATH or env.
func startBead(t *testing.T, sessions string) *beadEnv {
	t.Helper()
	return startBeadWithStderr(t, sessions, nil)
}

// startBeadWithStderr is startBead with the server's stderr lines going to stderr.
func startBeadWithStderr(t *testing.T, sessions string, stderr io.Writer) *beadEnv {
	t.Helper()
	return startBeadWithLimit(t, sessions, stderr, bdLimit)
}

// startBeadWithLimit is startBeadWithStderr with limit ending each bd run; each
// of wrap wraps the server's handler.
func startBeadWithLimit(t *testing.T, sessions string, stderr io.Writer, limit time.Duration, wrap ...func(http.Handler) http.Handler) *beadEnv {
	t.Helper()
	return serveBead(t, standInBdRoot(t), sessions, stderr, limit, wrap...)
}

// standInBdRoot is a temporary directory with the stand-in bd and its log.
func standInBdRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	logPath := filepath.Join(root, "bd.log")
	script := strings.Replace(standInBd, `"$BD_LOG"`, `'`+logPath+`'`, 1)
	testsetup.WriteScript(t, filepath.Join(root, "bd"), script)
	require.NoError(t, os.WriteFile(logPath, nil, 0o644), "setup: write the stand-in's log")
	return root
}

// serveBead starts a server on the log and the stand-in bd under root.
func serveBead(t *testing.T, root, sessions string, stderr io.Writer, limit time.Duration, wrap ...func(http.Handler) http.Handler) *beadEnv {
	t.Helper()
	return serveBeadWith(t, root, sessions, stderr, limit, nil, wrap...)
}

// serveBeadWith is serveBead with further options for the server.
func serveBeadWith(t *testing.T, root, sessions string, stderr io.Writer, limit time.Duration, opts []server.Option, wrap ...func(http.Handler) http.Handler) *beadEnv {
	t.Helper()
	l, err := log.Open(filepath.Join(root, "log.jsonl"), logline.Turn, func(int, int) {})
	require.NoError(t, err, "expected the log to open")
	fl := &failingLog{Log: l}
	clk := &testClock{}
	srv := httptest.NewTestServer(t, nil)
	h, err := server.New(fl, clk, docketURL, filepath.Join(root, "reports"), server.Bd{Path: filepath.Join(root, "bd"), Limit: limit}, pathGit, noRex, http.DefaultClient,
		append([]server.Option{server.WithBuild(reportBuild), server.WithAddresses([]string{ownAddress(srv)}), server.WithSessionsDir(sessions), server.WithStderr(stderr)}, opts...)...)
	require.NoError(t, err, "expected the server to start")
	var handler http.Handler = h
	for _, w := range wrap {
		handler = w(handler)
	}
	srv.Config.Handler = handler
	startServer(srv)
	stop := sync.OnceFunc(h.Close)
	t.Cleanup(stop)
	t.Cleanup(srv.Close)
	b := &beadEnv{env: &env{t: t, path: filepath.Join(root, "log.jsonl"), log: fl, srv: srv, clock: clk, stop: stop, stopping: h.Stopping}, root: root, log: filepath.Join(root, "bd.log"), handler: h, limit: limit}
	// Registered last here, so it runs after the test's own cleanups, which
	// free a held read, and before the server closes.
	t.Cleanup(b.Close)
	return b
}

// project makes a directory under the test's root; a non-blank prefix is the
// one its bd reports.
func (b *beadEnv) project(name, prefix string) string {
	b.t.Helper()
	dir := filepath.Join(b.root, "projects", name)
	require.NoError(b.t, os.MkdirAll(dir, 0o755), "setup: make the project %s", name)
	if prefix != "" {
		b.write(dir, ".prefix", prefix+"\n")
	}
	return dir
}

func (b *beadEnv) write(dir, name, content string) {
	b.t.Helper()
	require.NoError(b.t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644), "setup: write %s", name)
}

// bead stores a bead of the project with a title, status, texts and labels.
func (b *beadEnv) bead(dir, id, title string) {
	b.t.Helper()
	body, err := json.Marshal([]map[string]any{{"id": id, "title": title, "status": "open", "description": "About " + title,
		"design": "Design of " + title, "acceptance_criteria": "Done when " + title, "notes": "Notes on " + title, "priority": 2,
		"labels": []string{"triage", "area:cart", "ready:dispatch"}}})
	require.NoError(b.t, err, "setup: marshal the bead %s", id)
	b.write(dir, id+".json", string(body))
}

// ask puts a session of the project on the board.
func (b *beadEnv) ask(session, project string) {
	b.t.Helper()
	got := b.postCall(okCall(okAsk("Which port?")).with(func(c *call) { c.Session, c.Project, c.Source = session, project, "src" }))
	require.Equal(b.t, 200, got.status, "expected the ask to be posted, got body %s", got.body)
}

// tryPrefixes is prefixes for a wait's condition: it returns the failure and
// asserts nothing.
func (b *beadEnv) tryPrefixes() ([]string, error) {
	got, err := b.tryBoard()
	if err != nil {
		return nil, err
	}
	var board struct {
		Prefixes []string `json:"prefixes"`
	}
	if err := json.Unmarshal([]byte(got.body), &board); err != nil {
		return nil, fmt.Errorf("expected a JSON board, got %q: %w", got.body, err)
	}
	return board.Prefixes, nil
}

func (b *beadEnv) prefixes() []string {
	b.t.Helper()
	got, err := b.tryPrefixes()
	require.NoError(b.t, err, "expected the board's prefixes to be read")
	return got
}

// backlogAtFailure reads GET /api/backlog only when it is formatted, which is
// once a wait or a check has failed: the backlog carries bd's error of each
// project whose lookup failed.
type backlogAtFailure struct{ e *env }

func (f backlogAtFailure) String() string {
	got, err := f.e.tryBacklog()
	if err != nil {
		return "; the backlog: " + err.Error()
	}
	return fmt.Sprintf("; the backlog: %d %s", got.status, got.body)
}

// awaitPrefixes polls the board until it lists exactly want.
func (b *beadEnv) awaitPrefixes(want ...string) {
	b.t.Helper()
	var seen testsetup.LastSeen
	var failed error
	require.Eventually(b.t, func() bool {
		var got []string
		got, failed = b.tryPrefixes()
		seen.Set("%v", got)
		return failed != nil || slices.Equal(want, got)
	}, b.prefixWait(), 20*time.Millisecond, "expected the board to list the prefixes %v, last got %v%v", want, &seen, backlogAtFailure{b.env})
	require.NoError(b.t, failed, "expected the board's prefixes to be read")
}

// neverOtherPrefixes polls the board for the time given and fails once it does
// not list exactly want, or cannot be read.
func (b *beadEnv) neverOtherPrefixes(window time.Duration, want ...string) {
	b.t.Helper()
	var seen testsetup.LastSeen
	require.Never(b.t, func() bool {
		got, err := b.tryPrefixes()
		seen.Set("%v (%v)", got, err)
		return err != nil || !slices.Equal(want, got)
	}, window, 20*time.Millisecond, "expected the board to keep listing the prefixes %v, got %v", want, &seen)
}

// awaitTitle polls the bead id of the project until its title is want: the
// prefix book learns each project in the background, and the board's list of
// prefixes does not tell two projects of one prefix apart.
func (b *beadEnv) awaitTitle(id, project, want string) {
	b.t.Helper()
	var seen testsetup.LastSeen
	var failed error
	require.Eventually(b.t, func() bool {
		var got reply
		got, failed = b.tryExec(showRequest(id, project))
		seen.Set("%d %s", got.status, got.body)
		var have beadReply
		return failed != nil || got.status == 200 && json.Unmarshal([]byte(got.body), &have) == nil && have.Title == want
	}, b.prefixWait(), 20*time.Millisecond, "expected %s to show %q, last got %v%v", id, want, &seen, backlogAtFailure{b.env})
	require.NoError(b.t, failed, "expected %s to be answered", id)
}

// tryCalls lists the stand-in's calls, each "<dir>|<arguments>".
func (b *beadEnv) tryCalls() ([]string, error) {
	raw, err := os.ReadFile(b.log)
	if err != nil {
		return nil, err
	}
	return strings.Fields(strings.ReplaceAll(strings.TrimSpace(string(raw)), " ", "\x00")), nil
}

// calls is tryCalls for the test's goroutine.
func (b *beadEnv) calls() []string {
	b.t.Helper()
	calls, err := b.tryCalls()
	require.NoError(b.t, err, "expected the stand-in's log to be readable")
	return calls
}

func showRequest(id, project string) request {
	path := "/api/beads/" + url.PathEscape(id)
	if project != "" {
		path += "?project=" + url.QueryEscape(project)
	}
	return jsonRequest("GET", path, "", "")
}

func (b *beadEnv) show(id, project string) reply {
	b.t.Helper()
	return b.exec(showRequest(id, project))
}

type beadReply struct {
	ID                 string   `json:"id"`
	Title              string   `json:"title"`
	Status             string   `json:"status"`
	Description        string   `json:"description"`
	Design             string   `json:"design"`
	AcceptanceCriteria string   `json:"acceptance_criteria"`
	Notes              string   `json:"notes"`
	Labels             []string `json:"labels"`
}

func wantBead(id, title string) beadReply {
	return beadReply{ID: id, Title: title, Status: "open", Description: "About " + title,
		Design: "Design of " + title, AcceptanceCriteria: "Done when " + title, Notes: "Notes on " + title,
		Labels: []string{"triage", "area:cart", "ready:dispatch"}}
}

func (b *beadEnv) requireBead(want beadReply, got reply) {
	b.t.Helper()
	require.Equal(b.t, 200, got.status, "expected status 200 for %s, got body %s", want.ID, got.body)
	var have beadReply
	require.NoError(b.t, json.Unmarshal([]byte(got.body), &have), "expected a JSON bead, got %q", got.body)
	require.Equal(b.t, want, have, "expected the bead's fields")
}

func (b *beadEnv) requireError(got reply, status int, want string) {
	b.t.Helper()
	require.Equal(b.t, want, b.errorText(got, status), "expected status %d with the error %q, got body %q", status, want, got.body)
}

// callsOfKind lists the calls of one kind, showCall, lookupCall, listCall,
// readyCall or updateKind.
func callsOfKind(calls []string, kind string) []string {
	var out []string
	for _, c := range calls {
		if strings.Contains(c, kind) {
			out = append(out, c)
		}
	}
	return out
}

// shows lists the calls that read a bead.
func (b *beadEnv) shows() []string {
	b.t.Helper()
	return callsOfKind(b.calls(), showCall)
}

func (b *beadEnv) lookups() []string {
	b.t.Helper()
	return callsOfKind(b.calls(), lookupCall)
}

// neverMoreLookups watches the stand-in's log for the time given and fails once
// it holds more than n prefix lookups, or cannot be read. Each look first runs
// poke, when set, whose failure fails the test too.
func (b *beadEnv) neverMoreLookups(n int, window time.Duration, poke func() (reply, error)) {
	b.t.Helper()
	var seen testsetup.LastSeen
	require.Never(b.t, func() bool {
		if poke != nil {
			if _, err := poke(); err != nil {
				seen.Set("%v", err)
				return true
			}
		}
		calls, err := b.tryCalls()
		lookups := callsOfKind(calls, lookupCall)
		seen.Set("%q (%v)", lookups, err)
		return err != nil || len(lookups) > n
	}, window, 20*time.Millisecond, "expected no more than %d prefix lookups, got %v", n, &seen)
}

func TestBeads_a_bead_of_a_known_project_is_read_with_bd_in_that_project(t *testing.T) {
	t.Parallel()
	b := startBead(t, "")
	shop := b.project("shop", "sh")
	b.bead(shop, "sh-12", "Ship the cart")
	b.ask("s1", shop)
	b.awaitPrefixes("sh")

	got := b.show("sh-12", shop)

	b.requireBead(wantBead("sh-12", "Ship the cart"), got)
	require.Equal(t, []string{shop + "|show\x00--json\x00--\x00sh-12"}, b.shows(), "expected bd run once, in the project, with an argument list")
}

func TestBeads_an_id_no_known_project_uses_is_not_found_and_runs_no_bd(t *testing.T) {
	t.Parallel()
	b := startBead(t, "")
	shop := b.project("shop", "sh")
	b.ask("s1", shop)
	b.awaitPrefixes("sh")

	got := b.show("x-12", shop)

	b.requireError(got, 404, "x-12 was not found in "+shop)
	require.Equal(t, []string(nil), b.shows(), "expected no bd show run")
}

func TestBoard_lists_the_known_prefixes_sorted_and_an_empty_list_when_there_are_none(t *testing.T) {
	t.Parallel()
	b := startBead(t, "")
	require.Contains(t, b.board().body, `"prefixes":[]`, "expected prefixes to be an empty list")
	blog := b.project("blog", "bl")
	shop := b.project("shop", "sh")
	b.ask("s1", shop)
	b.ask("s2", blog)

	b.awaitPrefixes("bl", "sh")
}

func TestBoard_gives_a_project_its_prefix_though_the_request_that_first_showed_it_was_cancelled(t *testing.T) {
	t.Parallel()
	b := startBead(t, "")
	b.ask("s1", b.project("shop", "sh"))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	got := httptest.NewRecorder()

	b.handler.ServeHTTP(got, httptest.NewRequestWithContext(ctx, http.MethodGet, b.srv.URL+"/api/snapshot", nil))

	require.Equal(t, 200, got.Code, "expected the cancelled board request to be served, got body %s", got.Body)
	b.awaitPrefixes("sh")
}

func TestBoard_looks_a_prefix_up_once_per_project_and_never_again_after_a_failed_lookup(t *testing.T) {
	t.Parallel()
	b := startBead(t, "")
	shop := b.project("shop", "sh")
	bare := b.project("bare", "")
	b.write(bare, ".prefixfail", "Error: database is locked\n")
	b.ask("s1", shop)
	b.ask("s2", bare)
	b.awaitPrefixes("sh")
	awaitLookups(b, 2)

	b.neverMoreLookups(2, 100*time.Millisecond, b.tryBoard)
	b.releaser(".prefixfail", bare)()
	b.write(bare, ".prefix", "ba\n")
	b.board()
	b.neverMoreLookups(2, 100*time.Millisecond, nil)

	require.Equal(t, []string{bare + "|config\x00get\x00issue_prefix", shop + "|config\x00get\x00issue_prefix"}, sorted(b.lookups()), "expected one lookup per project")
	require.Equal(t, []string{"sh"}, b.prefixes(), "expected the project whose lookup failed to stay without a prefix")
}

func TestBoard_leaves_a_project_without_a_prefix_when_its_bd_prints_one_and_fails(t *testing.T) {
	t.Parallel()
	b := startBead(t, "")
	shop := b.project("shop", "sh")
	broken := b.project("broken", "br")
	b.write(broken, ".failprefix", "")
	b.ask("s1", shop)
	b.ask("s2", broken)
	b.awaitPrefixes("sh")
	awaitLookups(b, 2)

	b.neverOtherPrefixes(200*time.Millisecond, "sh")
}

func TestBoard_runs_a_queued_lookup_with_its_whole_time_limit_once_a_slot_is_free(t *testing.T) {
	t.Parallel()
	b := startBeadWithLimit(t, "", nil, slowBdLimit)
	// Four lookups that run past the limit hold every slot for longer than it.
	b.askSlowProjects(4)
	b.board()
	awaitLookups(b, 4)
	b.ask("s9", b.project("shop", "sh"))

	b.board()

	b.awaitPrefixes("sh")
}

func sorted(in []string) []string {
	out := append([]string(nil), in...)
	for i := range out {
		for j := i + 1; j < len(out); j++ {
			if out[j] < out[i] {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}

func TestBoard_knows_the_project_of_a_scanned_work_unit_whose_record_lies_under_it(t *testing.T) {
	t.Parallel()
	sessions, blog := t.TempDir(), filepath.Join(t.TempDir(), "blog")
	require.NoError(t, os.MkdirAll(blog, 0o755), "setup: make the project")
	require.NoError(t, os.WriteFile(filepath.Join(blog, ".prefix"), []byte("bl\n"), 0o644), "setup: write the prefix")
	liveSession(t, sessions, blog)
	b := startBead(t, sessions)
	writeRecord(t, filepath.Join(blog, ".dispatch/bl-1-x/work-status/bl-1"),
		"version: 1\nunit: bl-1\nstanding: working\nproject: "+blog+"\ntitle: Tags\nstep: build\n"+liveRecord)

	b.awaitPrefixes("bl")
}

func TestBoard_never_looks_up_the_project_a_scanned_unit_claims_when_its_record_lies_elsewhere(t *testing.T) {
	t.Parallel()
	sessions, cwd := t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	b := startBead(t, sessions)
	blog := b.project("blog", "bl")
	shop := b.project("shop", "sh")
	writeRecord(t, filepath.Join(cwd, ".dispatch/bl-1-x/work-status/bl-1"),
		"version: 1\nunit: bl-1\nstanding: working\nproject: "+blog+"\ntitle: Tags\nstep: build\n"+liveRecord)
	b.ask("s1", shop)
	b.awaitPrefixes("sh")

	b.neverMoreLookups(1, 300*time.Millisecond, nil)
	b.board()
	b.neverMoreLookups(1, 200*time.Millisecond, nil)

	require.Equal(t, []string{shop + "|config\x00get\x00issue_prefix"}, b.lookups(), "expected only the session's project looked up")
	require.Equal(t, []string{"sh"}, b.prefixes(), "expected the claimed project to have no prefix")
}

func TestBoard_never_looks_up_a_session_project_that_is_relative_unclean_or_not_a_directory(t *testing.T) {
	t.Parallel()
	b := startBead(t, "")
	shop := b.project("shop", "sh")
	unclean := b.project("unclean", "un")
	file := filepath.Join(b.root, "projects", "afile")
	b.write(filepath.Join(b.root, "projects"), "afile", "")
	b.ask("s1", ".")
	b.ask("s2", unclean+"/../unclean")
	b.ask("s3", filepath.Join(b.root, "projects", "missing"))
	b.ask("s4", file)
	b.ask("s5", shop)
	b.awaitPrefixes("sh")

	b.neverMoreLookups(1, 300*time.Millisecond, nil)
	b.board()
	b.neverMoreLookups(1, 200*time.Millisecond, nil)

	require.Equal(t, []string{shop + "|config\x00get\x00issue_prefix"}, b.lookups(), "expected only the absolute, clean, existing directory looked up")
	require.Equal(t, []string{"sh"}, b.prefixes(), "expected no other project to have a prefix")
}

// askSlowProjects puts a session on the board for each of n projects whose
// prefix lookup is slow.
func (b *beadEnv) askSlowProjects(n int) {
	b.t.Helper()
	for i := range n {
		dir := b.project(fmt.Sprintf("slow%02d", i), "sl")
		b.write(dir, ".slowprefix", "")
		b.ask(fmt.Sprintf("s%02d", i), dir)
	}
}

func TestBoard_runs_only_a_few_prefix_lookups_at_once(t *testing.T) {
	t.Parallel()
	b := startBead(t, "")
	const projects = 40
	b.askSlowProjects(projects)

	b.board()
	b.neverMoreLookups(projects/2-1, 300*time.Millisecond, nil)

	got := b.lookups()
	require.NotEmpty(t, got, "expected a few of the %d prefix lookups to have started at once", projects)
	require.Less(t, len(got), projects/2, "expected only a few of the %d prefix lookups to have started at once", projects)
}

// statusCounts gets the path n times at once and counts the answers by status,
// -1 standing for a request that was not answered.
func (b *beadEnv) statusCounts(path string, n int) map[int]int {
	statuses := make([]int, n)
	var requests sync.WaitGroup
	for i := range statuses {
		requests.Go(func() {
			got, err := b.tryExec(request{method: "GET", path: path})
			if err != nil {
				statuses[i] = -1
				return
			}
			statuses[i] = got.status
		})
	}
	requests.Wait()
	counts := map[int]int{}
	for _, status := range statuses {
		counts[status]++
	}
	return counts
}

func TestBeads_answers_503_when_too_many_bd_runs_are_in_flight(t *testing.T) {
	t.Parallel()
	b := startBead(t, "")
	shop := b.project("shop", "sh")
	b.write(shop, ".slow", "")
	b.ask("s1", shop)
	b.awaitPrefixes("sh")
	const requests = 64

	counts := b.statusCounts("/api/beads/sh-12?project="+url.QueryEscape(shop), requests)

	require.Positive(t, counts[503], "expected some requests refused with 503, got %v", counts)
	require.Positive(t, counts[502], "expected some requests run (502, a bd show that prints nothing), got %v", counts)
	require.Equal(t, requests, counts[503]+counts[502], "expected every request run or refused, got %v", counts)
	require.Len(t, b.shows(), counts[502], "expected one bd show for each request not refused")
}

// awaitShows waits until the stand-in has been asked to show n beads.
func (b *beadEnv) awaitShows(n int) {
	b.t.Helper()
	awaitCount(b.t, n, "bd shows", func() (int, error) {
		calls, err := b.tryCalls()
		return len(callsOfKind(calls, showCall)), err
	})
}

func TestBeads_a_fifth_bead_read_at_once_is_answered_503_and_the_fourth_is_not(t *testing.T) {
	t.Parallel()
	b := startBeadWithLimit(t, "", nil, heldBdLimit)
	shop := b.project("shop", "sh")
	b.write(shop, ".block", "")
	b.bead(shop, "sh-12", "Carts")
	b.ask("s1", shop)
	b.awaitPrefixes("sh")
	reads := b.showSeveral(4, "sh-12", shop)
	release := sync.OnceFunc(func() { b.write(shop, ".release", "") })
	// Registered after the wait for the reads, so that it frees them first.
	t.Cleanup(release)
	b.awaitShows(4)

	fifth := b.show("sh-12", shop)
	release()

	b.requireError(fifth, 503, "too many beads are being read, try again")
	require.Equal(t, []int{200, 200, 200, 200}, statusesOf(reads), "expected each of the four reads in flight to be answered with the bead")
}

// Close waits for the requests sent off the test's goroutine.
func (b *beadEnv) Close() {
	b.reads.Wait()
}

// showSeveral reads the bead n times at once and gives each status, -1 for a
// read not answered.
func (b *beadEnv) showSeveral(n int, id, project string) []<-chan int {
	var reads []<-chan int
	for range n {
		status := make(chan int, 1)
		b.reads.Go(func() {
			got, err := b.tryExec(showRequest(id, project))
			if err != nil {
				status <- -1
				return
			}
			status <- got.status
		})
		reads = append(reads, status)
	}
	return reads
}

func TestBeads_accepts_only_a_looked_up_prefix_that_cannot_be_read_as_a_flag(t *testing.T) {
	t.Parallel()
	b := startBead(t, "")
	shop := b.project("shop", "sh")
	flag := b.project("flag", "--as-of=x")
	spaced := b.project("spaced", "a b")
	b.ask("s1", shop)
	b.ask("s2", flag)
	b.ask("s3", spaced)
	b.awaitPrefixes("sh")
	awaitLookups(b, 3)

	b.neverOtherPrefixes(200*time.Millisecond, "sh")
	flagged := b.show("--as-of=x-1", flag)
	other := b.show("a b-1", spaced)

	require.Equal(t, []string{"sh"}, b.prefixes(), "expected only the well-formed prefix to be known")
	b.requireError(flagged, 404, "--as-of=x-1 was not found in "+flag)
	b.requireError(other, 404, "a b-1 was not found in "+spaced)
	require.Equal(t, []string(nil), b.shows(), "expected no bd show run for either")
}

func TestBeads_answers_502_naming_no_path_when_bd_could_not_be_started(t *testing.T) {
	t.Parallel()
	stderr := &syncBuffer{}
	b := startBeadWithStderr(t, "", stderr)
	shop := b.project("sh\x1bop", "sh")
	b.ask("s1", shop)
	b.awaitPrefixes("sh")
	require.NoError(t, os.RemoveAll(shop), "setup: remove the project")

	got := b.show("sh-7", shop)

	b.requireError(got, 502, "bd show --json -- sh-7 failed: bd could not be started")
	require.NotContains(t, got.body, b.root, "expected the body to name neither the project dir nor the bd path")
	shown := strings.Replace(shop, "\x1b", `\x1b`, 1)
	require.Equal(t, "bd show --json -- sh-7 in "+shown+": chdir "+shown+": no such file or directory\n", stderr.String(), "expected the bd failure on the stderr option, its path escaped")
}

func TestBeads_the_asks_own_project_wins_on_a_shared_prefix_and_otherwise_the_first_by_path(t *testing.T) {
	t.Parallel()
	b := startBead(t, "")
	first := b.project("a-first", "sh")
	second := b.project("b-second", "sh")
	b.bead(first, "sh-1", "First's bead")
	b.bead(second, "sh-1", "Second's bead")
	b.ask("s1", first)
	b.ask("s2", second)
	b.awaitPrefixes("sh")
	b.awaitTitle("sh-1", second, "Second's bead")
	b.awaitTitle("sh-1", "", "First's bead")

	own := b.show("sh-1", second)
	unknown := b.show("sh-1", filepath.Join(b.root, "projects", "elsewhere"))
	none := b.show("sh-1", "")

	b.requireBead(wantBead("sh-1", "Second's bead"), own)
	b.requireBead(wantBead("sh-1", "First's bead"), unknown)
	b.requireBead(wantBead("sh-1", "First's bead"), none)
}

func TestBeads_an_id_of_another_projects_prefix_opens_in_that_project(t *testing.T) {
	t.Parallel()
	b := startBead(t, "")
	shop := b.project("shop", "sh")
	blog := b.project("blog", "bl")
	b.bead(blog, "bl-3.1", "Tag the posts")
	b.ask("s1", shop)
	b.ask("s2", blog)
	b.awaitPrefixes("bl", "sh")

	got := b.show("bl-3.1", shop)

	b.requireBead(wantBead("bl-3.1", "Tag the posts"), got)
	require.Equal(t, []string{blog + "|show\x00--json\x00--\x00bl-3.1"}, b.shows(), "expected bd run in the project that uses the prefix")
}

func TestBeads_never_runs_bd_for_an_id_that_is_not_a_known_prefix_and_an_id_pattern(t *testing.T) {
	t.Parallel()
	b := startBead(t, "")
	shop := b.project("shop", "sh")
	b.ask("s1", shop)
	b.awaitPrefixes("sh")
	tests := []string{"sh-12; rm", "--help", "sh-", "sh-12.", "sh-12.a", "sh-1-2", "sh-12 --json", "sh-$(id)", "SH-12", "xsh-12", "sh12"}

	for _, id := range tests {
		t.Run(id, func(t *testing.T) {
			got, err := b.tryExec(showRequest(id, shop))

			require.NoError(t, err, "expected %q to be answered", id)
			require.Equal(t, 404, got.status, "expected status 404 for %q, got body %s", id, got.body)
		})
	}

	require.Equal(t, []string(nil), b.shows(), "expected no bd show run for any of them")
}

func TestBeads_answers_404_with_the_project_when_bd_does_not_find_the_bead(t *testing.T) {
	t.Parallel()
	b := startBead(t, "")
	shop := b.project("shop", "sh")
	b.ask("s1", shop)
	b.awaitPrefixes("sh")

	got := b.show("sh-99", shop)

	b.requireError(got, 404, "sh-99 was not found in "+shop)
}

func TestBeads_answers_502_with_the_reason_bd_gave_when_bd_fails_otherwise(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		stderr string
		want   string
	}{
		{"the first line of its stderr", lockedDB, "Error: database is locked"},
		{"the line after a permissions warning", permissionsWarning + lockedDB, "Error: database is locked"},
		{"the line after several warnings", permissionsWarning + "Warning: the database is busy\n" + lockedDB, "Error: database is locked"},
		{"the line after a warning and a blank line", permissionsWarning + "\nError: database is locked \r\nsecond line\n", "Error: database is locked"},
		{"the first warning when it wrote only warnings", "Warning: the database is busy\n" + permissionsWarning, "Warning: the database is busy"},
		{"a first line that only quotes a warning", "Error: hook said: Warning: locked\nsecond line\n", "Error: hook said: Warning: locked"},
		{"a first line that starts with Warnings", "Warnings: 2 found\nsecond line\n", "Warnings: 2 found"},
		{"the cause when it wrote nothing", "", "bd show --json -- sh-12 failed: exit status 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			b := startBead(t, "")
			shop := b.project("shop", "sh")
			b.write(shop, ".fail", tt.stderr)
			b.ask("s1", shop)
			b.awaitPrefixes("sh")

			got := b.show("sh-12", shop)

			b.requireError(got, 502, tt.want)
		})
	}
}

func TestBeads_answers_502_when_bd_runs_past_its_time_limit(t *testing.T) {
	t.Parallel()
	b := startBeadWithLimit(t, "", nil, slowBdLimit)
	shop := b.project("shop", "sh")
	b.write(shop, ".slow", "")
	b.ask("s1", shop)
	b.awaitPrefixes("sh")
	start := time.Now()

	got := b.show("sh-12", shop)

	b.requireError(got, 502, "bd did not answer in time")
	require.LessOrEqual(t, time.Since(start), 2500*time.Millisecond, "expected the reply once the limit passed")
}

func TestBeads_leaves_a_project_without_a_prefix_when_its_lookup_runs_past_the_time_limit(t *testing.T) {
	t.Parallel()
	b := startBeadWithLimit(t, "", nil, slowBdLimit)
	shop := b.project("shop", "sh")
	slow := b.project("slow", "sl")
	b.write(slow, ".slowprefix", "")
	b.ask("s1", shop)
	b.ask("s2", slow)
	b.awaitPrefixes("sh")
	awaitLookups(b, 2)

	b.neverOtherPrefixes(1500*time.Millisecond, "sh")

	require.Equal(t, []string{"sh"}, b.prefixes(), "expected only the project whose lookup answered in time to have a prefix")
}

func TestBeads_looks_a_project_up_once_when_its_bd_prints_an_empty_line_and_it_stays_without_a_prefix(t *testing.T) {
	t.Parallel()
	b := startBead(t, "")
	shop := b.project("shop", "sh")
	blank := b.project("blank", "")
	b.write(blank, ".prefix", "\n")
	b.ask("s1", shop)
	b.ask("s2", blank)
	b.awaitPrefixes("sh")
	awaitLookups(b, 2)

	b.neverMoreLookups(2, 100*time.Millisecond, b.tryBoard)

	require.Equal(t, []string{blank + "|config\x00get\x00issue_prefix", shop + "|config\x00get\x00issue_prefix"}, sorted(b.lookups()), "expected one lookup per project")
	require.Equal(t, []string{"sh"}, b.prefixes(), "expected the project that printed an empty line to have no prefix")
}

func TestBeads_serves_only_the_fields_a_bead_has_and_an_empty_list_of_labels(t *testing.T) {
	t.Parallel()
	b := startBead(t, "")
	shop := b.project("shop", "sh")
	b.write(shop, "sh-5.json", `[{"id":"sh-5","title":"Bare bead","status":"open","description":"","design":"","acceptance_criteria":"","notes":""}]`)
	b.ask("s1", shop)
	b.awaitPrefixes("sh")

	got := b.show("sh-5", shop)

	require.Equal(t, 200, got.status, "expected a JSON bead with status 200, got body %q", got.body)
	var fields map[string]any
	require.NoError(t, json.Unmarshal([]byte(got.body), &fields), "expected a JSON bead, got %q", got.body)
	require.Equal(t, map[string]any{"id": "sh-5", "title": "Bare bead", "status": "open", "labels": []any{}}, fields, "expected only the always-present fields, with an empty list of labels")
}

// awaitLookups waits until the stand-in has logged n prefix lookups.
func awaitLookups(b *beadEnv, n int) {
	b.t.Helper()
	awaitCountWithin(b.t, b.prefixWait(), n, "prefix lookups", func() (int, error) {
		calls, err := b.tryCalls()
		return len(callsOfKind(calls, lookupCall)), err
	}, backlogAtFailure{b.env})
}
