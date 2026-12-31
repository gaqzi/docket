// The rules of which branches wait: who is next and what is taken. What
// merge.json holds after each line is in internal/things.

package merge_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/log/projection"
	"docket/internal/logjson"
	"docket/internal/logline"
	"docket/internal/merge"
)

func unchanged(l log.Line) (log.Line, error) { return l, nil }

// newQueue returns a Queue and the Set that tells it lines.
func newQueue() (*merge.Queue, *projection.Set) {
	q := merge.New()
	return q, projection.New(unchanged, q.Projection())
}

// requested is the line of the seq with which session hands in the branch.
func requested(t *testing.T, seq int, session, project, branch string) log.Line {
	t.Helper()
	data, err := json.Marshal(logline.MergeRequested{Project: project, Branch: branch, Commit: "1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a0b"}, logjson.Writing)
	require.NoError(t, err, "expected the data of the line to encode")
	return log.Line{Seq: seq, At: time.Date(2026, 3, 10, 8, 0, 0, 0, time.UTC), Session: session, Action: logline.ActionMergeRequested, Data: data}
}

func TestQueue_Waiting_holds_the_branches_of_all_projects_in_the_order_they_came(t *testing.T) {
	q, set := newQueue()
	require.NoError(t, set.Apply(requested(t, 1, "s1", "/w/shop", "fonts")), "expected fonts of shop to be taken")
	require.NoError(t, set.Apply(requested(t, 2, "s2", "/w/till", "fonts")), "expected fonts of till to be taken")
	require.NoError(t, set.Apply(requested(t, 3, "s1", "/w/shop", "cart")), "expected cart to be taken")

	got := q.Waiting()

	require.Equal(t, []merge.Branch{
		{Session: "s1", Project: "/w/shop", Name: "fonts"},
		{Session: "s2", Project: "/w/till", Name: "fonts"},
		{Session: "s1", Project: "/w/shop", Name: "cart"},
	}, got, "expected the branches in the order they came")
}

// named is the nameOf of sessions of which s1 alone is named, "Fonts".
func named(session string) string { return map[string]string{"s1": "Fonts"}[session] }

func TestQueue_MayHandIn_tells_what_a_hand_in_meets(t *testing.T) {
	q, set := newQueue()
	require.NoError(t, set.Apply(requested(t, 1, "s1", "/w/shop", "fonts")), "expected fonts of shop to be taken")
	require.NoError(t, set.Apply(requested(t, 2, "s9", "/w/shop", "menu")), "expected menu of shop to be taken")
	require.NoError(t, set.Apply(requested(t, 3, "s2", "/w/till", "fonts")), "expected fonts of till to be taken")
	require.NoError(t, set.Apply(requested(t, 4, "s1", "/w/shop", "tabs")), "expected tabs of shop to be taken")
	require.NoError(t, set.Apply(log.Line{Seq: 5, Session: "s1", Action: logline.ActionMergeLanded,
		Data: jsontext.Value(`{"project":"/w/shop","branch":"tabs","commit":"c0ffee"}`)}), "expected tabs to be taken as landed")
	for _, tc := range []struct {
		name, session, project, branch string
		landing, waits                 bool
		err                            error
	}{
		{name: "a branch of its own that is being landed", session: "s1", project: "/w/shop", branch: "fonts", landing: true, waits: false,
			err: &log.RefusalError{Kind: log.Conflict, Text: `fonts is being landed. Wait for the message about it, then rebase on main and call the merge tool again. Also write down why you handed it in again: bd -C /home/ba/workspace/docket comments add dk-p096 "<what you changed, and why after the first hand-in>"`}},
		{name: "a branch of its own that has landed and is not told of", session: "s1", project: "/w/shop", branch: "tabs", landing: false, waits: false,
			err: &log.RefusalError{Kind: log.Conflict, Text: `tabs is being landed. Wait for the message about it, then rebase on main and call the merge tool again. Also write down why you handed it in again: bd -C /home/ba/workspace/docket comments add dk-p096 "<what you changed, and why after the first hand-in>"`}},
		{name: "a waiting branch of a named session", session: "s2", project: "/w/shop", branch: "fonts", landing: true, waits: false,
			err: &log.RefusalError{Kind: log.Conflict, Text: "fonts was handed in by Fonts"}},
		{name: "a waiting branch of a session with no name", session: "s2", project: "/w/shop", branch: "menu", landing: false, waits: false,
			err: &log.RefusalError{Kind: log.Conflict, Text: "menu was handed in by s9"}},
		{name: "a waiting branch of its own, of that name of another project", session: "s2", project: "/w/till", branch: "fonts", landing: false, waits: true, err: nil},
		{name: "another branch of the project", session: "s2", project: "/w/shop", branch: "cart", landing: false, waits: false, err: nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			waits, err := q.MayHandIn(tc.session, tc.project, tc.branch, named, tc.landing)

			require.Equal(t, tc.err, err, "expected this refusal, or none")
			require.Equal(t, tc.waits, waits, "expected whether it waits as the session's")
		})
	}
}

func TestQueue_refuses_a_branch_that_waits_already(t *testing.T) {
	q, set := newQueue()
	require.NoError(t, set.Apply(requested(t, 1, "s1", "/w/shop", "fonts")), "expected fonts to be taken")

	err := set.Apply(requested(t, 2, "s2", "/w/shop", "fonts"))

	requireRefused(t, log.Conflict, err)
	require.Equal(t, []merge.Branch{{Session: "s1", Project: "/w/shop", Name: "fonts"}}, q.Waiting(), "expected fonts to wait once, as s1's")
}

func TestQueue_refuses_a_hand_in_with_no_project_or_no_branch(t *testing.T) {
	for _, tc := range []struct{ name, project, branch string }{
		{name: "no project", project: "", branch: "fonts"},
		{name: "no branch", project: "/w/shop", branch: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q, set := newQueue()

			err := set.Apply(requested(t, 1, "s1", tc.project, tc.branch))

			requireRefused(t, log.Invalid, err)
			require.Empty(t, q.Waiting(), "expected nothing to wait")
		})
	}
}

func requireRefused(t *testing.T, kind log.RefusalKind, err error) {
	t.Helper()
	var refused *log.RefusalError
	require.ErrorAs(t, err, &refused, "expected the line to be refused")
	require.Equal(t, kind, refused.Kind, "expected this kind of refusal")
}

// ended is the line of the seq that says what came of the project's branch.
func ended(t *testing.T, seq int, action, project, branch string) log.Line {
	t.Helper()
	data, err := json.Marshal(map[string]any{"project": project, "branch": branch}, logjson.Writing)
	require.NoError(t, err, "expected the data of the line to encode")
	return log.Line{Seq: seq, At: time.Date(2026, 3, 10, 8, 0, 0, 0, time.UTC), Session: "s1", Action: action, Data: data}
}

func TestQueue_a_branch_leaves_when_finished_and_not_when_landed(t *testing.T) {
	for _, tc := range []struct {
		name, action string
		want         []merge.Branch
	}{
		{name: "finished", action: logline.ActionMergeFinished, want: []merge.Branch{{Session: "s2", Project: "/w/till", Name: "fonts"}}},
		{name: "returned", action: logline.ActionMergeReturned, want: []merge.Branch{{Session: "s2", Project: "/w/till", Name: "fonts"}}},
		{name: "landed", action: logline.ActionMergeLanded, want: []merge.Branch{{Session: "s1", Project: "/w/shop", Name: "fonts"}, {Session: "s2", Project: "/w/till", Name: "fonts"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q, set := newQueue()
			require.NoError(t, set.Apply(requested(t, 1, "s1", "/w/shop", "fonts")), "expected fonts of shop to be taken")
			require.NoError(t, set.Apply(requested(t, 2, "s2", "/w/till", "fonts")), "expected fonts of till to be taken")

			err := set.Apply(ended(t, 3, tc.action, "/w/shop", "fonts"))

			require.NoError(t, err, "expected the line to be taken")
			require.Equal(t, tc.want, q.Waiting(), "expected these to wait")
		})
	}
}

func TestQueue_refuses_what_came_of_a_branch_that_does_not_wait(t *testing.T) {
	for _, tc := range []struct{ name, action string }{
		{name: "finished", action: logline.ActionMergeFinished},
		{name: "landed", action: logline.ActionMergeLanded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q, set := newQueue()
			require.NoError(t, set.Apply(requested(t, 1, "s1", "/w/shop", "fonts")), "expected fonts to be taken")

			err := set.Apply(ended(t, 2, tc.action, "/w/till", "fonts"))

			requireRefused(t, log.NotFound, err)
			require.Equal(t, []merge.Branch{{Session: "s1", Project: "/w/shop", Name: "fonts"}}, q.Waiting(), "expected fonts of shop to wait")
		})
	}
}

// landed is the line of the seq that says the project's branch landed at commit.
func landed(t *testing.T, seq int, project, branch, commit string) log.Line {
	t.Helper()
	data, err := json.Marshal(logline.MergeLanded{Project: project, Branch: branch, Commit: commit, Tests: 1}, logjson.Writing)
	require.NoError(t, err, "expected the data of the line to encode")
	return log.Line{Seq: seq, At: time.Date(2026, 3, 10, 8, 0, 0, 0, time.UTC), Session: "s1", Action: logline.ActionMergeLanded, Data: data}
}

func TestQueue_LandedAt_is_the_commit_of_a_branch_that_waits_landed_and_not_finished(t *testing.T) {
	q, set := newQueue()
	require.NoError(t, set.Apply(requested(t, 1, "s1", "/w/shop", "fonts")), "expected fonts of shop to be taken")
	require.NoError(t, set.Apply(requested(t, 2, "s2", "/w/till", "fonts")), "expected fonts of till to be taken")

	err := set.Apply(landed(t, 3, "/w/shop", "fonts", "c0ffee"))

	require.NoError(t, err, "expected the line to be taken")
	require.Equal(t, "c0ffee", q.LandedAt("/w/shop", "fonts"), "expected the commit of fonts of shop")
	require.Empty(t, q.LandedAt("/w/till", "fonts"), "expected none for a branch not landed")
	require.Empty(t, q.LandedAt("/w/shop", "cart"), "expected none for a branch that does not wait")
}

// handedIn has the session hand in the branches of the shop, by lines from seq.
func handedIn(t *testing.T, set *projection.Set, seq int, session string, branches ...string) {
	t.Helper()
	for i, branch := range branches {
		require.NoError(t, set.Apply(requested(t, seq+i, session, "/w/shop", branch)), "expected %s to be taken", branch)
	}
}

func TestQueue_NotLanded_says_which_branches_of_the_session_wait(t *testing.T) {
	for _, tc := range []struct {
		name     string
		branches []string
		want     string
	}{
		{name: "none", branches: nil, want: ""},
		{name: "one", branches: []string{"fonts"}, want: "fonts has not landed yet; its outcome arrives as a message"},
		{name: "two", branches: []string{"fonts", "cart"}, want: "fonts and cart have not landed yet; their outcomes arrive as messages"},
		{name: "three, in the order handed in", branches: []string{"fonts", "cart", "menu"}, want: "fonts, cart and menu have not landed yet; their outcomes arrive as messages"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q, set := newQueue()
			require.NoError(t, set.Apply(requested(t, 1, "s2", "/w/shop", "hero")), "expected another session's branch to be taken")
			handedIn(t, set, 2, "s1", tc.branches...)

			got := q.NotLanded("s1")

			require.Equal(t, tc.want, got, "expected what s1 waits for")
		})
	}
}
