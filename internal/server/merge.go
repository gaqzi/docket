package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"

	"docket/internal/errout"
	"docket/internal/git"
	"docket/internal/landbranches"
	"docket/internal/logline"
	"docket/internal/merge"
	"docket/internal/process"
	"docket/internal/request"
	"docket/internal/server/internal/handin"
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

// readHandIn reads the branch handed in from git, as work of s.background. It
// fails as handin.Read does, with a *git.Error for a failed run, or with
// errStopping when the run was cut short.
func (s *server) readHandIn(ctx context.Context, req mergeRequest) (logline.MergeRequested, error) {
	ctx, done, ok := s.background.join(ctx)
	if !ok {
		return logline.MergeRequested{}, errStopping
	}
	defer done()
	handed, err := handin.Read(ctx, s.git, req.Dir, req.Branch)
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

// queueMerge logs the branch handed in and answers. A branch that waits its turn
// as the session's own is answered as done, and one that waits as another's, is
// being landed or has landed is refused, each with nothing logged. A hand-in that
// is taken, logged or not, has what is set aside in its project run again. One
// refused tries nothing again, but that a landed branch so refused is finished.
func (s *server) queueMerge(w http.ResponseWriter, session string, handed logline.MergeRequested) {
	s.mu.Lock()
	defer s.mu.Unlock()
	// A send of the same change may have been taken while git ran.
	if s.answerResent(w, handed.Change) {
		return
	}
	waits, err := s.board.Merge.MayHandIn(session, handed.Project, handed.Branch, s.board.Session.Name, s.merges.Landing(handed.Project, handed.Branch))
	if err != nil {
		s.failures.Write(w, err)
		// The message the refusal promises: a branch that has landed may be set
		// aside, its session not told.
		if s.board.Merge.HasLanded(session, handed.Project, handed.Branch) {
			s.merges.FinishAgain(merge.Branch{Session: session, Project: handed.Project, Name: handed.Branch})
			s.askForMerge()
		}
		return
	}
	if waits {
		s.unlogged.Done(handed.Change, s.board.Seq())
		writeDone(w, s.board.Seq())
		s.runAgain(session, handed)
		return
	}
	line, err := s.record(session, logline.ActionMergeRequested, handed)
	if err != nil {
		s.failures.Write(w, err)
		return
	}
	// Before the answer and in the same look, so also when the branch comes back
	// at once. The branch is taken, so a failure is not the hand-in's.
	if err := s.steps.HandedIn(s.held(), session); err != nil {
		errout.Printf(s.stderr, "cannot call off the landing of session %s: %v\n", session, err)
	}
	s.writeChangeReply(w, line)
	s.runAgain(session, handed)
}

// runAgain tells the landing steps of a hand-in taken and has them look at the
// queue. The caller holds mu.
func (s *server) runAgain(session string, handed logline.MergeRequested) {
	s.merges.HandedIn(session, handed.Project, handed.Branch)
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

// landBranches lands what waits, at once and then each time it is asked for,
// until ctx ends.
func (s *server) landBranches(ctx context.Context) {
	for {
		s.merges.Run(ctx)
		select {
		case <-ctx.Done():
			return
		case <-s.mergeKick:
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
		Exists: s.branchExists,
		Land: func(ctx context.Context, repo, branch string) (merge.Outcome, error) {
			landed, err := program.Land(ctx, repo, branch)
			return merge.Outcome(landed), err
		},
		Push: s.pushMain}
}

// branchExists is the merge.Steps Exists of the server. A failed run of git
// comes back as the first line of what git said, or what ended it.
func (s *server) branchExists(ctx context.Context, repo, branch string) (bool, error) {
	_, found, err := s.git.BranchCommit(ctx, repo, branch)
	if failed, ok := errors.AsType[*git.Error](err); ok {
		return false, errors.New(gitReason(failed))
	}
	return found, err
}

// pushMain is the merge.Steps Push of the server. A failed run of git comes back
// as its reason alone, as the whole of it can hold an address with a password.
func (s *server) pushMain(ctx context.Context, repo string) (bool, error) {
	pushed, err := s.git.PushMain(ctx, repo)
	if failed, ok := errors.AsType[*git.Error](err); ok {
		return false, errors.New(failed.PushReason())
	}
	return pushed, err
}

// mergeLook is the merge.Steps Look of the server. It takes mu.
func (s *server) mergeLook(f func(merge.Held)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f(merge.Held{
		Waiting: s.board.Merge.Waiting(),
		// Not the methods of what s.board holds, as a new log file can put new
		// Things in place during a look.
		LandedAt:    func(project, name string) string { return s.board.Merge.LandedAt(project, name) },
		NextPrompt:  func() string { return s.board.Prompts.NextID() },
		HasLandTool: func(session string) bool { return s.board.Session.Started(session) },
		Ended:       func(session string) bool { return s.board.Session.Ended(session) },
		// recordStep, as a branch that landed is logged also while stopping.
		RecordBegun: func(session, action string, data any) error {
			_, err := s.recordStep(session, action, data)
			return err
		},
	})
}
