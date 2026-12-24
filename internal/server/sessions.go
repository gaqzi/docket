package server

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"docket/internal/board"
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
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string][]string{"projects": projects})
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

// postStart opens a tab running claude. Every failure after the headers is
// answered 400: the page retries a 5xx, which could open a second tab. The time
// limit on rex counts from here, so it includes the wait for a start ahead.
func (s *server) postStart(w http.ResponseWriter, r *http.Request) {
	if !isJSON(r) {
		writeError(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return
	}
	ctx, cancel := s.rex.startContext(r.Context(), "a start")
	defer cancel()
	s.startMu.Lock()
	defer s.startMu.Unlock()
	page, mark, ok := s.pageChange(w, r)
	if !ok {
		return
	}
	var req startRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes)).Decode(&req); err != nil {
		writeBodyError(w, err)
		return
	}
	projects, err := listProjects(s.workspace)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if v := req.firstViolation(projects, shownFolder(s.workspace, s.home)); v != "" {
		writeError(w, http.StatusBadRequest, v)
		return
	}
	token := newToken()
	// Deferred before mu is taken, so that it runs once the line is logged.
	defer s.markOpening(token)()
	started, err := s.openSessionTab(ctx, token, req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	started.Mark = mark
	s.mu.Lock()
	defer s.mu.Unlock()
	line, err := s.record(page, board.ActionStarted, started)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.writeChangeReply(w, line)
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

// awaitOpening returns once no start of the token's tab is running.
func (s *server) awaitOpening(token string) {
	s.mu.Lock()
	ended, running := s.opening[token]
	s.mu.Unlock()
	if running {
		<-ended
	}
}

// openSessionTab has rex open the tab of a new claude session under the token,
// and returns what was started.
func (s *server) openSessionTab(ctx context.Context, token string, req startRequest) (board.Started, error) {
	if err := s.rex.ensureSession(ctx); err != nil {
		return board.Started{}, err
	}
	dir := filepath.Join(s.workspace, req.Project)
	window, err := s.rex.openWindow(ctx, tab{
		label:   token,
		dir:     dir,
		env:     []string{"DOCKET_START_ON=1", "DOCKET_FIRST_PROMPT=" + req.Prompt, "DOCKET_TAB=" + token, "DOCKET_URL=" + s.url},
		command: []string{"claude", "--permission-mode", req.Mode, "-n", token},
	})
	if err != nil {
		return board.Started{}, err
	}
	return board.Started{Token: token, Window: window, Project: req.Project, Dir: dir, Mode: req.Mode, Prompt: req.Prompt}, nil
}

// newToken returns "dk-" and 8 random hex digits.
func newToken() string {
	var b [4]byte
	_, _ = rand.Read(b[:]) // never fails since Go 1.24
	return fmt.Sprintf("dk-%x", b)
}

// postStarted links the Claude session id to the tab it runs in. A report that
// arrives while the tab's start is running waits for that start to end.
func (s *server) postStarted(w http.ResponseWriter, r *http.Request) {
	if !isJSON(r) {
		writeError(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return
	}
	var req board.Linked
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes)).Decode(&req); err != nil {
		writeBodyError(w, err)
		return
	}
	session := r.PathValue("session")
	s.awaitOpening(req.Tab)
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.board.IsLinked(session, req.Tab) {
		if _, err := s.record(session, board.ActionLinked, req); err != nil {
			s.writeFailure(w, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]string{})
}
