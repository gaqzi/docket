// Black-box budget: one bead opened from its id is the happy path of the bead
// boundary, and an id no known project can answer (404, and no bd run) is the
// unhappy path. Each further rule is one test: prefixes on the board, one
// lookup per project per run, a failed lookup not retried, which project reads
// an id, ids that are never run, a bd failure (502) and a slow bd (502).
//
// bd is a stand-in shell script that answers from files in its working
// directory: ".prefix" for config get issue_prefix, "<id>.json" for show, a
// ".fail" file holds the stderr text of a failing show and a ".slow" file makes
// show outlast the server's bd time limit and a ".slowprefix" file does the same
// for the prefix lookup, which would then answer if it were let run. Every call is appended to a log.

package server_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"docket/internal/log"
	"docket/internal/server"
)

const standInBd = `#!/bin/sh
echo "$PWD|$*" >> "$BD_LOG"
if [ "$1" = config ] && [ "$2" = get ]; then
  if [ -f .slowprefix ]; then sleep 1; fi
  if [ -f .prefix ]; then cat .prefix; exit 0; fi
  echo "Error: issue_prefix is not set" >&2
  exit 1
fi
if [ "$1" = show ]; then
  for id; do :; done
  if [ -f .slow ]; then exec sleep 3; fi
  if [ -f .fail ]; then cat .fail >&2; exit 1; fi
  if [ -f "$id.json" ]; then cat "$id.json"; exit 0; fi
  echo "Error: no issue found matching $id not found" >&2
  exit 1
fi
echo "Error: unknown command" >&2
exit 2
`

// beadEnv is a server with the stand-in bd and the log of its calls.
type beadEnv struct {
	*env
	root string
	log  string
}

// startBead starts a server whose bd is the stand-in; the stand-in's log path
// is baked into the script, so the tests stay parallel without PATH or env.
func startBead(t *testing.T, sessions string) *beadEnv {
	t.Helper()
	return startBeadWithStderr(t, sessions, nil)
}

// startBeadWithStderr is startBead with the server's stderr lines going to stderr.
func startBeadWithStderr(t *testing.T, sessions string, stderr io.Writer) *beadEnv {
	t.Helper()
	root := t.TempDir()
	logPath := filepath.Join(root, "bd.log")
	script := strings.Replace(standInBd, `"$BD_LOG"`, `'`+logPath+`'`, 1)
	bd := filepath.Join(root, "bd")
	if err := os.WriteFile(bd, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(logPath, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	l, err := log.Open(filepath.Join(root, "log.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	fl := &failingLog{Log: l}
	srv := httptest.NewUnstartedServer(nil)
	h, err := server.New(server.Options{Log: fl, URL: docketURL, ReportsDir: filepath.Join(root, "reports"), Build: reportBuild,
		Addresses: []string{srv.Listener.Addr().String()}, SessionsDir: sessions, Bd: bd, BdTimeout: 500 * time.Millisecond, Stderr: stderr})
	if err != nil {
		t.Fatalf("expected the server to start: %v", err)
	}
	srv.Config.Handler = h
	srv.Start()
	t.Cleanup(srv.Close)
	return &beadEnv{env: &env{t: t, path: filepath.Join(root, "log.jsonl"), log: fl, srv: srv}, root: root, log: logPath}
}

// project makes a directory under the test's root; a non-blank prefix is the
// one its bd reports.
func (b *beadEnv) project(name, prefix string) string {
	b.t.Helper()
	dir := filepath.Join(b.root, "projects", name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		b.t.Fatal(err)
	}
	if prefix != "" {
		b.write(dir, ".prefix", prefix+"\n")
	}
	return dir
}

func (b *beadEnv) write(dir, name, content string) {
	b.t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		b.t.Fatal(err)
	}
}

// bead stores a bead of the project with a title, status and description.
func (b *beadEnv) bead(dir, id, title string) {
	b.t.Helper()
	body, err := json.Marshal([]map[string]any{{"id": id, "title": title, "status": "open", "description": "About " + title,
		"design": "Design of " + title, "acceptance_criteria": "Done when " + title, "notes": "Notes on " + title, "priority": 2}})
	if err != nil {
		b.t.Fatal(err)
	}
	b.write(dir, id+".json", string(body))
}

// ask puts a session of the project on the board.
func (b *beadEnv) ask(session, project string) {
	b.t.Helper()
	got := b.postCall(okCall(okAsk("Which port?")).with(func(c *call) { c.Session, c.Project, c.Source = session, project, "src" }))
	if got.status != 200 {
		b.t.Fatalf("expected the ask to be posted, got %d %s", got.status, got.body)
	}
}

func (b *beadEnv) prefixes() []string {
	b.t.Helper()
	got := b.board()
	var board struct {
		Prefixes []string `json:"prefixes"`
	}
	if err := json.Unmarshal([]byte(got.body), &board); err != nil {
		b.t.Fatalf("expected a JSON board, got %q", got.body)
	}
	return board.Prefixes
}

// awaitPrefixes polls the board until it lists exactly want.
func (b *beadEnv) awaitPrefixes(want ...string) {
	b.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		got := b.prefixes()
		if strings.Join(got, ",") == strings.Join(want, ",") {
			return
		}
		if time.Now().After(deadline) {
			b.t.Fatalf("expected the board to list the prefixes %v, last got %v", want, got)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// awaitTitle polls the bead id of the project until its title is want: the
// prefix book learns each project in the background, and the board's list of
// prefixes does not tell two projects of one prefix apart.
func (b *beadEnv) awaitTitle(id, project, want string) {
	b.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	var got reply
	for {
		got = b.show(id, project)
		var have beadReply
		if got.status == 200 && json.Unmarshal([]byte(got.body), &have) == nil && have.Title == want {
			return
		}
		if time.Now().After(deadline) {
			b.t.Fatalf("expected %s to show %q, last got %d %s", id, want, got.status, got.body)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// calls lists the stand-in's calls, each "<dir>|<arguments>".
func (b *beadEnv) calls() []string {
	b.t.Helper()
	raw, err := os.ReadFile(b.log)
	if err != nil {
		b.t.Fatal(err)
	}
	return strings.Fields(strings.ReplaceAll(strings.TrimSpace(string(raw)), " ", "\x00"))
}

func (b *beadEnv) show(id, project string) reply {
	b.t.Helper()
	path := "/api/beads/" + url.PathEscape(id)
	if project != "" {
		path += "?project=" + url.QueryEscape(project)
	}
	return b.do("GET", path, "", "")
}

type beadReply struct {
	ID                 string `json:"id"`
	Title              string `json:"title"`
	Status             string `json:"status"`
	Description        string `json:"description"`
	Design             string `json:"design"`
	AcceptanceCriteria string `json:"acceptance_criteria"`
	Notes              string `json:"notes"`
}

func wantBead(id, title string) beadReply {
	return beadReply{ID: id, Title: title, Status: "open", Description: "About " + title,
		Design: "Design of " + title, AcceptanceCriteria: "Done when " + title, Notes: "Notes on " + title}
}

func (b *beadEnv) requireBead(want beadReply, got reply) {
	b.t.Helper()
	if got.status != 200 {
		b.t.Fatalf("expected status 200 for %s, got %d %s", want.ID, got.status, got.body)
	}
	var have beadReply
	if err := json.Unmarshal([]byte(got.body), &have); err != nil {
		b.t.Fatalf("expected a JSON bead, got %q", got.body)
	}
	requireEqual(b.t, want, have, "the bead's fields")
}

func (b *beadEnv) requireError(got reply, status int, want string) {
	b.t.Helper()
	var body struct {
		Error string `json:"error"`
	}
	if got.status != status || json.Unmarshal([]byte(got.body), &body) != nil || body.Error != want {
		b.t.Fatalf("expected status %d with the error %q, got %d %q", status, want, got.status, got.body)
	}
}

// shows lists the calls that read a bead.
func (b *beadEnv) shows() []string {
	b.t.Helper()
	var out []string
	for _, c := range b.calls() {
		if strings.Contains(c, "|show\x00") {
			out = append(out, c)
		}
	}
	return out
}

func (b *beadEnv) lookups() []string {
	b.t.Helper()
	var out []string
	for _, c := range b.calls() {
		if strings.Contains(c, "|config\x00") {
			out = append(out, c)
		}
	}
	return out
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
	requireEqual(t, []string{shop + "|show\x00--json\x00--\x00sh-12"}, b.shows(), "bd run once, in the project, with an argument list")
}

func TestBeads_an_id_no_known_project_uses_is_not_found_and_runs_no_bd(t *testing.T) {
	t.Parallel()
	b := startBead(t, "")
	shop := b.project("shop", "sh")
	b.ask("s1", shop)
	b.awaitPrefixes("sh")

	got := b.show("x-12", shop)

	b.requireError(got, 404, "x-12 was not found in "+shop)
	requireEqual(t, []string(nil), b.shows(), "no bd show run")
}

func TestBoard_lists_the_known_prefixes_sorted_and_an_empty_list_when_there_are_none(t *testing.T) {
	t.Parallel()
	b := startBead(t, "")
	if !strings.Contains(b.board().body, `"prefixes":[]`) {
		t.Fatalf("expected prefixes to be an empty list, got %s", b.board().body)
	}
	blog := b.project("blog", "bl")
	shop := b.project("shop", "sh")
	b.ask("s1", shop)
	b.ask("s2", blog)

	b.awaitPrefixes("bl", "sh")
}

func TestBoard_looks_a_prefix_up_once_per_project_and_never_again_after_a_failed_lookup(t *testing.T) {
	t.Parallel()
	b := startBead(t, "")
	shop := b.project("shop", "sh")
	bare := b.project("bare", "")
	b.ask("s1", shop)
	b.ask("s2", bare)
	b.awaitPrefixes("sh")
	deadline := time.Now().Add(5 * time.Second)
	for len(b.lookups()) < 2 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}

	for range 5 {
		b.board()
		time.Sleep(20 * time.Millisecond)
	}
	b.write(bare, ".prefix", "ba\n")
	b.board()
	time.Sleep(100 * time.Millisecond)

	requireEqual(t, []string{bare + "|config\x00get\x00issue_prefix", shop + "|config\x00get\x00issue_prefix"}, sorted(b.lookups()), "one lookup per project")
	requireEqual(t, []string{"sh"}, b.prefixes(), "the project whose lookup failed stays without a prefix")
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
	if err := os.MkdirAll(blog, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(blog, ".prefix"), []byte("bl\n"), 0o644); err != nil {
		t.Fatal(err)
	}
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

	time.Sleep(300 * time.Millisecond)
	b.board()
	time.Sleep(200 * time.Millisecond)

	requireEqual(t, []string{shop + "|config\x00get\x00issue_prefix"}, b.lookups(), "only the session's project looked up")
	requireEqual(t, []string{"sh"}, b.prefixes(), "the claimed project has no prefix")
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

	time.Sleep(300 * time.Millisecond)
	b.board()
	time.Sleep(200 * time.Millisecond)

	requireEqual(t, []string{shop + "|config\x00get\x00issue_prefix"}, b.lookups(), "only the absolute, clean, existing directory looked up")
	requireEqual(t, []string{"sh"}, b.prefixes(), "no other project has a prefix")
}

func TestBoard_runs_only_a_few_prefix_lookups_at_once(t *testing.T) {
	t.Parallel()
	b := startBead(t, "")
	const projects = 40
	for i := range projects {
		dir := b.project(fmt.Sprintf("slow%02d", i), "sl")
		b.write(dir, ".slowprefix", "")
		b.ask(fmt.Sprintf("s%02d", i), dir)
	}

	b.board()
	time.Sleep(300 * time.Millisecond)

	if got := len(b.lookups()); got == 0 || got >= projects/2 {
		t.Fatalf("expected a few of the %d prefix lookups to have started at once, got %d", projects, got)
	}
}

func TestBeads_answers_503_when_too_many_bd_runs_are_in_flight(t *testing.T) {
	t.Parallel()
	b := startBead(t, "")
	shop := b.project("shop", "sh")
	b.write(shop, ".slow", "")
	b.ask("s1", shop)
	b.awaitPrefixes("sh")
	const requests = 64
	statuses := make(chan int, requests)

	for range requests {
		go func() {
			res, err := b.srv.Client().Get(b.srv.URL + "/api/beads/sh-12?project=" + url.QueryEscape(shop))
			if err != nil {
				statuses <- -1
				return
			}
			res.Body.Close()
			statuses <- res.StatusCode
		}()
	}
	counts := map[int]int{}
	for range requests {
		counts[<-statuses]++
	}

	if counts[503] == 0 || counts[502] == 0 || counts[503]+counts[502] != requests {
		t.Fatalf("expected some requests run (502, slow bd) and the rest refused with 503, got %v", counts)
	}
	if got := len(b.shows()); got != counts[502] {
		t.Fatalf("expected one bd show for each request not refused, %d, got %d", counts[502], got)
	}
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

	time.Sleep(200 * time.Millisecond)
	flagged := b.show("--as-of=x-1", flag)
	other := b.show("a b-1", spaced)

	requireEqual(t, []string{"sh"}, b.prefixes(), "only the well-formed prefix is known")
	b.requireError(flagged, 404, "--as-of=x-1 was not found in "+flag)
	b.requireError(other, 404, "a b-1 was not found in "+spaced)
	requireEqual(t, []string(nil), b.shows(), "no bd show run for either")
}

func TestBeads_answers_502_with_the_cause_when_bd_fails_with_empty_stderr(t *testing.T) {
	t.Parallel()
	b := startBead(t, "")
	shop := b.project("shop", "sh")
	b.write(shop, ".fail", "")
	b.ask("s1", shop)
	b.awaitPrefixes("sh")

	got := b.show("sh-7", shop)

	b.requireError(got, 502, "bd show --json -- sh-7 failed: exit status 1")
}

func TestBeads_answers_502_naming_no_path_when_bd_could_not_be_started(t *testing.T) {
	t.Parallel()
	stderr := &syncBuffer{}
	b := startBeadWithStderr(t, "", stderr)
	shop := b.project("shop", "sh")
	b.ask("s1", shop)
	b.awaitPrefixes("sh")
	if err := os.RemoveAll(shop); err != nil {
		t.Fatal(err)
	}

	got := b.show("sh-7", shop)

	b.requireError(got, 502, "bd show --json -- sh-7 failed: bd could not be started")
	requireEqual(t, false, strings.Contains(got.body, b.root), "the body names neither the project dir nor the bd path")
	requireEqual(t, "bd show --json -- sh-7 in "+shop+": chdir "+shop+": no such file or directory\n", stderr.String(), "the bd failure on the stderr option")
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
	requireEqual(t, []string{blog + "|show\x00--json\x00--\x00bl-3.1"}, b.shows(), "bd run in the project that uses the prefix")
}

func TestBeads_never_runs_bd_for_an_id_that_is_not_a_known_prefix_and_an_id_pattern(t *testing.T) {
	t.Parallel()
	b := startBead(t, "")
	shop := b.project("shop", "sh")
	b.ask("s1", shop)
	b.awaitPrefixes("sh")
	tests := []string{"sh-12; rm", "--help", "sh-", "sh-12.", "sh-12.a", "sh-1-2", "sh-12 --json", "sh-$(id)", "SH-12", "xsh-12", "sh12"}

	for _, id := range tests {
		got := b.show(id, shop)

		if got.status != 404 {
			t.Fatalf("expected status 404 for %q, got %d %s", id, got.status, got.body)
		}
	}

	requireEqual(t, []string(nil), b.shows(), "no bd show run for any of them")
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

func TestBeads_answers_502_with_the_first_line_of_bds_stderr_when_bd_fails_otherwise(t *testing.T) {
	t.Parallel()
	b := startBead(t, "")
	shop := b.project("shop", "sh")
	b.write(shop, ".fail", "Error: database is locked\nsecond line\n")
	b.ask("s1", shop)
	b.awaitPrefixes("sh")

	got := b.show("sh-12", shop)

	b.requireError(got, 502, "Error: database is locked")
}

func TestBeads_answers_502_when_bd_runs_past_its_time_limit(t *testing.T) {
	t.Parallel()
	b := startBead(t, "")
	shop := b.project("shop", "sh")
	b.write(shop, ".slow", "")
	b.ask("s1", shop)
	b.awaitPrefixes("sh")
	start := time.Now()

	got := b.show("sh-12", shop)

	b.requireError(got, 502, "bd did not answer in time")
	if time.Since(start) > 2500*time.Millisecond {
		t.Fatalf("expected the reply once the limit passed, got it after %v", time.Since(start))
	}
}

func TestBeads_leaves_a_project_without_a_prefix_when_its_lookup_runs_past_the_time_limit(t *testing.T) {
	t.Parallel()
	b := startBead(t, "")
	shop := b.project("shop", "sh")
	slow := b.project("slow", "sl")
	b.write(slow, ".slowprefix", "")
	b.ask("s1", shop)
	b.ask("s2", slow)
	b.awaitPrefixes("sh")
	awaitLookups(b, 2)

	time.Sleep(1500 * time.Millisecond)

	requireEqual(t, []string{"sh"}, b.prefixes(), "only the project whose lookup answered in time has a prefix")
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

	for range 5 {
		b.board()
		time.Sleep(20 * time.Millisecond)
	}

	requireEqual(t, []string{blank + "|config\x00get\x00issue_prefix", shop + "|config\x00get\x00issue_prefix"}, sorted(b.lookups()), "one lookup per project")
	requireEqual(t, []string{"sh"}, b.prefixes(), "the project that printed an empty line has no prefix")
}

func TestBeads_serves_only_the_fields_a_bead_has(t *testing.T) {
	t.Parallel()
	b := startBead(t, "")
	shop := b.project("shop", "sh")
	b.write(shop, "sh-5.json", `[{"id":"sh-5","title":"Bare bead","status":"open","description":"","design":"","acceptance_criteria":"","notes":""}]`)
	b.ask("s1", shop)
	b.awaitPrefixes("sh")

	got := b.show("sh-5", shop)

	var fields map[string]json.RawMessage
	if got.status != 200 || json.Unmarshal([]byte(got.body), &fields) != nil {
		t.Fatalf("expected a JSON bead with status 200, got %d %q", got.status, got.body)
	}
	keys := []string{}
	for k := range fields {
		keys = append(keys, k)
	}
	requireEqual(t, []string{"id", "status", "title"}, sorted(keys), "the keys of a bead with only the always-present fields")
}

func TestBdTimeout_defaults_to_five_seconds_when_zero(t *testing.T) {
	t.Parallel()

	requireEqual(t, 5*time.Second, server.ResolvedBdTimeout(0), "the default limit")
	requireEqual(t, 2*time.Second, server.ResolvedBdTimeout(2*time.Second), "a set limit")
}

// awaitLookups waits until the stand-in has logged n prefix lookups.
func awaitLookups(b *beadEnv, n int) {
	b.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for len(b.lookups()) < n {
		if time.Now().After(deadline) {
			b.t.Fatalf("expected %d prefix lookups, got %v", n, b.lookups())
		}
		time.Sleep(20 * time.Millisecond)
	}
}
