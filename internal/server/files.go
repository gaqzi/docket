package server

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"docket/internal/errout"
	"docket/internal/log"
	"docket/internal/logline"
	"docket/internal/process"
	"docket/internal/project"
	"docket/internal/request"
	"docket/internal/server/internal/projectfile"
	"docket/internal/sessionfile"
)

const (
	// maxFileReads limits the file reads the server makes at once.
	maxFileReads = 4
	// fileWriteTimeout limits how long writing a file answer may take.
	fileWriteTimeout = 3 * time.Second
)

// fileAnswer is what a file request is answered with.
type fileAnswer struct {
	status int
	body   any
	// gitError is the first line of git's stderr when git failed with some.
	gitError string
}

func deny(status int, format string, args ...any) fileAnswer {
	return fileAnswer{status: status, body: map[string]string{"error": fmt.Sprintf(format, args...)}}
}

// imageReply is the reply for an image. Its fields are in the order of their
// keys, the order the other replies' maps are encoded in.
type imageReply struct {
	Data string `json:"data"`
	Kind string `json:"kind"`
	Path string `json:"path"`
	Type string `json:"type"`
}

// fileOpened is the data of a file.opened line.
type fileOpened struct {
	Session string `json:"session"`
	Project string `json:"project"`
	Path    string `json:"path"`
	Status  int    `json:"status"`
	// GitError is the first line of git's stderr, when git failed with some.
	GitError string `json:"git_error,omitempty"`
}

func (s *server) getFile(w http.ResponseWriter, r *http.Request) {
	if page := r.Header.Get("Docket-Page"); page != "" && request.SessionViolation(page) != "" {
		request.Refuse(w, http.StatusBadRequest, "Docket-Page is not a page id")
		return
	}
	page, ok := request.Page(w, r)
	if !ok {
		return
	}
	session, path := r.URL.Query().Get("session"), r.URL.Query().Get("path")
	if refusal := projectfile.CheckPath(path); refusal != nil {
		request.Refuse(w, refusal.Status, refusal.Text)
		return
	}
	s.mu.Lock()
	project, known := s.board.Session.Project(session)
	s.mu.Unlock()
	if !known {
		request.Refuse(w, http.StatusNotFound, session+" is not a session on the docket")
		return
	}
	var plan projectfile.Plan
	var answer fileAnswer
	runs, unreadable := sessionfile.RunsIn(s.sessionsDir, session, project)
	s.reportUnreadable(unreadable)
	refused := !runs
	if refused {
		answer = deny(http.StatusForbidden, "%s is not running in %s", session, project)
	} else {
		plan, answer, refused = planRead(project, path)
	}
	if !refused {
		select {
		case s.reads <- struct{}{}:
			defer func() { <-s.reads }()
			answer = s.answerFile(r.Context(), plan, project, path)
		default:
			answer = deny(http.StatusServiceUnavailable, "too many files are being read, try again")
		}
	}
	s.mu.Lock()
	_, err := s.record(page, logline.ActionFileOpened, fileOpened{Session: session, Project: project, Path: path, Status: answer.status, GitError: answer.gitError})
	s.mu.Unlock()
	if _, ok := errors.AsType[*log.WriteError](err); ok {
		err = &request.PublicError{Text: "cannot write the log", Cause: err}
	}
	if err != nil {
		s.failures.Write(w, err)
		return
	}
	send := func() { request.Answer(w, answer.status, answer.body) }
	// A text reply is encoded before the deadline is set, which is for the write
	// alone.
	if reply, ok := answer.body.(textReply); ok {
		encoded, err := encodeTextReply(reply, request.AcceptsGzip(r.Header.Values("Accept-Encoding")))
		if err != nil {
			s.failures.Write(w, err)
			return
		}
		send = func() { writeTextReply(w, answer.status, encoded) }
	}
	// A reader that stops reading must not hold the connection for good.
	deadline := s.clock.Now().Add(fileWriteTimeout)
	if err := http.NewResponseController(w).SetWriteDeadline(deadline); err != nil && !errors.Is(err, http.ErrNotSupported) {
		errout.Printf(s.stderr, "cannot set the write deadline for %s: %v\n", path, err)
	}
	send()
}

// planRead plans the path and checks the project, the checks that come before
// a read slot is taken. It reports true with the refusal when one fails.
func planRead(dir, asked string) (projectfile.Plan, fileAnswer, bool) {
	if filepath.Clean(dir) == "/" {
		return projectfile.Plan{}, deny(http.StatusForbidden, "/ is not a project docket reads files from"), true
	}
	plan, refusal := projectfile.PlanPath(dir, asked)
	if refusal != nil {
		return projectfile.Plan{}, deny(refusal.Status, "%s", refusal.Text), true
	}
	if !project.IsFolder(dir) {
		return projectfile.Plan{}, deny(http.StatusForbidden, "%s is not a directory", dir), true
	}
	return plan, fileAnswer{}, false
}

// answerFile runs the checks after the read slot's, in order, and answers with
// the first that fails or with the file's text or image. It holds no lock; the
// caller holds a read slot.
func (s *server) answerFile(ctx context.Context, plan projectfile.Plan, project, asked string) fileAnswer {
	got, err := s.files.Read(ctx, plan, project, asked)
	if failed, ok := errors.AsType[*projectfile.GitError](err); ok {
		return s.gitFailure(failed.Err, failed.Dir)
	}
	if err != nil {
		return deny(http.StatusBadGateway, "%v", err)
	}
	if got.Status != http.StatusOK {
		return deny(got.Status, "%s", got.Refusal)
	}
	if got.ImageType != "" {
		return fileAnswer{status: got.Status, body: imageReply{Data: got.ImageData, Kind: "image", Path: asked, Type: got.ImageType}}
	}
	return fileAnswer{status: got.Status, body: s.colouredReply(asked, got.Text, plan.Rel)}
}

// colouredReply is the reply for the text of the file asked for, with the class
// and length of its coloured tokens when there are some. rel is the path below
// the project, which names the language.
func (s *server) colouredReply(asked, text, rel string) textReply {
	return textReply{Path: asked, Kind: "text", Text: text, Tokens: tokenLengths(s.colours.FileTokens(rel, text))}
}

// gitError is a failed git run holding git's stderr.
type gitError struct {
	args   []string
	stderr string
	cause  error
}

func (e *gitError) Error() string {
	return fmt.Sprintf("git %s failed: %v: %s", strings.Join(e.args, " "), e.cause, e.stderr)
}
func (e *gitError) Unwrap() error { return e.cause }

// NotRepository tells that git exited non-zero because the directory is in no
// work tree.
func (e *gitError) NotRepository() bool {
	var exited *exec.ExitError
	return errors.As(e.cause, &exited) && strings.Contains(e.stderr, "not a git repository")
}

// runGit runs git with an argument list in dir, under the git time limit, and
// returns its stdout. A failure is a *gitError.
func (s *server) runGit(ctx context.Context, dir string, args ...string) ([]byte, error) {
	args = append([]string{"-c", "core.fsmonitor=false"}, args...)
	ctx, cancel := context.WithTimeout(ctx, s.gitTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, s.git, args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	cmd.WaitDelay = time.Second
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, &gitError{args: args, stderr: "git did not answer in time", cause: ctx.Err()}
		}
		return nil, &gitError{args: args, stderr: stderr.String(), cause: err}
	}
	return stdout.Bytes(), nil
}

// gitFailure answers 502 without git's stderr, whose first line goes in the
// answer's gitError; a failure with blank stderr is written to the server's
// stderr. A git that did not answer in time says so.
func (s *server) gitFailure(err error, dir string) fileAnswer {
	var failed *gitError
	if !errors.As(err, &failed) {
		return deny(http.StatusBadGateway, "%v", err)
	}
	if errors.Is(failed.cause, context.DeadlineExceeded) || errors.Is(failed.cause, context.Canceled) {
		return deny(http.StatusBadGateway, "%s", failed.stderr)
	}
	answer := deny(http.StatusBadGateway, "git could not list the files in %s", dir)
	answer.gitError = process.FirstLine(failed.stderr)
	if answer.gitError == "" {
		errout.Printf(s.stderr, "git %s in %s: %v\n", strings.Join(failed.args, " "), dir, failed.cause)
	}
	return answer
}
