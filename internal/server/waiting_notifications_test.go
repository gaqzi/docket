// Black-box budget: the story's black-box test runs in the browser
// (e2e/page/notifications.spec.ts). These are what the server does with the
// message the owner's devices are sent when a session starts to wait in its
// terminal (POST /api/sessions/{session}/state), with the push service of
// notifications_test.go. The words of the message are a rule of
// internal/notification. That an ask's message has no "screen" is pinned there.

package server_test

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/server"
)

// waitingOn is the state of a session waiting for the reason in its terminal.
func waitingOn(reason string) string {
	return mustJSONString(map[string]string{"status": "waiting", "waitingFor": reason, "project": "/work/shop"})
}

func withSessions(dir string) func(*notifySetup) {
	return func(s *notifySetup) { s.opts = append(s.opts, server.WithSessionsDir(dir)) }
}

// says posts the session's state and requires it to be taken.
func (e *env) says(session, body string) {
	e.t.Helper()
	e.requireJSON(`{}`, e.state(session, body), 200)
}

// namingFixFonts is a sessions folder that names s1 "Fix fonts".
func namingFixFonts(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "1.json"), fileNaming("s1", "Fix fonts"))
	return dir
}

// busyFixFonts is a server with notifications on for the phone, where s1, named
// "Fix fonts", last said it is busy.
func busyFixFonts(t *testing.T, set ...func(*notifySetup)) (*env, *pushService, device) {
	t.Helper()
	e, p := notifying(t, append([]func(*notifySetup){withSessions(namingFixFonts(t))}, set...)...)
	phone := p.device(t, "phone")
	e.turnOn("p1:1", phone)
	e.says("s1", busyShop)
	return e, p, phone
}

func TestServer_a_session_that_starts_to_wait_notifies_with_its_name_and_what_it_waits_for(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		reason string
		body   string
	}{
		{"at a permission prompt", "permission prompt", "permission prompt"},
		{"for input", "input needed", "input needed"},
		{"at a dialog", "dialog open", "dialog open"},
		{"at a sandbox request", "sandbox request", "sandbox request"},
		{"for a reason it does not say", "", "It has a prompt in its terminal."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, p, phone := busyFixFonts(t)

			e.says("s1", waitingOn(tt.reason))

			got := p.messages(t, phone)[phone.path]
			require.Equal(t, map[string]string{"title": "Fix fonts is waiting for you", "body": tt.body, "screen": "work"},
				read(t, phone, got), "expected the message of the waiting session")
		})
	}
}

// awaitExactly waits for n further messages and requires no other.
func (p *pushService) awaitExactly(t *testing.T, n int) {
	t.Helper()
	for range n {
		p.await(t)
	}
	p.requireQuiet(t)
}

func TestServer_one_wait_notifies_once(t *testing.T) {
	t.Parallel()
	says := func(bodies ...string) func(*env, *pushService) {
		return func(e *env, _ *pushService) {
			e.t.Helper()
			for _, body := range bodies {
				e.says("s1", body)
			}
		}
	}
	posts := func(r request, body string) func(*env, *pushService) {
		return func(e *env, _ *pushService) {
			e.t.Helper()
			e.requireJSON(`{}`, e.exec(r), 200)
			e.says("s1", body)
		}
	}
	prompt, input := waitingOn("permission prompt"), waitingOn("input needed")
	newMessage := `{"status":"waiting","waitingFor":"permission prompt","lastMessage":"I'll run the migration now.","project":"/work/shop"}`
	tests := []struct {
		name string
		then func(*env, *pushService)
		more int
	}{
		{"not again for the same wait said again", says(prompt), 0},
		{"not again for another reason with no state between", says(input), 0},
		{"not again for a new last message", says(newMessage), 0},
		{"not again after docket restarts", func(e *env, p *pushService) {
			e.t.Helper()
			e.restartNotifying(p).says("s1", prompt)
		}, 0},
		{"again after the session was busy", says(busyShop, prompt), 1},
		{"again after the session was idle", says(idle, input), 1},
		{"again after docket was off in the session", posts(docketOffRequest("s1"), input), 1},
		{"again after the session ended and was resumed", posts(endedRequest("s1"), input), 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, p, _ := busyFixFonts(t)
			e.says("s1", prompt)
			p.await(t)

			tt.then(e, p)

			p.awaitExactly(t, tt.more)
		})
	}
}

func TestServer_a_wait_is_titled_with_the_name_docket_has_for_the_session_after_the_state(t *testing.T) {
	t.Parallel()
	const id = "0f3c9a1e-7b2d-4c55-9e10-aa12bb34cc56"
	long := strings.Repeat("é", 100)
	tests := []struct {
		name    string
		session string
		file    string
		title   string
	}{
		{"its name, at the first state docket hears from it", "s1", fileNaming("s1", "Fix fonts"), "Fix fonts is waiting for you"},
		{"the first 8 characters of its id without a name", id, fileNaming("s9", "Fix fonts"), "0f3c9a1e is waiting for you"},
		{"a whole id shorter than 8 characters", "s1", fileNaming("s9", "Fix fonts"), "s1 is waiting for you"},
		{"a name of 100 characters whole", "s1", fileNaming("s1", long), long + " is waiting for you"},
		{"a name of 101 characters cut to 100", "s1", fileNaming("s1", long+"ü"), long + "… is waiting for you"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			writeFile(t, filepath.Join(dir, "1.json"), tt.file)
			e, p := notifying(t, withSessions(dir))
			phone := p.device(t, "phone")
			e.turnOn("p1:1", phone)

			e.says(tt.session, waitingOn("permission prompt"))

			got := p.messages(t, phone)[phone.path]
			require.Equal(t, tt.title, read(t, phone, got)["title"], "expected the title of the waiting session")
		})
	}
}

func TestServer_a_wait_is_titled_with_a_name_the_session_got_with_that_state(t *testing.T) {
	t.Parallel()
	dir := namingFixFonts(t)
	e, p := notifying(t, withSessions(dir))
	phone := p.device(t, "phone")
	e.turnOn("p1:1", phone)
	e.says("s1", busyShop)
	writeFile(t, filepath.Join(dir, "1.json"), fileNaming("s1", "Fix colours"))

	e.says("s1", waitingOn("permission prompt"))

	got := p.messages(t, phone)[phone.path]
	require.Equal(t, "Fix colours is waiting for you", read(t, phone, got)["title"], "expected the new name in the title")
}

// The session file calls s1 "Fix fonts" all along: the session has not run the
// rename.
func TestServer_a_wait_is_titled_with_the_name_the_owner_gave_the_session(t *testing.T) {
	t.Parallel()
	e, p, phone := busyFixFonts(t)
	e.rename("p1:2", "s1", chosen)

	e.says("s1", waitingOn("permission prompt"))

	got := p.messages(t, phone)[phone.path]
	require.Equal(t, chosen+" is waiting for you", read(t, phone, got)["title"], "expected the owner's name in the title")
}

func TestServer_a_wait_is_titled_with_the_logged_name_when_no_session_file_gives_one(t *testing.T) {
	t.Parallel()
	e, p, phone := busyFixFonts(t)

	e.restartNotifying(p, withSessions(t.TempDir())).says("s1", waitingOn("permission prompt"))

	got := p.messages(t, phone)[phone.path]
	require.Equal(t, "Fix fonts is waiting for you", read(t, phone, got)["title"], "expected the name docket holds in the title")
}

func TestServer_a_session_removed_from_the_docket_still_notifies_when_it_waits(t *testing.T) {
	t.Parallel()
	e, p := notifying(t, withSessions(namingFixFonts(t)))
	phone := p.device(t, "phone")
	e.ask("s1", "story-1", "Which port?")
	e.turnOn("p1:1", phone)
	e.says("s1", busyShop)
	e.requireJSON(`{}`, e.exec(removeRequest("p1:2", "s1")), 200)

	e.says("s1", waitingOn("permission prompt"))

	got := p.messages(t, phone)[phone.path]
	require.Equal(t, "Fix fonts is waiting for you", read(t, phone, got)["title"], "expected the removed session's message")
}

func TestServer_a_wait_is_sent_once_to_each_device_of_a_host_name_given_at_this_start(t *testing.T) {
	t.Parallel()
	e, p := notifying(t, withHosts(notifyHost, otherHost))
	phone, tablet, elsewhere := p.device(t, "phone"), p.device(t, "tablet"), p.device(t, "elsewhere")
	e.turnOn("p1:1", phone)
	e.turnOn("p1:2", tablet)
	e.requireJSON(`{}`, e.exec(onRequest(otherHost, "p1:3", elsewhere)), 200)

	e.restartNotifying(p).says("s1", waitingOn("permission prompt"))

	p.messages(t, phone, tablet)
}

func TestServer_a_wait_with_no_device_on_sends_nothing_then_or_later(t *testing.T) {
	t.Parallel()
	stderr := &syncBuffer{}
	e, p := notifying(t, withStderr(stderr))
	phone := p.device(t, "phone")
	e.says("s1", waitingOn("permission prompt"))
	e.turnOn("p1:1", phone)

	e.says("s2", waitingOn("input needed"))

	got := p.messages(t, phone)[phone.path]
	require.Equal(t, []string{"input needed", ""}, []string{read(t, phone, got)["body"], stderr.String()},
		"expected only the later wait's message and nothing on stderr")
}

func TestServer_a_state_that_is_not_logged_notifies_nobody(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		body      string
		logFails  bool
		status    int
		wantError string
	}{
		{"a state docket refuses", waitingOn("permission\nprompt"), false, http.StatusBadRequest, "waitingFor"},
		{"a state it cannot write to its log", waitingOn("permission prompt"), true, http.StatusInternalServerError, "disk full"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, p, phone := busyFixFonts(t)
			e.log.fail = tt.logFails

			refused := e.state("s1", tt.body)

			e.requireRefused(refused, tt.status, tt.wantError)
			e.log.fail = false
			e.says("s2", waitingOn("input needed"))
			got := p.messages(t, phone)[phone.path]
			require.Equal(t, "s2 is waiting for you", read(t, phone, got)["title"], "expected only the other session's message")
		})
	}
}

func TestServer_a_push_service_that_never_answers_does_not_hold_up_a_waiting_session(t *testing.T) {
	t.Parallel()
	e, p := notifying(t, withSessions(namingFixFonts(t)))
	phone := p.device(t, "phone")
	e.ask("s1", "story-1", "Which port?")
	e.turnOn("p1:1", phone)
	e.says("s1", busyShop)
	p.hang(phone)

	posted := e.within(time.Second, "the state", func() (reply, error) {
		return e.tryExec(jsonRequest("POST", "/api/sessions/s1/state", "", waitingOn("permission prompt")))
	})
	p.await(t)
	e.within(time.Second, "the board", e.tryBoard)

	e.requireJSON(`{}`, posted, 200)
	require.Equal(t, waitingDoc{WaitingFor: "permission prompt"}, e.waiting(), "expected the board to show s1 waiting")
}

func TestServer_a_device_the_push_service_no_longer_knows_is_forgotten_at_a_wait(t *testing.T) {
	t.Parallel()
	e, p := notifying(t)
	gone, witness := p.device(t, "gone"), p.device(t, "witness")
	p.answer(gone, http.StatusGone)
	e.turnOn("p1:1", gone)
	e.turnOn("p1:2", witness)

	e.says("s1", waitingOn("permission prompt"))

	p.messages(t, gone, witness)
	e.awaitDevices(witness)
	lines := e.lines(forgottenAction)
	require.Len(t, lines, 1, "expected one "+forgottenAction+" line")
	require.Equal(t, "s1", lines[0].Session, "expected the waiting session on the line")
}

func TestServer_a_failed_send_for_a_wait_is_one_line_on_stderr_and_is_not_tried_again(t *testing.T) {
	t.Parallel()
	stderr := &syncBuffer{}
	e, p, phone := busyFixFonts(t, withStderr(stderr))
	p.answer(phone, http.StatusInternalServerError)

	e.says("s1", waitingOn("permission prompt"))

	p.messages(t, phone)
	got := awaitText(t, stderr)
	require.Equal(t, []any{true, 1},
		[]any{strings.HasPrefix(got, `cannot notify a device of the waiting session s1: "`), strings.Count(got, "\n")},
		"expected one line that says it was for a waiting session, got %q", got)
}
