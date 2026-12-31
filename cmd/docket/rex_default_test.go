package main

import (
	"encoding/json/v2"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"docket/internal/testsetup"

	"github.com/stretchr/testify/require"
)

// rexOnPath puts first on PATH a rex that only records its calls and fails, and
// returns the file it records them in.
func rexOnPath(t *testing.T) string {
	t.Helper()
	bin := t.TempDir()
	calls := filepath.Join(bin, "calls")
	testsetup.WriteScript(t, filepath.Join(bin, "rex"), "#!/bin/sh\necho \"$*\" >> '"+calls+"'\nexit 1\n")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return calls
}

// recordedOnPath is what rexOnPath's rex was asked, "" when it never ran.
func recordedOnPath(t *testing.T, calls string) string {
	t.Helper()
	raw, err := os.ReadFile(calls)
	if errors.Is(err, fs.ErrNotExist) {
		return ""
	}
	require.NoError(t, err, "expected to read the calls of the rex on PATH")
	return string(raw)
}

func workspaceWithShop(t *testing.T) string {
	t.Helper()
	workspace := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(workspace, "shop"), 0o755), "expected to make the project")
	return workspace
}

type shopStart struct {
	// Window is the one the start answers with: the stand-in rex names its
	// first "window:w1".
	Window        string
	PathRexCalled string
}

// startShopAt starts a session for the project "shop" on the docket at base, as
// the page does, and returns the window the answer names.
func startShopAt(t *testing.T, base string) string {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, base+"/api/sessions/start", strings.NewReader(`{"project":"shop","mode":"auto","prompt":"fix it"}`))
	require.NoError(t, err, "expected the start request")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Docket-Page", "p1")
	req.Header.Set("Docket-Change", "p1:1")
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err, "expected the start to be answered")
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	require.NoError(t, err, "expected the answer of the start")
	var answer struct {
		Window string `json:"window"`
	}
	require.NoError(t, json.Unmarshal(body, &answer), "expected the answer of the start as JSON, got %q", body)
	t.Logf("the start answered %d %s", res.StatusCode, body)
	return answer.Window
}

func TestStartHelpers_given_no_rex_have_docket_run_the_stand_in(t *testing.T) {
	tests := []struct {
		name string
		// start starts docket through the helper and returns its base URL.
		start func(t *testing.T, workspace string) string
	}{
		{name: "startThrough, which start and startNamed end in", start: func(t *testing.T, workspace string) string {
			t.Helper()
			r := startThrough(t, net.Listen, filepath.Join(t.TempDir(), "log.jsonl"), loopbackOnly, noNames, "-listen", "127.0.0.1", "-port", "0", "-workspace", workspace)
			return "http://127.0.0.1:" + r.waitForPort(t)
		}},
		{name: "startOnLog", start: func(t *testing.T, workspace string) string {
			t.Helper()
			r := startOnLog(t, filepath.Join(t.TempDir(), "log.jsonl"), "-workspace", workspace)
			return "http://127.0.0.1:" + r.waitForPort(t)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := rexOnPath(t)
			base := tt.start(t, workspaceWithShop(t))

			window := startShopAt(t, base)

			got := shopStart{Window: window, PathRexCalled: recordedOnPath(t, calls)}
			require.Equal(t, shopStart{Window: "window:w1"}, got, "expected the start to reach the stand-in rex and not the one on PATH")
		})
	}
}

func TestStartOnLog_given_a_rex_has_docket_run_that_one(t *testing.T) {
	calls := rexOnPath(t)
	rexDir, rex := standInRex(t)
	r := startOnLog(t, filepath.Join(t.TempDir(), "log.jsonl"), "-workspace", workspaceWithShop(t), "-rex", rex)

	window := startShopAt(t, "http://127.0.0.1:"+r.waitForPort(t))

	got := shopStart{Window: window, PathRexCalled: recordedOnPath(t, calls)}
	require.Equal(t, shopStart{Window: "window:w1"}, got, "expected the start to reach a stand-in rex and not the one on PATH")
	require.Equal(t, 1, requireRexRan(t, rexDir, "window new"), "expected the test's own rex to be asked for the window")
}
