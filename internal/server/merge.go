package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"

	"docket/internal/git"
	"docket/internal/landbranches"
	"docket/internal/logline"
	"docket/internal/merge"
	"docket/internal/process"
	"docket/internal/request"
)

type mergeRequest struct {
	Dir    string `json:"dir"`
	Branch string `json:"branch"`
}

// postMerge takes a session's branch into the queue of those to land on main,
// whether or not the board knows the session. git is asked before mu is taken.
func (s *server) postMerge(w http.ResponseWriter, r *http.Request) {
	if !request.IsJSON(r) {
		request.Refuse(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return
	}
	id, ok := request.Change(w, r)
	if !ok {
		return
	}
	session := r.PathValue("session")
	if v := request.SessionViolation(session); v != "" {
		request.Refuse(w, http.StatusBadRequest, v)
		return
	}
	var req mergeRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, request.MaxBody)).Decode(&req); err != nil {
		request.RefuseBody(w, err)
		return
	}
	// The branch of a change already taken may be gone by now.
	if s.answerResentUnlocked(w, id) {
		return
	}
	if !filepath.IsAbs(req.Dir) {
		request.Refuse(w, http.StatusBadRequest, "dir must be an absolute path")
		return
	}
	handed, err := s.readHandIn(r.Context(), req)
	if failed, ok := errors.AsType[*git.Error](err); ok {
		request.Refuse(w, gitStatus(failed), gitReason(failed))
		return
	}
	if err != nil {
		s.failures.Write(w, err)
		return
	}
	handed.Mark = logline.MarkOf(id)
	s.queueMerge(w, session, handed)
}

// readHandIn asks git for the main checkout and the commit of the branch handed
// in, as work of s.background. It fails with a *git.Error, or with errStopping
// when the run was cut short.
func (s *server) readHandIn(ctx context.Context, req mergeRequest) (logline.MergeRequested, error) {
	ctx, done, ok := s.background.join(ctx)
	if !ok {
		return logline.MergeRequested{}, errStopping
	}
	defer done()
	handed := logline.MergeRequested{Branch: req.Branch}
	var err error
	handed.Project, err = s.git.MainCheckout(ctx, req.Dir)
	if err == nil {
		handed.Commit, err = s.git.BranchCommit(ctx, req.Dir, req.Branch)
	}
	// Read before done, which cancels ctx too.
	if ctx.Err() != nil {
		return logline.MergeRequested{}, errStopping
	}
	return handed, err
}

// gitStatus is 502 for a git that did not answer within its limit, else 400 for
// what git said of the hand-in.
func gitStatus(failed *git.Error) int {
	if errors.Is(failed.Cause, context.DeadlineExceeded) {
		return http.StatusBadGateway
	}
	return http.StatusBadRequest
}

// gitReason is the first line of what git said of its failure, else what ended
// the run.
func gitReason(failed *git.Error) string {
	if line := process.FirstLine(failed.Stderr); line != "" {
		return line
	}
	return failed.Cause.Error()
}

// queueMerge logs the branch handed in and answers. A branch that waits as the
// session's own is answered as done, with nothing logged; the board refuses one
// that waits as another's.
func (s *server) queueMerge(w http.ResponseWriter, session string, handed logline.MergeRequested) {
	s.mu.Lock()
	defer s.mu.Unlock()
	// A send of the same change may have been taken while git ran.
	if s.answerResent(w, handed.Change) {
		return
	}
	if s.board.Merge.WaitsFor(session, handed.Project, handed.Branch) {
		s.unlogged.Done(handed.Change, s.board.Seq())
		writeDone(w, s.board.Seq())
		return
	}
	s.applyChange(w, session, logline.ActionMergeRequested, handed)
	s.askForMerge()
}

// askForMerge has the landing loop look at the queue soon. It never waits.
func (s *server) askForMerge() {
	select {
	case s.mergeKick <- struct{}{}:
	default:
		// A look is already asked for.
	}
}

// landBranches lands what waits each time it is asked for, until ctx ends.
func (s *server) landBranches(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.mergeKick:
			s.merges.Run(ctx)
		}
	}
}

// mergeSteps are the steps that land what waits with program, nil for no
// program. The server holds them and not the board, so that a branch set aside
// stays so when a new log file starts.
func (s *server) mergeSteps(program *landbranches.Program) *merge.Steps {
	if program == nil {
		return nil
	}
	return &merge.Steps{Look: s.mergeLook, RefuseStep: s.refuseStep, Stderr: s.backgroundStderr,
		Land: func(ctx context.Context, repo, branch string) (merge.Landed, error) {
			landed, err := program.Land(ctx, repo, branch)
			return merge.Landed(landed), err
		}}
}

// mergeLook is the merge.Steps Look of the server. It takes mu.
func (s *server) mergeLook(f func(merge.Held)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f(merge.Held{
		Waiting: s.board.Merge.Waiting(),
		// Not the methods of what s.board holds, as a new log file can put new
		// Things in place during a look.
		NextPrompt:  func() string { return s.board.Prompts.NextID() },
		HasLandTool: func(session string) bool { return s.board.Session.Started(session) },
		// recordStep, as a branch that landed is logged also while stopping.
		RecordBegun: func(session, action string, data any) error {
			_, err := s.recordStep(session, action, data)
			return err
		},
	})
}
