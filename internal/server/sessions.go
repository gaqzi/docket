package server

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"docket/internal/change"
	"docket/internal/errout"
	"docket/internal/log"
	"docket/internal/logline"
	"docket/internal/request"
	"docket/internal/rex"
)

// absoluteFolder returns the named folder as an absolute path, and "" for "".
func absoluteFolder(name, dir string) (string, error) {
	if dir == "" {
		return "", nil
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("cannot make the %s folder %s absolute: %w", name, dir, err)
	}
	return abs, nil
}

// listProjects returns the names of the directories directly in workspace that
// are not hidden, sorted; never nil. A blank workspace has none.
func listProjects(workspace string) ([]string, error) {
	projects := []string{}
	if workspace == "" {
		return projects, nil
	}
	entries, err := os.ReadDir(workspace)
	if err != nil {
		return nil, fmt.Errorf("cannot list the projects in %s: %w", workspace, err)
	}
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			projects = append(projects, e.Name())
		}
	}
	return projects, nil
}

// shownFolder is dir with a trailing slash, and with "~" for the home folder
// when dir is it or under it.
func shownFolder(dir, home string) string {
	shown := dir + "/"
	if home == "" {
		return shown
	}
	if rest, ok := strings.CutPrefix(shown, filepath.Clean(home)+"/"); ok {
		return "~/" + rest
	}
	return shown
}

func (s *server) getProjects(w http.ResponseWriter, _ *http.Request) {
	projects, err := listProjects(s.workspace)
	if err != nil {
		request.Refuse(w, http.StatusInternalServerError, err.Error())
		return
	}
	request.Answer(w, http.StatusOK, map[string][]string{"projects": projects})
}

type startRequest struct {
	Project string `json:"project"`
	Mode    string `json:"mode"`
	Prompt  string `json:"prompt"`
}

// firstViolation returns the text of the first rule the start breaks, or "".
// projects are those a session can be started in, folder the one they are in.
func (r startRequest) firstViolation(projects []string, folder string) string {
	switch {
	case r.Mode != "auto" && r.Mode != "bypassPermissions":
		return "mode must be auto or bypassPermissions"
	case !slices.Contains(projects, r.Project):
		return "project must be a directory in " + folder
	case strings.TrimSpace(r.Prompt) == "":
		return "a first prompt is needed"
	}
	return ""
}

// startBodyTimeout is how long a start's body may take to arrive, inside the
// page's own wait of 10 s.
const startBodyTimeout = 5 * time.Second

// readStartRequest reads all of the body within startBodyTimeout and decodes it.
// After a failed read the deadline stays on the connection, so that net/http
// does not wait for the rest of the body either.
func (s *server) readStartRequest(w http.ResponseWriter, r *http.Request) (startRequest, error) {
	connection := http.NewResponseController(w)
	s.setReadDeadline(connection, s.clock.Now().Add(startBodyTimeout))
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, request.MaxBody))
	if err != nil {
		return startRequest{}, fmt.Errorf("cannot read the body: %w", err)
	}
	// net/http reads on behind the handler, and a deadline would cut that off.
	s.setReadDeadline(connection, time.Time{})
	var req startRequest
	err = json.NewDecoder(bytes.NewReader(body)).Decode(&req)
	return req, err
}

// setReadDeadline sets the connection's read deadline, none for the zero time. A
// failure is only written to stderr: the body can be read without one.
func (s *server) setReadDeadline(connection *http.ResponseController, deadline time.Time) {
	if err := connection.SetReadDeadline(deadline); err != nil && !errors.Is(err, http.ErrNotSupported) {
		errout.Printf(s.stderr, "cannot set the read deadline to %v: %v\n", deadline, err)
	}
}

// postStart opens a tab running claude. Every failure after the headers is
// answered 400, which the page shows on its form; a 5xx it would only retry. The
// time limit on rex counts from here, so it includes reading the body and the
// wait for a start ahead. The body is read before startMu is taken, so that one
// that stalls holds up no other start. A start with a change id takes the tab an
// earlier try of it left, if there is one.
func (s *server) postStart(w http.ResponseWriter, r *http.Request) {
	if !request.IsJSON(r) {
		request.Refuse(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return
	}
	ctx, cancel := s.rex.Limited(r.Context(), "a start")
	defer cancel()
	// A resent start gets its first answer whatever its body holds, so bodyErr
	// waits for the change id check.
	req, bodyErr := s.readStartRequest(w, r)
	s.startMu.Lock()
	defer s.startMu.Unlock()
	page, mark, ok := s.pageChange(w, r)
	if !ok {
		return
	}
	if err := s.refuseStep(); err != nil {
		s.failures.Write(w, err)
		return
	}
	if bodyErr != nil {
		request.RefuseBody(w, bodyErr)
		return
	}
	projects, err := listProjects(s.workspace)
	if err != nil {
		request.Refuse(w, http.StatusBadRequest, err.Error())
		return
	}
	if v := req.firstViolation(projects, shownFolder(s.workspace, s.home)); v != "" {
		request.Refuse(w, http.StatusBadRequest, v)
		return
	}
	token, earlier := newToken(), ""
	if mark.Change != "" {
		token = changeToken(mark.Change)
		earlier = token
	}
	// Deferred before mu is taken, so that it runs once the line is logged.
	defer s.markOpening(token)()
	started, err := s.openSessionTab(ctx, logline.Started{Token: token, Project: req.Project, Dir: filepath.Join(s.workspace, req.Project), Mode: req.Mode, Prompt: req.Prompt}, earlier)
	if err != nil {
		request.Refuse(w, http.StatusBadRequest, rex.Text(err))
		return
	}
	started.Mark = mark
	s.mu.Lock()
	defer s.mu.Unlock()
	line, err := s.recordStep(page, logline.ActionStarted, started)
	if err != nil {
		request.Refuse(w, http.StatusBadRequest, err.Error())
		return
	}
	s.writeChangeReply(w, line)
}

// startedAnswer names the tab of the session started and its window.
func startedAnswer(d change.Reply) map[string]any {
	return map[string]any{"token": d.Token, "window": d.Window}
}

// markOpening records that the start of the token's tab is running, until the
// returned func is called. It takes mu, as the returned func does.
func (s *server) markOpening(token string) (done func()) {
	ended := make(chan struct{})
	s.mu.Lock()
	defer s.mu.Unlock()
	s.opening[token] = ended
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.opening, token)
		close(ended)
	}
}

// pendingCheck is how often a wait looks whether a pending restart has settled.
const pendingCheck = 50 * time.Millisecond

// awaitOpening returns true once no start of the token's tab is running or
// pending, and false for a restart still pending after the rex time limit, as
// one can be after a docket restart.
func (s *server) awaitOpening(token string) bool {
	limit := time.After(s.rex.Limit)
	for {
		ended, pending := s.openingState(token)
		if !pending {
			if ended != nil {
				<-ended
			}
			return true
		}
		select {
		case <-limit:
			return false
		case <-time.After(pendingCheck):
		}
	}
}

// dropUnanswered closes the request's connection with nothing written to it. A
// connection that cannot be taken over, as in HTTP/2, is cut by its write
// deadline, and only a writer that takes neither is answered.
func dropUnanswered(w http.ResponseWriter) {
	connection, _, err := http.NewResponseController(w).Hijack()
	if err == nil {
		_ = connection.Close()
		return
	}
	if !request.CutByDeadline(w) {
		request.Refuse(w, http.StatusInternalServerError, "docket cannot drop this request")
	}
}

// openingState returns the channel closed when the running start of the token's
// tab ends, nil when none runs, and whether a restart is pending for it. It
// takes mu.
func (s *server) openingState(token string) (ended <-chan struct{}, pending bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.opening[token], s.board.RestartPending(token)
}

// openSessionTab has rex open the tab of a new claude session, as the token,
// directory, mode and prompt of start say, and returns start with its window. A
// tab rex already has under the token earlier is returned in place of a new one.
func (s *server) openSessionTab(ctx context.Context, start logline.Started, earlier string) (logline.Started, error) {
	window, err := s.findTab(ctx, earlier)
	if err != nil {
		return logline.Started{}, err
	}
	if window != "" {
		start.Window = window
		return start, nil
	}
	return s.openTab(ctx, start, "")
}

// refusePromptsSettings are the Claude Code settings of every session docket
// opens: a call that would prompt is refused, so the session does not wait at
// a permission prompt.
const refusePromptsSettings = `{"permissions":{"denyInsteadOfPrompting":true}}`

// openTab is openSessionTab without the look-up of an earlier tab, for a docket
// session known to exist. Its session is called name, or by its token when name
// is "".
func (s *server) openTab(ctx context.Context, start logline.Started, name string) (logline.Started, error) {
	naming := []string{"-n", start.Token}
	if name != "" {
		// One argument, so that a leading hyphen is no flag.
		naming = []string{"--name=" + name}
	}
	window, err := s.rex.OpenWindow(ctx, rex.Tab{
		Label:   start.Token,
		Dir:     start.Dir,
		Env:     []string{"DOCKET_START_ON=1", "DOCKET_FIRST_PROMPT=" + start.Prompt, "DOCKET_TAB=" + start.Token, "DOCKET_URL=" + s.url},
		Command: append([]string{"claude", "--permission-mode", start.Mode, "--settings", refusePromptsSettings}, naming...),
	})
	if err != nil {
		return logline.Started{}, err
	}
	start.Window = window
	return start, nil
}

// changeToken returns "dk-" and 8 hex digits of the change id's SHA-256, so
// that every try of a start names its tab alike.
func changeToken(change string) string {
	sum := sha256.Sum256([]byte(change))
	return fmt.Sprintf("dk-%x", sum[:4])
}

// newToken returns "dk-" and 8 random hex digits.
func newToken() string {
	var b [4]byte
	_, _ = rand.Read(b[:]) // never fails since Go 1.24
	return fmt.Sprintf("dk-%x", b)
}

// postStarted links the Claude session id to the tab it runs in. A report that
// arrives while the tab's start is running or pending waits as awaitOpening
// does, and gets no answer when that wait runs out: the mod posts again only
// when it gets none. A session that ends during the wait is not linked, and its
// report is still answered 200.
func (s *server) postStarted(w http.ResponseWriter, r *http.Request) {
	if !request.IsJSON(r) {
		request.Refuse(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return
	}
	var req logline.Linked
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, request.MaxBody)).Decode(&req); err != nil {
		request.RefuseBody(w, err)
		return
	}
	session := r.PathValue("session")
	if v := request.SessionViolation(session); v != "" {
		request.Refuse(w, http.StatusBadRequest, v)
		return
	}
	arrived := s.seqNow()
	if !s.awaitOpening(req.Tab) {
		dropUnanswered(w)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	linked := s.board.IsLinked(session, req.Tab)
	if !s.board.EndedSince(session, arrived) && !linked {
		if _, err := s.record(session, logline.ActionLinked, req); err != nil {
			s.rememberIfTabUnknown(err, req.Tab, earlyReport{session: session, arrived: arrived})
			s.failures.Write(w, err)
			return
		}
	}
	request.Answer(w, http.StatusOK, map[string]string{})
}

// earlyReport is a session that reported in from a tab before the log had it,
// and the seq of the board's last line when the report arrived.
type earlyReport struct {
	session string
	arrived int
}

// rememberIfTabUnknown keeps the report when err says that the log does not have
// its tab. The mod takes that answer as final, so a scheduled run whose tab is
// logged later would otherwise never get its session. The caller holds s.mu.
func (s *server) rememberIfTabUnknown(err error, token string, report earlyReport) {
	if refusal, ok := errors.AsType[*log.RefusalError](err); ok && refusal.Kind == log.NotFound {
		s.earlyReports[token] = report
	}
}

// linkEarlyReport logs the link of the session that reported in from the tab of
// the token before the log had it, unless none did or it has ended since. The
// caller holds s.mu, and is between rex.Limited and the call of its func.
func (s *server) linkEarlyReport(token string) error {
	report, found := s.earlyReports[token]
	if !found || s.board.EndedSince(report.session, report.arrived) {
		return nil
	}
	_, err := s.recordStep(report.session, logline.ActionLinked, logline.Linked{Tab: token})
	return err
}

// seqNow returns the seq of the board's last line. It takes mu, and so waits for
// a line being appended.
func (s *server) seqNow() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.board.Seq()
}

// endSession logs that the Claude session id has ended, which stops a landing
// whose hand-off is not finished by now, and returns the line. The caller holds
// s.mu.
func (s *server) endSession(session string) (log.Line, error) {
	if err := s.lookForLastHandOff(session); err != nil {
		return log.Line{}, err
	}
	before := s.board.Seq()
	line, err := s.record(session, logline.ActionEnded, struct{}{})
	if err != nil {
		return log.Line{}, err
	}
	// The land the end stopped no longer keeps the session from landing.
	if s.board.LandStoppedSince(session, before) {
		delete(s.landings, session)
	}
	return line, nil
}

// postEnded records the end of the Claude session id, as endSession does. It
// reads no body.
func (s *server) postEnded(w http.ResponseWriter, r *http.Request) {
	if !request.IsJSON(r) {
		request.Refuse(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return
	}
	session := r.PathValue("session")
	if v := request.SessionViolation(session); v != "" {
		request.Refuse(w, http.StatusBadRequest, v)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	line, err := s.endSession(session)
	if err != nil {
		s.failures.Write(w, err)
		return
	}
	s.writeChangeReply(w, line)
}
