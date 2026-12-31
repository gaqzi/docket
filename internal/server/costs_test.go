// The cost looks, which log what closed beads took. Black-box budget: a landed
// bead logged with what it took is the happy path, and a project
// whose bd fails is the unhappy one. The others are what only a running server
// shows: a restart, a stop halfway, a new log file, requests and cost looks at
// the same time, a hung bd, git and the cost look at start. The order of a cost
// look's steps is a rule of internal/server/internal/costlog, which closings are
// due and what the state file keeps of internal/trend, and which transcripts are
// a bead's of internal/cost.
//
// bd is the stand-in of beads_test.go, and the transcripts are generated. The
// test of Watch sends the ticks of the later cost looks itself. The hourly ticker
// of a server given none is knowingly untested: a check of it would have to wait
// for it. So is that no lock is held while a transcript is read:
// cost.Transcripts cannot reach the server's lock, and a test cannot hold a
// read, as a named pipe is refused.

package server_test

import (
	"context"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"unicode"

	"github.com/stretchr/testify/require"

	"docket/internal/cost"
	"docket/internal/logjson"
	"docket/internal/server"
	"docket/internal/testsetup"
)

// landedAt is when the beads of these tests close, unless a test says other.
var landedAt = time.Date(2026, time.December, 20, 10, 0, 0, 0, time.UTC)

// costEnv is a server with the stand-in bd and a folder of transcripts.
type costEnv struct {
	*beadEnv

	sessions    string
	transcripts string
	stderr      *syncBuffer
	opts        []server.Option
}

func startCosts(t *testing.T) *costEnv {
	t.Helper()
	root := standInBdRoot(t)
	e := &costEnv{sessions: t.TempDir(), transcripts: filepath.Join(root, "transcripts"), stderr: &syncBuffer{}}
	e.opts = []server.Option{server.WithTranscripts(e.transcripts)}
	e.beadEnv = serveBeadWith(t, root, e.sessions, e.stderr, heldBdLimit, e.opts)
	return e
}

// restarted stops docket and starts it on the same log, with the options added.
func (e *costEnv) restarted(opts ...server.Option) {
	e.t.Helper()
	e.srv.Close()
	e.stop()
	e.beadEnv = serveBeadWith(e.t, e.root, e.sessions, e.stderr, heldBdLimit, append(e.opts, opts...))
}

func (e *costEnv) docket() *server.Server {
	e.t.Helper()
	docket, ok := e.handler.(*server.Server)
	require.True(e.t, ok, "setup: expected the handler to be the server")
	return docket
}

func (e *costEnv) logCosts() {
	e.t.Helper()
	ctx, cancel := context.WithTimeout(e.t.Context(), 30*time.Second)
	defer cancel()
	e.docket().LogCosts(ctx)
}

// logCostsApart takes a cost look off the test's goroutine; the channel is closed once the cost
// look has returned.
func (e *costEnv) logCostsApart() <-chan struct{} {
	e.t.Helper()
	docket, ctx := e.docket(), e.t.Context()
	done := make(chan struct{})
	var group sync.WaitGroup
	group.Go(func() {
		defer close(done)
		docket.LogCosts(ctx)
	})
	e.t.Cleanup(func() { group.Wait() })
	return done
}

// known makes dir a project docket finds, by a unit of work in it.
func (e *costEnv) known(dir string) {
	e.t.Helper()
	unit := "unit-" + filepath.Base(dir)
	writeFile(e.t, filepath.Join(e.sessions, unit+".json"), `{"pid":`+strconv.Itoa(os.Getpid())+`,"sessionId":"s-live","cwd":`+mustJSONString(dir)+`}`)
	writeRecord(e.t, recordPath(dir, unit), "version: 1\nunit: "+unit+"\nproject: "+dir+"\ntitle: A unit\n"+working+liveRecord)
}

// knownProject is a new project that docket finds.
func (e *costEnv) knownProject(name string) string {
	e.t.Helper()
	dir := e.project(name, "")
	e.known(dir)
	return dir
}

type closedRecord struct {
	ID      string    `json:"id"`
	Title   string    `json:"title"`
	Type    string    `json:"issue_type"`
	Status  string    `json:"status"`
	Created time.Time `json:"created_at"`
	Started time.Time `json:"started_at"`
	Closed  time.Time `json:"closed_at"`
	Parent  string    `json:"parent,omitempty"`
}

// closedAt is a bead as bd lists one closed then, an hour after it was started.
func closedAt(id string, at time.Time) closedRecord {
	return closedRecord{ID: id, Title: "Bead " + id, Type: "feature", Status: "closed",
		Created: at.Add(-24 * time.Hour), Started: at.Add(-time.Hour), Closed: at}
}

// lists makes the beads what bd lists in the project.
func (e *costEnv) lists(dir string, beads ...closedRecord) {
	e.t.Helper()
	e.write(dir, ".list.json", mustJSONString(beads))
}

// transcriptDir is the folder of the transcripts of a worktree of the bead,
// named as Claude Code names it.
func (e *costEnv) transcriptDir(root, id string) string {
	name := strings.Map(func(r rune) rune {
		if r <= unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			return r
		}
		return '-'
	}, root+"/.claude/worktrees/"+id+"-cost")
	return filepath.Join(e.transcripts, name)
}

// transcriptRows is a session of four minutes and seven output tokens.
const transcriptRows = `{"type":"user","timestamp":"2026-12-20T09:10:00Z"}
{"type":"assistant","timestamp":"2026-12-20T09:14:00Z","message":{"id":"m1","model":"opus","usage":{"input_tokens":1,"cache_read_input_tokens":3,"output_tokens":7}}}
`

// transcribed writes a transcript for each of the beads of the project.
func (e *costEnv) transcribed(root string, ids ...string) {
	e.t.Helper()
	for _, id := range ids {
		writeFile(e.t, filepath.Join(e.transcriptDir(root, id), "s.jsonl"), transcriptRows)
	}
}

// costLine is a bead.cost line of the log.
type costLine struct {
	Session string
	Data    map[string]any
}

func (e *costEnv) costLines() []costLine {
	e.t.Helper()
	var lines []costLine
	for _, l := range e.logged() {
		if l.Action == "bead.cost" {
			lines = append(lines, costLine{Session: l.Session, Data: decodeMap(e.t, string(l.Data))})
		}
	}
	return lines
}

// printed is the line that holds what script/cost prints for the bead, as bd of
// the project at root lists it now, counted by the rule of today.
func (e *costEnv) printed(root, id string) costLine {
	e.t.Helper()
	beads, err := cost.ReadBeads([]byte(readText(e.t, filepath.Join(root, ".list.json"))))
	require.NoError(e.t, err, "setup: read the beads")
	found, err := cost.Find(e.transcripts, root, beads)
	require.NoError(e.t, err, "setup: find the transcripts")
	line, ok, _, err := found.Line(id, time.Time{})
	require.NoError(e.t, err, "setup: read the transcripts of %s", id)
	require.True(e.t, ok, "setup: expected a line for %s", id)
	data := decodeMap(e.t, mustJSONString(line))
	data["project"] = root
	data["rule"] = float64(2)
	return costLine{Data: data}
}

func (e *costEnv) listCalls() []string {
	e.t.Helper()
	return callsOfKind(e.calls(), listCall)
}

func requireDone(t *testing.T, done <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		require.FailNow(t, "expected "+what+" to return")
	}
}

func TestLogCosts_logs_what_a_landed_bead_that_has_a_transcript_took(t *testing.T) {
	t.Parallel()
	e := startCosts(t)
	alpha := e.knownProject("alpha")
	// al-2 has a parent, which the line of a bead without a transcript leaves out.
	without := closedAt("al-2", landedAt)
	without.Parent = "al-1"
	e.lists(alpha, closedAt("al-1", landedAt), without)
	// Before Claude Code has written any transcript, nothing is logged.
	e.clock.hold(landedAt.Add(61 * time.Minute))
	e.logCosts()
	require.Contains(t, e.stderr.String(), "cannot read any transcripts: ", "expected it said of all projects")
	e.transcribed(alpha, "al-1")
	agent := filepath.Join(e.transcriptDir(alpha, "al-1"), "s", "subagents", "agent-a1")
	writeFile(t, agent+".meta.json", `{"agentType":"bjornstack:green","description":"Make al-1 pass"}`)
	writeFile(t, agent+".jsonl", `{"type":"user","timestamp":"2026-12-20T09:20:00Z"}
{"type":"assistant","timestamp":"2026-12-20T09:23:00Z","message":{"id":"m2","model":"sonnet","usage":{"input_tokens":11,"cache_creation_input_tokens":2,"cache_read_input_tokens":17,"output_tokens":19}}}
`)
	// A project with no folder of transcripts, of which no line is logged.
	e.lists(e.knownProject("beta"), closedAt("be-1", landedAt))

	e.logCosts()

	want := costLine{Data: decodeMap(t, `{
		"project":`+mustJSONString(alpha)+`,
		"bead":"al-1","title":"Bead al-1","type":"feature","closedAt":"2026-12-20T10:00:00Z",
		"rule":2,"deliveryMinutes":60,"workingMinutes":7,
		"models":{
			"opus":{"outputTokens":7,"freshInputTokens":1,"cachedInputTokens":3,"writtenInputTokens":0},
			"sonnet":{"outputTokens":19,"freshInputTokens":13,"cachedInputTokens":17,"writtenInputTokens":2}},
		"roles":[
			{"role":"main","runs":1,"workingMinutes":4,"purposes":[],
				"models":{"opus":{"outputTokens":7,"freshInputTokens":1,"cachedInputTokens":3,"writtenInputTokens":0}}},
			{"role":"bjornstack:green","runs":1,"workingMinutes":3,"purposes":["Make al-1 pass"],
				"models":{"sonnet":{"outputTokens":19,"freshInputTokens":13,"cachedInputTokens":17,"writtenInputTokens":2}}}]}`)}
	none := costLine{Data: decodeMap(t, `{"project":`+mustJSONString(alpha)+`,"bead":"al-2","title":"Bead al-2","type":"feature",
		"closedAt":"2026-12-20T10:00:00Z","rule":2,"none":true}`)}
	require.Equal(t, []costLine{want, none}, e.costLines(), "expected what al-1 took, and that al-2 has no transcript")
}

// countedByTheOldRule makes the folder of e what the docket before the rule left
// of al-1: its bead.cost line, and trends.json in place of costs.json.
func (e *costEnv) countedByTheOldRule(project, trends string) {
	e.t.Helper()
	e.srv.Close()
	e.stop()
	row := `{"seq":` + strconv.Itoa(len(e.logged())+1) + `,"at":"2026-12-20T11:00:00Z","session":"","action":"bead.cost","data":{` +
		`"project":` + mustJSONString(project) + `,"bead":"al-1","title":"Bead al-1","type":"feature","closedAt":"2026-12-20T10:00:00Z",` +
		`"deliveryMinutes":60,"workingMinutes":4,"models":{},"roles":[]}}`
	writeFile(e.t, e.path, readText(e.t, e.path)+row+"\n")
	// A start and a stop write the state files of the line.
	e.restarted()
	e.srv.Close()
	e.stop()
	require.NoError(e.t, os.Remove(filepath.Join(e.root, "projection", "costs.json")), "setup: remove costs.json")
	writeFile(e.t, filepath.Join(e.root, "projection", "trends.json"), trends)
}

func TestLogCosts_counts_a_bead_counted_by_the_old_rule_again(t *testing.T) {
	t.Parallel()
	e := startCosts(t)
	e.opts = append(e.opts, daily(e.path))
	e.restarted()
	alpha := e.knownProject("alpha")
	bead := closedAt("al-1", landedAt)
	bead.Parent = "al-9"
	e.lists(alpha, bead, closedRecord{ID: "al-9", Title: "Parser", Type: "epic", Status: "open"})
	writeFile(t, filepath.Join(e.transcriptDir(alpha, "al-1"), "s.jsonl"), `{"type":"user","timestamp":"2026-12-20T09:10:00Z"}
{"type":"assistant","timestamp":"2026-12-20T09:14:00Z","message":{"id":"m1","model":"opus","usage":{"input_tokens":10,"cache_creation_input_tokens":40,"cache_read_input_tokens":200,"output_tokens":30}}}
`)
	const trends = `{"format":2,"seq":1,"state":{"Projects":{}}}`
	e.countedByTheOldRule(alpha, trends)
	e.restarted()
	// The day of the old line, so that the log goes on in the same file.
	e.clock.hold(landedAt.Add(2 * time.Hour))

	e.logCosts()

	lines := e.costLines()
	require.Len(t, lines, 2, "expected one line more than the old one")
	require.Equal(t, decodeMap(t, `{
		"project":`+mustJSONString(alpha)+`,
		"bead":"al-1","title":"Bead al-1","type":"feature","closedAt":"2026-12-20T10:00:00Z",
		"rule":2,"parent":{"id":"al-9","title":"Parser"},
		"deliveryMinutes":60,"workingMinutes":4,
		"models":{"opus":{"outputTokens":30,"freshInputTokens":50,"cachedInputTokens":200,"writtenInputTokens":40}},
		"roles":[{"role":"main","runs":1,"workingMinutes":4,"purposes":[],
			"models":{"opus":{"outputTokens":30,"freshInputTokens":50,"cachedInputTokens":200,"writtenInputTokens":40}}}]}`),
		lines[1].Data, "expected al-1 counted by the new rule")
	require.Equal(t, decodeMap(t, `{"Projects":{`+mustJSONString(alpha)+`:{"Beads":{"al-1":{
		"id":"al-1","title":"Bead al-1","type":"feature","closedAt":"2026-12-20T10:00:00Z","deliveryMinutes":60,"workingMinutes":4,
		"parent":{"id":"al-9","title":"Parser"},
		"roles":[{"role":"main","runs":1,"workingMinutes":4,"newInput":10,"writtenInput":40,"cachedInput":200,"output":30}]}}}}}`),
		e.costsKept(), "expected costs.json to hold al-1")
	require.JSONEq(t, trends, readText(t, filepath.Join(e.root, "projection", "trends.json")), "expected trends.json left as it was")
}

// costsKept is what costs.json holds.
func (e *costEnv) costsKept() map[string]any {
	e.t.Helper()
	var file struct {
		State map[string]any `json:"state"`
	}
	require.NoError(e.t, json.Unmarshal([]byte(readText(e.t, filepath.Join(e.root, "projection", "costs.json"))), &file, logjson.Reading), "expected a JSON state file")
	return file.State
}

func TestLogCosts_logs_a_bead_closed_just_now_at_the_first_cost_look_an_hour_after(t *testing.T) {
	t.Parallel()
	e := startCosts(t)
	alpha := e.knownProject("alpha")
	e.lists(alpha, closedAt("al-1", landedAt))
	e.transcribed(alpha, "al-1")
	e.clock.hold(landedAt.Add(10 * time.Minute))
	e.logCosts()
	require.Empty(t, e.costLines(), "expected a bead closed 10 minutes ago to wait")
	e.clock.hold(landedAt.Add(time.Hour))

	e.logCosts()

	require.Equal(t, []costLine{e.printed(alpha, "al-1")}, e.costLines(), "expected al-1 an hour after it closed")
}

// pastWork is a project with three beads closed last week, al-2 first and al-1
// last.
func pastWork(e *costEnv) string {
	e.t.Helper()
	alpha := e.knownProject("alpha")
	e.lists(alpha, closedAt("al-1", landedAt.Add(2*time.Hour)), closedAt("al-2", landedAt), closedAt("al-3", landedAt.Add(time.Hour)))
	e.transcribed(alpha, "al-1", "al-2", "al-3")
	return alpha
}

func TestLogCosts_logs_past_work_once_oldest_first_also_after_a_restart(t *testing.T) {
	t.Parallel()
	e := startCosts(t)
	alpha := pastWork(e)
	e.logCosts()
	e.restarted()

	e.logCosts()

	want := []costLine{e.printed(alpha, "al-2"), e.printed(alpha, "al-3"), e.printed(alpha, "al-1")}
	require.Equal(t, want, e.costLines(), "expected each bead once, the one closed first before the others")
}

// stopAfterFirstCost has docket told it is stopping once the log holds a
// bead.cost line.
func (e *costEnv) stopAfterFirstCost() {
	path, stopping := e.path, e.stopping
	e.env.log.onAppend = func() {
		raw, err := os.ReadFile(path)
		if err == nil && strings.Contains(string(raw), `"action":"bead.cost"`) {
			stopping()
		}
	}
}

func TestLogCosts_stopped_after_the_first_bead_goes_on_where_it_was_at_the_next_start(t *testing.T) {
	t.Parallel()
	e := startCosts(t)
	alpha := pastWork(e)
	e.stopAfterFirstCost()
	e.logCosts()
	require.Equal(t, []costLine{e.printed(alpha, "al-2")}, e.costLines(), "expected the stopped cost look to have logged the first alone")
	e.restarted()

	e.logCosts()

	want := []costLine{e.printed(alpha, "al-2"), e.printed(alpha, "al-3"), e.printed(alpha, "al-1")}
	require.Equal(t, want, e.costLines(), "expected each bead once")
}

func TestLogCosts_after_a_new_log_file_logs_a_bead_no_more_and_the_state_file_keeps_its_cost(t *testing.T) {
	t.Parallel()
	e := startCosts(t)
	dailyOption := daily(e.path)
	e.restarted(dailyOption)
	alpha := e.knownProject("alpha")
	e.lists(alpha, closedAt("al-1", landedAt))
	e.transcribed(alpha, "al-1")
	e.logCosts()
	require.Len(t, e.costLines(), 1, "setup: expected al-1 to be logged")
	e.startNewFile()
	e.logCosts()
	require.Empty(t, e.costLines(), "expected the new file to hold no line for al-1")
	e.restarted(dailyOption)

	e.logCosts()

	require.Empty(t, e.costLines(), "expected no line for al-1 after the restart")
	require.Equal(t, decodeMap(t, `{"Projects":{`+mustJSONString(alpha)+`:{"Beads":{"al-1":{
		"id":"al-1","title":"Bead al-1","type":"feature","closedAt":"2026-12-20T10:00:00Z","deliveryMinutes":60,"workingMinutes":4,
		"roles":[{"role":"main","runs":1,"workingMinutes":4,"newInput":1,"writtenInput":0,"cachedInput":3,"output":7}]}}}}}`), e.costsKept(), "expected the state file to hold the cost of al-1")
}

func TestLogCosts_logs_a_bead_reopened_and_closed_again_a_second_time(t *testing.T) {
	t.Parallel()
	e := startCosts(t)
	alpha := e.knownProject("alpha")
	e.lists(alpha, closedAt("al-1", landedAt))
	e.transcribed(alpha, "al-1")
	e.logCosts()
	first := e.printed(alpha, "al-1")
	again := landedAt.Add(24 * time.Hour)
	e.lists(alpha, closedAt("al-1", again))
	e.clock.hold(again.Add(time.Hour))

	e.logCosts()

	require.Equal(t, []costLine{first, e.printed(alpha, "al-1")}, e.costLines(), "expected a line for each closing")
}

func TestLogCosts_goes_on_past_a_project_whose_bd_fails_and_tries_it_again(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		failure string
		named   bool
	}{
		{name: "naming it on stderr", failure: "Error: database is locked\n", named: true},
		{name: "in silence where there is no beads database", failure: "Error: no beads database found\n", named: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startCosts(t)
			alpha, beta := e.knownProject("alpha"), e.knownProject("beta")
			e.lists(alpha, closedAt("al-1", landedAt))
			e.lists(beta, closedAt("be-1", landedAt))
			e.transcribed(alpha, "al-1")
			e.transcribed(beta, "be-1")
			e.write(alpha, ".listfail", tt.failure)
			e.logCosts()
			require.Equal(t, []costLine{e.printed(beta, "be-1")}, e.costLines(), "expected the bead of beta alone")
			require.Equal(t, tt.named, strings.Contains(e.stderr.String(), "alpha"), "expected alpha named or not, got stderr %q", e.stderr.String())
			require.NoError(t, os.Remove(filepath.Join(alpha, ".listfail")), "setup: let bd work in alpha")

			e.logCosts()

			require.Equal(t, []costLine{e.printed(beta, "be-1"), e.printed(alpha, "al-1")}, e.costLines(), "expected the bead of alpha too")
		})
	}
}

// heldStderr is a stderr that holds whoever writes the message to it, until it
// is released.
type heldStderr struct {
	syncBuffer

	on               string
	reached, release chan struct{}
}

func (h *heldStderr) Write(p []byte) (int, error) {
	if strings.Contains(string(p), h.on) {
		h.reached <- struct{}{}
		select {
		case <-h.release:
		// Bounded, so that a failed test does not hang the run.
		case <-time.After(30 * time.Second):
		}
	}
	return h.syncBuffer.Write(p)
}

func TestLogCosts_answers_requests_between_reading_a_beads_transcripts_and_logging_it(t *testing.T) {
	t.Parallel()
	e := startCosts(t)
	// Written once al-1's transcripts are read and before al-1 is logged.
	held := &heldStderr{on: "passed over 1 rows that are not JSON", reached: make(chan struct{}, 1), release: make(chan struct{})}
	e.restarted(server.WithStderr(held))
	alpha := e.knownProject("alpha")
	e.lists(alpha, closedAt("al-1", landedAt))
	writeFile(t, filepath.Join(e.transcriptDir(alpha, "al-1"), "s.jsonl"), transcriptRows+"not JSON\n")
	done := e.logCostsApart()
	release := sync.OnceFunc(func() { close(held.release) })
	// Runs before the wait for the cost look.
	t.Cleanup(release)
	testsetup.RequireReceived(t, held.reached, 1, "cost looks that read the transcripts of al-1")

	board := e.within(5*time.Second, "the board", e.tryBoard)
	written := e.within(5*time.Second, "a request that writes a line", func() (reply, error) {
		return e.tryExec(jsonRequest("POST", "/api/sessions/other/off", "", `{}`))
	})

	require.Equal(t, 200, board.status, "expected the board, got %s", board.body)
	require.Equal(t, 200, written.status, "expected the line written, got %s", written.body)
	require.Empty(t, e.costLines(), "expected al-1 not logged yet")
	release()
	requireDone(t, done, "the cost look")
	require.Len(t, e.costLines(), 1, "expected al-1 logged once it was let go on")
}

func TestLogCosts_two_at_once_log_a_bead_once(t *testing.T) {
	t.Parallel()
	e := startCosts(t)
	alpha := e.knownProject("alpha")
	e.lists(alpha, closedAt("al-1", landedAt))
	e.transcribed(alpha, "al-1")
	e.write(alpha, ".holdlist", "")
	first, second := e.logCostsApart(), e.logCostsApart()
	awaitCount(t, 1, "bd lists", func() (int, error) {
		calls, err := e.tryCalls()
		return len(callsOfKind(calls, listCall)), err
	})
	require.Never(t, func() bool {
		calls, err := e.tryCalls()
		return err != nil || len(callsOfKind(calls, listCall)) > 1
	}, 300*time.Millisecond, 10*time.Millisecond, "expected the second cost look to wait for the first")

	require.NoError(t, os.Remove(filepath.Join(alpha, ".holdlist")), "setup: let bd answer")

	requireDone(t, first, "the first cost look")
	requireDone(t, second, "the second cost look")
	require.Equal(t, []costLine{e.printed(alpha, "al-1")}, e.costLines(), "expected al-1 once")
}

func TestLogCosts_is_ended_by_Close_with_its_bd_run(t *testing.T) {
	t.Parallel()
	e := startCosts(t)
	alpha := e.knownProject("alpha")
	require.NoError(t, os.MkdirAll(e.transcripts, 0o700), "setup: make the projects folder")
	e.write(alpha, ".hanglist", "")
	e.write(alpha, ".hunglists", "")
	hung := filepath.Join(alpha, ".hunglists")
	done := e.logCostsApart()
	t.Cleanup(func() { killAll(t, hung) })
	awaitCount(t, 2, "hung processes", func() (int, error) {
		pids, err := pidsIn(hung)
		return len(pids), err
	})
	stop, closed := e.stop, make(chan struct{})
	e.stopping()

	var group sync.WaitGroup
	group.Go(func() {
		defer close(closed)
		stop()
	})

	requireDone(t, closed, "Close")
	requireDone(t, done, "the cost look")
	group.Wait()
	pids, err := pidsIn(hung)
	require.NoError(t, err, "expected to read the ids of the bd processes")
	require.Eventually(t, func() bool {
		return syscall.Kill(pids[0], 0) != nil && syscall.Kill(pids[1], 0) != nil
	}, 5*time.Second, 10*time.Millisecond, "expected bd and its child %v to have ended", pids)
}

func TestLogCosts_counts_a_worktree_under_its_main_checkout_once(t *testing.T) {
	t.Parallel()
	e := startCosts(t)
	shop, err := filepath.EvalSymlinks(e.project("shop", ""))
	require.NoError(t, err, "setup: resolve the project")
	gitIn(t, shop, "init", "-q")
	gitIn(t, shop, "commit", "-q", "--allow-empty", "-m", "start")
	gitIn(t, shop, "worktree", "add", "-q", ".claude/worktrees/al-9")
	e.known(shop)
	e.known(filepath.Join(shop, ".claude", "worktrees", "al-9"))
	e.lists(shop, closedAt("al-1", landedAt))
	e.transcribed(shop, "al-1")

	e.logCosts()

	require.Equal(t, []costLine{e.printed(shop, "al-1")}, e.costLines(), "expected al-1 once, of the main checkout")
	require.Equal(t, []string{shop + "|list\x00--all\x00--json\x00--limit\x000"}, e.listCalls(), "expected one list, in the main checkout")
}

func TestLogCosts_leaves_out_a_project_git_cannot_tell_the_main_checkout_of_and_logs_the_others(t *testing.T) {
	t.Parallel()
	e := startCosts(t)
	alpha, beta := e.knownProject("alpha"), e.knownProject("beta")
	gitIn(t, alpha, "init", "-q")
	writeFile(t, filepath.Join(alpha, ".git", "config"), "[broken\n")
	e.lists(alpha, closedAt("al-1", landedAt))
	e.lists(beta, closedAt("be-1", landedAt))
	e.transcribed(alpha, "al-1")
	e.transcribed(beta, "be-1")

	e.logCosts()

	require.Equal(t, []costLine{e.printed(beta, "be-1")}, e.costLines(), "expected the bead of beta alone")
	require.Contains(t, e.stderr.String(), "cannot find the main checkout of "+alpha+": ", "expected alpha named on stderr")
}

func TestLogCosts_without_a_folder_of_transcripts_runs_no_bd(t *testing.T) {
	t.Parallel()
	e := startCosts(t)
	e.opts = nil
	e.restarted()
	alpha := e.knownProject("alpha")
	e.lists(alpha, closedAt("al-1", landedAt))

	e.logCosts()

	require.Empty(t, e.listCalls(), "expected no bd list")
}

// awaitCostLines waits until the log holds so many bead.cost lines.
func (e *costEnv) awaitCostLines(n int) {
	e.t.Helper()
	awaitCount(e.t, n, "bead.cost lines", func() (int, error) {
		raw, err := os.ReadFile(e.path)
		return strings.Count(string(raw), `"action":"bead.cost"`), err
	})
}

// tick has the loop of the cost looks take a tick, which it does between two of
// them.
func tick(t *testing.T, ticks chan<- time.Time) {
	t.Helper()
	select {
	case ticks <- landedAt:
	case <-time.After(10 * time.Second):
		require.FailNow(t, "expected the server's loop to take the tick")
	}
}

func TestServer_Watch_logs_costs_at_once_and_again_at_each_tick(t *testing.T) {
	t.Parallel()
	e := startCosts(t)
	ticks := make(chan time.Time)
	e.restarted(server.WithCostLooks(ticks))
	alpha := e.knownProject("alpha")
	e.lists(alpha, closedAt("al-1", landedAt), closedAt("al-2", landedAt.Add(50*time.Minute)))
	e.transcribed(alpha, "al-1", "al-2")
	e.clock.hold(landedAt.Add(61 * time.Minute))
	e.docket().Watch(t.Context())
	// al-1 is logged by the first cost look, which al-2, closed 11 minutes ago, is not due at.
	e.awaitCostLines(1)
	e.clock.hold(landedAt.Add(2 * time.Hour))

	tick(t, ticks)
	// Taken once the cost look of the tick before is over: the loop goes on.
	tick(t, ticks)

	e.awaitCostLines(2)
	require.Equal(t, []costLine{e.printed(alpha, "al-1"), e.printed(alpha, "al-2")}, e.costLines(), "expected al-2 at a later cost look")
}
