// GET /api/trends, which the Trends section reads. It answers from the state
// docket keeps and lists the workspace, the one thing of its own that can fail:
// a test drives each, over costs a cost look logged, and one the refusal of a
// day. Which project, days, stories and spreads it answers with, and which days
// it refuses, are rules of internal/trend.

package server_test

import (
	"encoding/json/v2"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/log/projection"
	"docket/internal/server"
)

func TestTrends_answers_with_the_stories_of_the_project_asked_without_running_bd(t *testing.T) {
	t.Parallel()
	e := startCosts(t)
	e.restarted(server.WithDailyLog(time.FixedZone("east", 2*60*60), projection.Beside(e.path)))
	alpha, beta := e.knownProject("alpha"), e.knownProject("beta")
	// al-1 closes late on the 20th in UTC, the 21st in docket's zone.
	e.lists(alpha, closedAt("al-1", time.Date(2026, time.December, 20, 23, 0, 0, 0, time.UTC)))
	e.lists(beta, closedAt("be-1", time.Date(2026, time.December, 21, 10, 0, 0, 0, time.UTC)))
	e.transcribed(alpha, "al-1")
	e.transcribed(beta, "be-1")
	e.clock.hold(time.Date(2026, time.December, 22, 12, 0, 0, 0, time.UTC))
	e.logCosts()
	bdRuns := len(e.calls())

	got := e.do(http.MethodGet, "/api/trends?project=alpha", "page-1", "")

	require.Equal(t, http.StatusOK, got.status, "expected the trends: %s", got.body)
	require.JSONEq(t, `{"day":"2026-12-21","relative":"yesterday","after":"now","standOutFactor":2,
		"project":"alpha","folder":`+mustJSONString(alpha)+`,"projects":["alpha","beta"],"days":["2026-12-21"],
		"metrics":[
			{"name":"Working time","unit":"minutes","days":[{"typical":4}]},
			{"name":"Agents' tokens","unit":"tokens","days":[null]},
			{"name":"Main session's tokens","unit":"tokens","days":[{"typical":11}]},
			{"name":"Delivery time","unit":"minutes","days":[{"typical":60}]}],
		"stories":[{"id":"al-1","title":"Bead al-1","day":"2026-12-21","time":"01:00","values":[4,null,11,60]}],
		"discuss":{"latest":true,"stories":[{"id":"al-1","title":"Bead al-1","workingMinutes":4,"mainTokens":11}]},
		"verdict":{"heading":"Too early to tell","stories":1,"needed":30,"full":120,"lines":[
			{"name":"Working time","unit":"minutes","have":1},
			{"name":"Agents' tokens","unit":"tokens","have":0},
			{"name":"Main session's tokens","unit":"tokens","have":1},
			{"name":"Delivery time","unit":"minutes","have":1}]}}`,
		got.body, "expected alpha's")
	require.Len(t, e.calls(), bdRuns, "expected no run of bd")
}

func TestTrends_tells_the_name_to_start_a_session_under_and_the_workspace(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, workspace, startAs, shown string
	}{
		{name: "a project in the workspace", workspace: "projects", startAs: "alpha", shown: "~/projects"},
		{name: "a project outside it", workspace: "elsewhere", startAs: "", shown: "~/elsewhere"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startCosts(t)
			alpha := e.knownProject("alpha")
			e.lists(alpha, closedAt("al-1", time.Date(2026, time.December, 20, 10, 0, 0, 0, time.UTC)))
			e.transcribed(alpha, "al-1")
			require.NoError(t, os.MkdirAll(filepath.Join(e.root, "elsewhere"), 0o755), "setup: make the other workspace")
			e.clock.hold(time.Date(2026, time.December, 22, 12, 0, 0, 0, time.UTC))
			e.logCosts()
			e.restarted(server.WithWorkspace(filepath.Join(e.root, tt.workspace)), server.WithHome(e.root))

			got := e.do(http.MethodGet, "/api/trends", "page-1", "")

			var reply struct {
				StartAs   string `json:"startAs"`
				Workspace string `json:"workspace"`
			}
			require.NoError(t, json.Unmarshal([]byte(got.body), &reply), "expected the trends: %s", got.body)
			require.Equal(t, []string{tt.startAs, tt.shown}, []string{reply.StartAs, reply.Workspace}, "expected the name and the workspace")
		})
	}
}

func TestTrends_answers_without_a_name_to_start_under_when_the_workspace_cannot_be_listed(t *testing.T) {
	t.Parallel()
	e := startCosts(t)
	alpha := e.knownProject("alpha")
	e.lists(alpha, closedAt("al-1", time.Date(2026, time.December, 20, 10, 0, 0, 0, time.UTC)))
	e.transcribed(alpha, "al-1")
	e.clock.hold(time.Date(2026, time.December, 22, 12, 0, 0, 0, time.UTC))
	e.logCosts()
	e.restarted(server.WithWorkspace(filepath.Join(e.root, "gone")), server.WithHome(e.root))

	got := e.do(http.MethodGet, "/api/trends", "page-1", "")

	require.Equal(t, http.StatusOK, got.status, "expected the trends: %s", got.body)
	var reply struct {
		Project   string `json:"project"`
		StartAs   string `json:"startAs"`
		Workspace string `json:"workspace"`
	}
	require.NoError(t, json.Unmarshal([]byte(got.body), &reply), "expected the trends: %s", got.body)
	require.Equal(t, []string{"alpha", "", "~/gone"}, []string{reply.Project, reply.StartAs, reply.Workspace}, "expected no name to start under")
	require.Contains(t, e.stderr.String(), "cannot list the projects in ", "expected the failure on stderr")
}

func TestTrends_refuses_a_day_there_is_none_to_show_of(t *testing.T) {
	t.Parallel()
	e := fresh(t)

	got := e.do(http.MethodGet, "/api/trends?day=soon", "page-1", "")

	require.Equal(t, http.StatusBadRequest, got.status, "expected a refusal: %s", got.body)
	require.JSONEq(t, `{"error":"day must be now or a date up to today as 2006-01-02, got \"soon\""}`, got.body, "expected why")
}

func TestServer_the_page_at_trends_is_the_board_shell_with_the_trends_view(t *testing.T) {
	t.Parallel()
	e := fresh(t)

	got := e.do(http.MethodGet, "/trends", "", "")

	require.Equal(t, http.StatusOK, got.status, "expected the shell to be served, got body %s", got.body)
	require.Equal(t, []bool{true, true, true}, []bool{pageFlag.MatchString(got.body), strings.Contains(got.body, `view: "trends"`), strings.Contains(got.body, `trends: "/trends"`)},
		"expected a page id, the trends view in the flags and the path of Trends among the screens")
}
