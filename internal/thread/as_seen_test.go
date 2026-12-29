// What a thread shows under the status and answers a page showed. That a saved
// report is stored with it is in internal/server.

package thread_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/thread"
)

// heldView is the thread c2 as docket holds it, quoting nothing.
func heldView(status, answer string) thread.View {
	return thread.View{ID: "c2", Question: "Which host?", Status: status, Answer: answer}
}

// quoting is the view with a quote of c1 and its answer.
func quoting(v thread.View, answer string) thread.View {
	v.Follows = &thread.Quote{Thread: "c1", Question: "Which port?", Answer: answer}
	return v
}

func TestView_AsSeen_takes_the_page_s_status_and_its_answer_unless_the_page_showed_the_thread_settled(t *testing.T) {
	cases := []struct {
		name   string
		held   thread.View
		status string
		answer string
		want   thread.View
	}{
		{"shown open", heldView("sent", "9090"), "open", "", heldView("open", "")},
		{"shown set aside", heldView("sent", "9090"), "later", "", heldView("later", "")},
		{"shown answered", heldView("sent", "9090"), "answered", "8080", heldView("answered", "8080")},
		{"shown sent", heldView("answered", "9090"), "sent", "8080", heldView("sent", "9090")},
		{"shown withdrawn", heldView("answered", "9090"), "withdrawn", "", heldView("withdrawn", "9090")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := c.held.AsSeen(c.status, c.answer, nil)

			require.Equal(t, c.want, got, "expected the thread as a page that showed it %s had it", c.status)
		})
	}
}

func TestView_AsSeen_gives_the_quote_of_a_thread_the_answer_the_page_showed_for_it(t *testing.T) {
	held := heldView("sent", "yes")
	cases := []struct {
		name   string
		held   thread.View
		status string
		quoted *string
		want   thread.View
	}{
		{"shown open", quoting(held, "9090"), "open", new("8080"), quoting(heldView("open", ""), "8080")},
		{"shown sent", quoting(held, "9090"), "sent", new("8080"), quoting(held, "8080")},
		{"the quote shown with no answer yet", quoting(held, "9090"), "sent", new(""), quoting(held, "")},
		{"the page shows nothing of the quote", quoting(held, "9090"), "sent", nil, quoting(held, "9090")},
		{"a thread that quotes none", held, "sent", new("8080"), held},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := c.held.AsSeen(c.status, "", c.quoted)

			require.Equal(t, c.want, got, "expected the thread with the quote the page showed")
		})
	}
}

func TestView_AsSeen_leaves_the_thread_it_is_asked_of_unchanged(t *testing.T) {
	held := quoting(heldView("answered", "yes"), "9090")

	held.AsSeen("open", "", new("8080"))

	require.Equal(t, quoting(heldView("answered", "yes"), "9090"), held, "expected the held thread and its quote as before")
}
