// GET /api/trends, which the Trends section reads. It answers from the state
// docket keeps and has nothing of its own that can fail, so one test drives it,
// over costs a cost look logged, and one the refusal. Which project, days,
// stories and spreads it answers with, and which days it refuses, are rules of
// internal/trend.

package server_test

import (
	"net/http"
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
	require.JSONEq(t, `{"day":"2026-12-21","relative":"yesterday","after":"now",
		"project":"alpha","folder":`+mustJSONString(alpha)+`,"projects":["alpha","beta"],"days":["2026-12-21"],
		"metrics":[
			{"name":"Working time","unit":"minutes","days":[{"typical":4}]},
			{"name":"Agents' tokens","unit":"tokens","days":[null]},
			{"name":"Main session's tokens","unit":"tokens","days":[{"typical":11}]},
			{"name":"Delivery time","unit":"minutes","days":[{"typical":60}]}],
		"stories":[{"id":"al-1","title":"Bead al-1","day":"2026-12-21","time":"01:00","values":[4,null,11,60]}],
		"verdict":{"heading":"Too early to tell","stories":1,"needed":30,"full":120,"lines":[
			{"name":"Working time","unit":"minutes","have":1},
			{"name":"Agents' tokens","unit":"tokens","have":0},
			{"name":"Main session's tokens","unit":"tokens","have":1},
			{"name":"Delivery time","unit":"minutes","have":1}]}}`,
		got.body, "expected alpha's")
	require.Len(t, e.calls(), bdRuns, "expected no run of bd")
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
