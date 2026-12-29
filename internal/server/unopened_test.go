// Black-box budget: only the first scenario of the story runs on a server, the
// ask that names a missing file. The order of a call's steps, its time limit and
// which files are named are tested in internal/askcall. Which texts are paths is
// tested in internal/richtext, and which of a call's, in which order, in
// internal/thread.

package server_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// askingWhy is session s1's call from the project with one ask of the why.
func askingWhy(project, why string) call {
	return okCall(okAsk("Which port?").with(func(a *ask) { a.Why = why })).with(func(c *call) { c.Project = project })
}

// shopOfS1 is a server with a git project that holds web/a.go and in which
// session s1 runs.
func shopOfS1(t *testing.T) (*fileEnv, string) {
	t.Helper()
	f := startFiles(t)
	shop := f.project("shop")
	f.put(shop, "web/a.go", cartText)
	f.sessionFile(`{"sessionId":"s1","cwd":` + jsonString(t, shop) + `}`)
	return f, shop
}

// unopenedReply is the reply to s1's first ask when the entries, each a JSON
// object, did not open.
func unopenedReply(entries ...string) string {
	return `{"ids":["c1"],"url":"` + docketURL + `","unopened":[` + strings.Join(entries, ",") + `]}`
}

func unopened(t *testing.T, path, why string) string {
	t.Helper()
	return `{"path":` + jsonString(t, path) + `,"why":` + jsonString(t, why) + `}`
}

func TestServer_an_ask_that_names_a_missing_file_is_posted_and_its_reply_names_the_file_and_why(t *testing.T) {
	t.Parallel()
	f, shop := shopOfS1(t)

	got := f.postCall(askingWhy(shop, "See web/a.go and web/gone.go:12"))

	f.requireJSON(unopenedReply(unopened(t, "web/gone.go", "web/gone.go was not found in "+shop)), got, 200)
	require.Equal(t, map[string]string{"c1": "open"}, f.statuses(), "expected the ask on the docket")
	require.Equal(t, []string{"asks.posted"}, f.loggedActions(), "expected no line for the files that were tried")
}
