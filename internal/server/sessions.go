package server

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"docket/internal/change"
	"docket/internal/direnv"
	"docket/internal/errout"
	"docket/internal/log"
	"docket/internal/logline"
	"docket/internal/project"
	"docket/internal/request"
	"docket/internal/rex"
	"docket/internal/server/internal/envload"
	"docket/internal/session"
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

func (s *server) getProjects(w http.ResponseWriter, _ *http.Request) {
	projects, err := project.Startable(s.workspace)
	if err != nil {
		request.Refuse(w, http.StatusInternalServerError, err.Error())
		return
	}
	request.Answer(w, http.StatusOK, map[string]any{"projects": projects, "mode": session.Mode(s.goos)})
}

type startRequest struct {
	Project string `json:"project"`
	Mode    string `json:"mode"`
	// Model is the Claude model to start on, "" when none is asked for.
	Model  string `json:"model"`
	Prompt string `json:"prompt"`
	// WithoutDirenv starts claude with no direnv at all, as to fix an .envrc that
	// does not load.
	WithoutDirenv bool `json:"withoutDirenv"`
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
	var req startRequest
	err := request.Read(w, r, &req)
	// net/http reads on behind the handler, and a deadline would cut that off.
	if _, unread := errors.AsType[*request.UnreadError](err); !unread {
		s.setReadDeadline(connection, time.Time{})
	}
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
// answered 400, which the page shows on its form; a 5xx it would only retry.
// The time limit on rex counts from here, so it includes reading the body and
// the wait for a start ahead, and it counts anew after a load of the project's
// environment, which is waited for before startMu is taken and though the
// request's sender goes. A start without direnv loads none. The body is read
// before startMu is taken, so that one that stalls holds up no other start. A
// start with a change id takes the tab an earlier try of it left, if there is
// one, and gets the refusal of an earlier try's load, if that failed.
func (s *server) postStart(w http.ResponseWriter, r *http.Request) {
	if !request.IsJSON(r) {
		request.Refuse(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return
	}
	ctx, cancel := s.rex.Limited(r.Context(), "a start")
	defer func() { cancel() }()
	// A resent start gets its first answer whatever its body holds, so bodyErr
	// waits for the change id check.
	req, bodyErr := s.readStartRequest(w, r)
	page, mark, ok := s.pageChange(w, r)
	if !ok {
		return
	}
	tabLabel, earlier := newTabLabel(), ""
	if mark.Change != "" {
		tabLabel = session.TabLabelOf(mark.Change)
		earlier = tabLabel
	}
	load, begun := s.loads.Find(tabLabel)
	if begun {
		if ended, err := load.Ended(); ended && err != nil {
			s.refuseStart(w, err)
			return
		}
	}
	if err := s.refuseStep(); err != nil {
		s.failures.Write(w, err)
		return
	}
	if bodyErr != nil {
		request.RefuseBody(w, bodyErr)
		return
	}
	projects, err := project.Startable(s.workspace)
	if err != nil {
		request.Refuse(w, http.StatusBadRequest, err.Error())
		return
	}
	model, badModel := session.StartModel(req.Model)
	if v := cmp.Or(req.firstViolation(projects, project.Shown(s.workspace, s.home)), badModel); v != "" {
		request.Refuse(w, http.StatusBadRequest, v)
		return
	}
	dir := filepath.Join(s.workspace, req.Project)
	within := s.direnv.Within
	if req.WithoutDirenv {
		within = asItIs
	} else if !begun {
		if load, err = s.beginStartLoad(ctx, tabLabel, earlier, dir); err != nil {
			s.refuseStart(w, err)
			return
		}
	}
	if load != nil {
		if err := load.Wait(); err != nil {
			if mark.Change == "" {
				s.loads.Forget(tabLabel)
			}
			s.refuseStart(w, err)
			return
		}
		// Once the start's line is logged, as a later try is answered by that.
		defer s.loads.Forget(tabLabel)
		cancel()
		ctx, cancel = s.rex.Limited(r.Context(), "a start")
	}
	s.startMu.Lock()
	defer s.startMu.Unlock()
	// Another try of this start may have been logged by now.
	if s.answerResentUnlocked(w, mark.Change) {
		return
	}
	if err := s.refuseStep(); err != nil {
		s.failures.Write(w, err)
		return
	}
	// Deferred before mu is taken, so that it runs once the line is logged.
	defer s.markOpening(tabLabel)()
	started, err := s.openSessionTabWithin(ctx, logline.Started{TabLabel: tabLabel, Project: req.Project, Dir: dir, Mode: req.Mode, Model: model, Prompt: req.Prompt, WithoutDirenv: req.WithoutDirenv}, earlier, within)
	if err != nil {
		s.refuseStart(w, err)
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

// beginStartLoad begins the load a start in dir waits for, nil when it needs
// none: the folder has no .envrc, or rex has the tab an earlier try of the start
// left under the tab label earlier.
func (s *server) beginStartLoad(ctx context.Context, tabLabel, earlier, dir string) (*envload.Pending, error) {
	if !direnv.HasEnvrc(dir) {
		return nil, nil
	}
	tab, err := s.findTabInTurn(ctx, earlier)
	if err != nil || tab != "" {
		return nil, err
	}
	return s.loads.Begin(ctx, tabLabel, dir, nil), nil
}

// findTabInTurn is findTab under startMu, as two starts that found no Rex
// session would each create one.
func (s *server) findTabInTurn(ctx context.Context, tabLabel string) (string, error) {
	s.startMu.Lock()
	defer s.startMu.Unlock()
	return s.findTab(ctx, tabLabel)
}

// refuseStart answers a start that opened no tab. One docket's stop ended gets
// no answer, so that the page sends it again.
func (s *server) refuseStart(w http.ResponseWriter, err error) {
	if errors.Is(err, errStopping) {
		s.failures.Write(w, err)
		return
	}
	request.Refuse(w, http.StatusBadRequest, rex.Text(err))
}

// startedAnswer names the tab label of the session started and its tab.
func startedAnswer(d change.Reply) map[string]any {
	return map[string]any{"token": d.TabLabel, "window": d.Tab}
}

// markOpening records that the start of tabLabel's tab is running, until the
// returned func is called. It takes mu, as the returned func does.
func (s *server) markOpening(tabLabel string) (done func()) {
	ended := make(chan struct{})
	s.mu.Lock()
	defer s.mu.Unlock()
	s.opening[tabLabel] = ended
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.opening, tabLabel)
		close(ended)
	}
}

// pendingCheck is how often a wait looks whether a pending restart has settled.
const pendingCheck = 50 * time.Millisecond

// awaitOpening returns true once no start of tabLabel's tab is running or
// pending, and false for a restart still pending after the rex time limit, as
// one can be after a docket restart.
func (s *server) awaitOpening(tabLabel string) bool {
	limit := time.After(s.rex.Limit)
	for {
		ended, pending := s.openingState(tabLabel)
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

// openingState returns the channel closed when the running start of tabLabel's
// tab ends, nil when none runs, and whether a restart is pending for it. It
// takes mu.
func (s *server) openingState(tabLabel string) (ended <-chan struct{}, pending bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.opening[tabLabel], s.board.Landing.RestartPending(tabLabel)
}

// environment returns command as it is to be run in the environment of dir.
type environment func(ctx context.Context, dir string, command []string) ([]string, error)

// asItIs is the environment of a tab that direnv has no part in.
func asItIs(_ context.Context, _ string, command []string) ([]string, error) { return command, nil }

// openSessionTab has rex open the tab of a new claude session, as the tab
// label, directory, mode, model and prompt of start say, and returns start with its
// tab. A tab rex already has under the tab label earlier is returned in place
// of a new one.
func (s *server) openSessionTab(ctx context.Context, start logline.Started, earlier string) (logline.Started, error) {
	return s.openSessionTabWithin(ctx, start, earlier, s.direnv.Within)
}

// openSessionTabWithin is openSessionTab with the environment the session's
// command runs in.
func (s *server) openSessionTabWithin(ctx context.Context, start logline.Started, earlier string, within environment) (logline.Started, error) {
	tab, err := s.findTab(ctx, earlier)
	if err != nil {
		return logline.Started{}, err
	}
	if tab != "" {
		start.Tab = tab
		return start, nil
	}
	return s.openTabWithin(ctx, start, "", within)
}

// refusePromptsSettings are the Claude Code settings of every session docket
// opens: a call that would prompt is refused, so the session does not wait at
// a permission prompt.
const refusePromptsSettings = `{"permissions":{"denyInsteadOfPrompting":true}}`

// openTab is openSessionTab without the look-up of an earlier tab, for a docket
// session known to exist. Its session runs in the direnv environment of its
// folder, which the caller has waited to load, and no tab is opened when direnv
// no longer allows that. The session is
// called name, or by its tab label when name is "", and gets an id of its own at
// every try, as claude can refuse one that was used before.
func (s *server) openTab(ctx context.Context, start logline.Started, name string) (logline.Started, error) {
	return s.openTabWithin(ctx, start, name, s.direnv.Within)
}

// openTabWithin is openTab with the environment the session's command runs in.
func (s *server) openTabWithin(ctx context.Context, start logline.Started, name string, within environment) (logline.Started, error) {
	naming := []string{"-n", start.TabLabel}
	if name != "" {
		// One argument, so that a leading hyphen is no flag.
		naming = []string{"--name=" + name}
	}
	claude := []string{"claude", "--permission-mode", start.Mode, "--settings", refusePromptsSettings, "--session-id", session.NewID(start.TabLabel)}
	if start.Model != "" {
		claude = append(claude, "--model", start.Model)
	}
	command, err := within(ctx, start.Dir, append(claude, naming...))
	if err != nil {
		return logline.Started{}, err
	}
	tab, err := s.rex.OpenTab(ctx, rex.Tab{
		Label:   start.TabLabel,
		Dir:     start.Dir,
		Env:     []string{"DOCKET_START_ON=1", "DOCKET_FIRST_PROMPT=" + start.Prompt, "DOCKET_TAB=" + start.TabLabel, "DOCKET_URL=" + s.url},
		Command: command,
	})
	if err != nil {
		return logline.Started{}, err
	}
	start.Tab = tab
	return start, nil
}

// loadRestart is the load a restart waits for, begun unless one is held under
// key. The restart's line, which the page shows, says of an .envrc that did not
// load only that: what was printed goes to stderr.
func (s *server) loadRestart(ctx context.Context, key, dir string) (bool, error) {
	ended, err := s.loads.Begin(ctx, key, dir, nil).Ended()
	if failed, ok := errors.AsType[*direnv.LoadError](err); ok {
		errout.Printf(s.stderr, "cannot restart in %s: %s\n", errout.OneLine(dir), errout.OneLine(failed.Error()))
		return true, errors.New(failed.Summary())
	}
	return ended, err
}

// loadRun is the load a run of the scheduler waits for, begun unless one is held
// under key. Its end asks for a round.
func (s *server) loadRun(ctx context.Context, key, dir string) (bool, error) {
	return s.loads.Begin(ctx, key, dir, s.askForLoadedPass).Ended()
}

// successorEnding is what ends the first prompt of the session that replaces
// the one in the tab of tabLabel. It takes mu.
func (s *server) successorEnding(tabLabel string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.board.Scheduler.SuccessorEnding(tabLabel)
}

// findTab makes sure the docket session exists and returns the id of the tab rex
// has under tabLabel, "" when it has none or tabLabel is "".
func (s *server) findTab(ctx context.Context, tabLabel string) (string, error) {
	if err := s.rex.EnsureSession(ctx); err != nil {
		return "", err
	}
	if tabLabel == "" {
		return "", nil
	}
	return s.rex.TabLabelled(ctx, tabLabel)
}

// newTabLabel returns the tab label of a start that has no text of its own to
// name it by, another each time.
func newTabLabel() string {
	return session.TabLabelOf(rand.Text())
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
	if err := request.Read(w, r, &req); err != nil {
		request.RefuseBody(w, err)
		return
	}
	id := r.PathValue("session")
	if v := request.SessionViolation(id); v != "" {
		request.Refuse(w, http.StatusBadRequest, v)
		return
	}
	arrived := s.seqNow()
	if !s.awaitOpening(req.TabLabel) {
		dropUnanswered(w)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.board.Session.Unlinked(id, req.TabLabel, arrived) {
		if _, err := s.record(id, logline.ActionLinked, req); err != nil {
			s.rememberIfTabLabelUnknown(err, req.TabLabel, earlyReport{session: id, arrived: arrived})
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

// rememberIfTabLabelUnknown keeps the report when err says that the log does not
// have its tab. The mod takes that answer as final, so a scheduled run whose tab
// is logged later would otherwise never get its session. The caller holds s.mu.
func (s *server) rememberIfTabLabelUnknown(err error, tabLabel string, report earlyReport) {
	if session.IsTabUnknown(err) {
		s.earlyReports[tabLabel] = report
	}
}

// linkEarlyReport logs the link of the session that reported in from the tab of
// tabLabel before the log had it, unless none did or it has ended since. It
// does not ask Unlinked: a round of the scheduler that could not write the run's
// line writes the tab's start and the link again the next time, and asking
// Unlinked there would drop that second link line. The caller holds s.mu, and is
// between rex.Limited and the call of its func.
func (s *server) linkEarlyReport(tabLabel string) error {
	report, found := s.earlyReports[tabLabel]
	if !found || s.board.Session.EndedSince(report.session, report.arrived) {
		return nil
	}
	_, err := s.recordStep(report.session, logline.ActionLinked, logline.Linked{TabLabel: tabLabel})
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
	if err := s.steps.LookForLastHandOff(s.held(), session); err != nil {
		return log.Line{}, err
	}
	before := s.board.Seq()
	line, err := s.record(session, logline.ActionEnded, struct{}{})
	if err != nil {
		return log.Line{}, err
	}
	s.landingNow.Ended(s.board.Landing, session, before)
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
