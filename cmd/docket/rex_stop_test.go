package main

// A stop of docket while rex is in a step, run through run and started again on
// the same log. The stand-in rex is held by a file the test removes once docket
// has stopped listening, and for a page start not before the stop has cut its
// request off. The other steps and stops are in
// internal/server/rex_stop_test.go.

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/clock"
	"docket/internal/testsetup"
)

// standInRex links the stand-in rex into a directory of its own.
func standInRex(t *testing.T) (dir, rex string) {
	t.Helper()
	dir = t.TempDir()
	script, err := filepath.Abs("../../internal/server/testdata/rex")
	require.NoError(t, err, "expected the path of the stand-in rex")
	rex = filepath.Join(dir, "rex")
	require.NoError(t, os.Symlink(script, rex), "expected to link the stand-in rex")
	return dir, rex
}

// rexRan is how many runs of the command, such as "window new", the stand-in
// in dir has recorded.
func rexRan(dir, command string) (int, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "calls"))
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	ran := 0
	for call := range strings.SplitSeq(string(raw), "\x1e") {
		if strings.HasPrefix(call, strings.ReplaceAll(command, " ", "\x1f")+"\x1f") {
			ran++
		}
	}
	return ran, err
}

// requireRexRan is rexRan that fails the test when the calls cannot be read.
func requireRexRan(t *testing.T, dir, command string) int {
	t.Helper()
	ran, err := rexRan(dir, command)
	require.NoError(t, err, "expected to read the rex calls")
	return ran
}

// awaitRex waits until the stand-in in dir has been asked for the command.
func awaitRex(t *testing.T, dir, command string, limit time.Duration) {
	t.Helper()
	var last testsetup.LastSeen
	var failed error
	require.Eventually(t, func() bool {
		var ran int
		// Off the test's goroutine: a failure is asserted on below.
		ran, failed = rexRan(dir, command)
		last.Set("%d (%v)", ran, failed)
		return failed != nil || ran > 0
	}, limit, 10*time.Millisecond, "expected rex to be asked %q, saw %v", command, &last)
	require.NoError(t, failed, "expected to read the rex calls")
}

// stopWhileHeld stops docket, which listens on port, while the stand-in's file
// hold keeps rex running, removes the file once docket no longer listens and
// returns once run has returned.
func (r *running) stopWhileHeld(t *testing.T, port, hold string) {
	t.Helper()
	stopping := clock.System{}.Start()
	r.cancel()
	var last testsetup.LastSeen
	require.Eventually(t, func() bool {
		conn, err := net.Dial("tcp", "127.0.0.1:"+port)
		last.Set("%v", err)
		if err == nil {
			_ = conn.Close()
		}
		return err != nil
	}, 3*time.Second, 10*time.Millisecond, "expected docket to stop listening, last dial %v", &last)
	// Time for a docket that does not wait for rex to end it and return.
	select {
	case <-r.returned:
	case <-time.After(200 * time.Millisecond):
	}
	require.NoError(t, os.Remove(hold), "expected to release the stand-in rex")
	require.NoError(t, r.result(t, "expected run to return once rex was done"), "expected run to return nil on cancel")
	t.Logf("run returned %v into stopWhileHeld, with a rex step under way", clock.System{}.Since(stopping))
}

func TestRun_stopped_while_rex_opens_a_tab_logs_it_and_answers_the_resend_with_it(t *testing.T) {
	t.Parallel()
	rexDir, rex := standInRex(t)
	workspace := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(workspace, "shop"), 0o755), "expected to make the project")
	args := []string{"-listen", "127.0.0.1", "-port", "0", "-sessions", t.TempDir(), "-rex", rex, "-workspace", workspace}
	const body = `{"project":"shop","mode":"auto","prompt":"fix it"}`
	first := start(t, loopbackOnly, args...)
	port := first.waitForPort(t)
	hold := filepath.Join(rexDir, "hold")
	require.NoError(t, os.WriteFile(hold, nil, 0o600), "expected to hold the stand-in rex")
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://127.0.0.1:"+port+"/api/sessions/start", strings.NewReader(body))
	require.NoError(t, err, "expected the start request")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Docket-Page", "p1")
	req.Header.Set("Docket-Change", "p1:1")
	var requests sync.WaitGroup
	defer requests.Wait()
	defer cancel()
	// The stop cuts the request off before rex is released, so what it gets is of
	// no interest.
	requests.Go(func() {
		res, err := http.DefaultClient.Do(req)
		if err == nil {
			_ = res.Body.Close()
		}
	})
	awaitRex(t, rexDir, "window new", 3*time.Second)

	first.cancel()
	// docket waits 5s for its open requests and then cuts them off: a start
	// released sooner would just be answered.
	requests.Wait()
	first.stopWhileHeld(t, port, hold)
	loggedAtStop := strings.Count(readLog(t, first.log), `"session.started"`)
	second := startNamedOn(t, first.log, loopbackOnly, noNames, args...)
	resent := postAsPage(t, "http://127.0.0.1:"+second.waitForPort(t)+"/api/sessions/start", body)
	stopping := clock.System{}.Start()
	stopErr := second.stop(t)
	took := clock.System{}.Since(stopping)

	t.Logf("run returned %v after the cancel with no rex step under way", took)
	var answer struct {
		Window string `json:"window"`
	}
	require.NoError(t, json.Unmarshal([]byte(resent), &answer), "expected a started session, got %q", resent)
	type outcome struct {
		LoggedAtStop, TabsAsked int
		ResendWindow            string
	}
	got := outcome{LoggedAtStop: loggedAtStop, TabsAsked: requireRexRan(t, rexDir, "window new"), ResendWindow: answer.Window}
	require.Equal(t, outcome{LoggedAtStop: 1, TabsAsked: 1, ResendWindow: "window:w1"}, got, "expected one tab, logged before the stop ended")
	require.NoError(t, stopErr, "expected run to return nil on cancel")
	require.Less(t, took, 2*time.Second, "expected a stop with no rex step under way to return promptly")
}

// docket types no request for a hand-off within 10 seconds of its start, so
// this test waits that long.
func TestRun_stopped_while_Enter_is_pressed_for_the_hand_off_request_logs_it(t *testing.T) {
	t.Parallel()
	landed, rexDir := startLanded(t)
	require.NoError(t, landed.stop(t), "expected run to return nil on cancel")
	// The land is dated long ago, so that the request for its hand-off is due, and
	// at 10:30Z, which is 1 January in UTC, Pacific/Auckland and
	// America/Los_Angeles: docket names a log file by its day in its own timezone.
	aged := regexp.MustCompile(`"at":"[^"]*"`).ReplaceAllString(readLog(t, landed.log), `"at":"2026-01-01T10:30:00Z"`)
	require.NoError(t, os.WriteFile(landed.log, []byte(aged), 0o600), "expected to age the log")
	require.NoError(t, os.Remove(filepath.Join(rexDir, "calls")), "expected to forget the calls of the land")
	hold := filepath.Join(rexDir, "hold-send-key")
	require.NoError(t, os.WriteFile(hold, nil, 0o600), "expected to hold the stand-in rex")
	r := startNamedOn(t, landed.log, loopbackOnly, noNames, "-listen", "127.0.0.1", "-port", "0", "-sessions", t.TempDir(), "-rex", filepath.Join(rexDir, "rex"))
	port := r.waitForPort(t)
	awaitRex(t, rexDir, "send-key -s", 15*time.Second)

	r.stopWhileHeld(t, port, hold)

	type outcome struct{ Typed, Logged int }
	// The line is the last of its log file, as that is of an earlier day.
	closed := filepath.Join(filepath.Dir(landed.log), "log-2026-01-01.jsonl")
	got := outcome{Typed: requireRexRan(t, rexDir, "send -s"), Logged: strings.Count(readLog(t, closed), `"handoff.asked-again"`)}
	require.Equal(t, outcome{Typed: 1, Logged: 1}, got, "expected the request typed once and logged before the stop ended")
}

// readLog is the log as written.
func readLog(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	require.NoError(t, err, "expected to read the log")
	return string(raw)
}
