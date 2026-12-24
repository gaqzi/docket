package server

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"docket/internal/board"
	"docket/internal/richtext"
	"docket/internal/work"
)

const (
	// defaultGitTimeout limits each git run when Options.GitTimeout is zero.
	defaultGitTimeout = 5 * time.Second
	// maxFileReads limits the file reads the server makes at once.
	maxFileReads = 4
	// maxFileBytes is the largest file docket shows.
	maxFileBytes = 1 << 20
	// maxImagePixels is the most pixels, width times height, of an image docket shows.
	maxImagePixels = 40_000_000
	// maxPathBytes is PATH_MAX on Linux.
	maxPathBytes = 4096
	// fileWriteTimeout limits how long writing a file answer may take.
	fileWriteTimeout = 3 * time.Second
)

// The areas of a project a path can be in. The scratch area is the project's
// top-level tmp/ and .dispatch/ folders, shown without asking git.
const (
	areaProject  = "project"
	areaScratch  = "scratch"
	areaWorktree = "worktree"
)

// filePlan is where a path asked for lies: Rel is the clean path below the
// project, Area one of the areas above. Worktree names the worktree of a
// worktree path, and Dotted tells that a part of a scratch path below its tmp/
// or .dispatch/ folder starts with a dot.
type filePlan struct {
	Rel      string
	Area     string
	Worktree string
	Dotted   bool
}

// fileRefusal is an answer the path alone decides.
type fileRefusal struct {
	Status int
	Text   string
}

// pathForm refuses an empty path, one over 4096 bytes or one holding a NUL.
func pathForm(path string) *fileRefusal {
	if path == "" || len(path) > maxPathBytes || strings.ContainsRune(path, 0) {
		return &fileRefusal{Status: http.StatusBadRequest, Text: "path is not a file path"}
	}
	return nil
}

// planFilePath makes the path relative to the project and names its area. It
// looks at the text only, never at the file system.
func planFilePath(project, path string) (filePlan, *fileRefusal) {
	if refusal := pathForm(path); refusal != nil {
		return filePlan{}, refusal
	}
	outside := &fileRefusal{Status: http.StatusForbidden, Text: fmt.Sprintf("%s is outside %s", path, project)}
	rel := filepath.Clean(path)
	if filepath.IsAbs(path) {
		var under bool
		rel, under = strings.CutPrefix(rel, project+"/")
		if !under {
			return filePlan{}, outside
		}
	}
	if rel == "." || rel == ".." || strings.HasPrefix(rel, "../") {
		return filePlan{}, outside
	}
	parts := strings.Split(rel, "/")
	switch {
	case len(parts) > 1 && (parts[0] == "tmp" || parts[0] == ".dispatch"):
		dotted := false
		for _, part := range parts[1:] {
			dotted = dotted || strings.HasPrefix(part, ".")
		}
		return filePlan{Rel: rel, Area: areaScratch, Dotted: dotted}, nil
	case len(parts) > 3 && parts[0] == ".claude" && parts[1] == "worktrees":
		return filePlan{Rel: rel, Area: areaWorktree, Worktree: parts[2]}, nil
	}
	return filePlan{Rel: rel, Area: areaProject}, nil
}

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
	if page := r.Header.Get("Docket-Page"); page != "" && !sessionPattern.MatchString(page) {
		writeError(w, http.StatusBadRequest, "Docket-Page is not a page id")
		return
	}
	page, ok := pageID(w, r)
	if !ok {
		return
	}
	session, path := r.URL.Query().Get("session"), r.URL.Query().Get("path")
	if refusal := pathForm(path); refusal != nil {
		writeError(w, refusal.Status, refusal.Text)
		return
	}
	s.mu.Lock()
	project, known := s.board.Project(session)
	s.mu.Unlock()
	if !known {
		writeError(w, http.StatusNotFound, session+" is not a session on the docket")
		return
	}
	var plan filePlan
	var answer fileAnswer
	refused := !work.SessionRunsIn(s.sessionsDir, session, project)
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
	_, err := s.record(page, board.ActionFileOpened, fileOpened{Session: session, Project: project, Path: path, Status: answer.status, GitError: answer.gitError})
	s.mu.Unlock()
	var unwritten *logWriteError
	if errors.As(err, &unwritten) {
		err = &publicError{text: "cannot write the log", cause: err}
	}
	if err != nil {
		s.writeFailure(w, err)
		return
	}
	send := func() { writeJSON(w, answer.status, answer.body) }
	// A text reply is encoded before the deadline is set, which is for the write
	// alone.
	if reply, ok := answer.body.(textReply); ok {
		encoded, err := encodeTextReply(reply, acceptsGzip(r.Header.Values("Accept-Encoding")))
		if err != nil {
			s.writeFailure(w, err)
			return
		}
		send = func() { writeTextReply(w, answer.status, encoded) }
	}
	// A reader that stops reading must not hold the connection for good.
	deadline := time.Now().Add(fileWriteTimeout)
	if err := http.NewResponseController(w).SetWriteDeadline(deadline); err != nil && !errors.Is(err, http.ErrNotSupported) {
		fmt.Fprintf(s.stderr, "cannot set the write deadline for %s: %v\n", path, err)
	}
	send()
}

// planRead plans the path and checks the project, the checks that come before
// a read slot is taken. It reports true with the refusal when one fails.
func planRead(project, asked string) (filePlan, fileAnswer, bool) {
	if filepath.Clean(project) == "/" {
		return filePlan{}, deny(http.StatusForbidden, "/ is not a project docket reads files from"), true
	}
	plan, refusal := planFilePath(project, asked)
	if refusal != nil {
		return filePlan{}, deny(refusal.Status, "%s", refusal.Text), true
	}
	if !isProjectDir(project) {
		return filePlan{}, deny(http.StatusForbidden, "%s is not a directory", project), true
	}
	return plan, fileAnswer{}, false
}

// answerFile runs the checks after the read slot's, in order, and answers with
// the first that fails or with the file's text. It holds no lock; the caller
// holds a read slot.
func (s *server) answerFile(ctx context.Context, plan filePlan, project, asked string) fileAnswer {
	// The trailing "/." makes the open demand a folder, as in walkParts.
	root, err := os.OpenRoot(project + "/.")
	if err != nil {
		return deny(http.StatusInternalServerError, "cannot open %s: %v", project, err)
	}
	defer root.Close()
	dir, name, seen, answer, failed := walkParts(root, plan.Rel, asked, project)
	if failed {
		return answer
	}
	if dir != root {
		defer dir.Close()
	}
	if answer, failed := s.checkArea(ctx, plan, asked, project); failed {
		return answer
	}
	return readText(s.colours, dir, name, plan.Rel, asked, seen)
}

// changed answers for a path whose folder or file is no longer the one docket
// looked at.
func changed(asked string) fileAnswer {
	return deny(http.StatusConflict, "%s changed while docket was reading it, try again", asked)
}

// walkParts looks at each part of rel with Lstat from the handle of the folder
// before it: a link is refused and a missing part is not found. Each folder
// part is then opened from that same handle and must be the folder Lstat saw,
// so a part swapped after the look is never followed. It returns the handle of
// the last folder, the name of the file in it and what Lstat saw of the file.
// The caller closes the handle unless it is root.
func walkParts(root *os.Root, rel, asked, project string) (*os.Root, string, fs.FileInfo, fileAnswer, bool) {
	notFound := deny(http.StatusNotFound, "%s was not found in %s", asked, project)
	dir := root
	closeDir := func() {
		if dir != root {
			dir.Close()
		}
	}
	parts := strings.Split(rel, "/")
	for i, part := range parts {
		last := i == len(parts)-1
		if last {
			beforeLook(rel)
		}
		info, err := dir.Lstat(part)
		var refusal fileAnswer
		switch {
		case errors.Is(err, fs.ErrNotExist), errors.Is(err, syscall.ENOTDIR):
			refusal = notFound
		case err != nil:
			refusal = deny(http.StatusInternalServerError, "cannot look at %s in %s: %v", asked, project, err)
		case info.Mode()&fs.ModeSymlink != 0:
			refusal = deny(http.StatusForbidden, "%s is a link, and docket does not follow links", asked)
		case last && info.IsDir(), !last && !info.IsDir():
			refusal = notFound
		case last:
			return dir, part, info, fileAnswer{}, false
		}
		if refusal.status != 0 {
			closeDir()
			return nil, "", nil, refusal, true
		}
		beforeFolderOpen(rel)
		// The trailing "/." makes the open demand a folder, so a pipe swapped in
		// for it fails at once with "not a directory" and never blocks.
		next, err := dir.OpenRoot(part + "/.")
		if err != nil {
			// A change only if the part is no longer the folder Lstat saw; any
			// other failure is the open's own.
			swapped, lookErr := swappedSince(dir, part, info)
			closeDir()
			if lookErr == nil && swapped {
				return nil, "", nil, changed(asked), true
			}
			return nil, "", nil, deny(http.StatusInternalServerError, "cannot look at %s in %s: %v", asked, project, err), true
		}
		opened, err := next.Stat(".")
		if err != nil {
			next.Close()
			closeDir()
			return nil, "", nil, deny(http.StatusInternalServerError, "cannot look at %s in %s: %v", asked, project, err), true
		}
		if !os.SameFile(info, opened) {
			next.Close()
			closeDir()
			return nil, "", nil, changed(asked), true
		}
		afterFolderOpen(rel)
		// With the folder's handle held its inode number cannot be handed to
		// another folder, so a second look tells a link or a new folder from
		// the one opened.
		swapped, err := swappedSince(dir, part, opened)
		if err != nil || swapped {
			next.Close()
			closeDir()
			if err != nil {
				return nil, "", nil, deny(http.StatusInternalServerError, "cannot look at %s in %s: %v", asked, project, err), true
			}
			return nil, "", nil, changed(asked), true
		}
		closeDir()
		dir = next
	}
	return nil, "", nil, notFound, true
}

// checkArea decides by the plan's area whether the file may be shown, asking
// git where the area calls for it.
func (s *server) checkArea(ctx context.Context, plan filePlan, asked, project string) (fileAnswer, bool) {
	switch plan.Area {
	case areaScratch:
		if plan.Dotted {
			return deny(http.StatusForbidden, "%s has a part starting with a dot", asked), true
		}
		return fileAnswer{}, false
	case areaWorktree:
		dir := filepath.Join(project, ".claude", "worktrees", plan.Worktree)
		return s.checkGitShows(ctx, dir, strings.TrimPrefix(plan.Rel, ".claude/worktrees/"+plan.Worktree+"/"), asked, true)
	}
	return s.checkGitShows(ctx, project, plan.Rel, asked, false)
}

// checkGitShows asks git in dir whether it is a work tree and shows rel. When
// own is set, dir must be the top level of its work tree.
func (s *server) checkGitShows(ctx context.Context, dir, rel, asked string, own bool) (fileAnswer, bool) {
	top, err := s.runGit(ctx, dir, "rev-parse", "--show-toplevel")
	notTree := deny(http.StatusForbidden, "%s is not a git work tree", dir)
	var failed *gitError
	if errors.As(err, &failed) && failed.notRepository() {
		return notTree, true
	}
	if err != nil {
		return s.gitFailure(err, dir), true
	}
	if own && !sameDir(strings.TrimSpace(string(top)), dir) {
		return notTree, true
	}
	shown, err := s.runGit(ctx, dir, "--literal-pathspecs", "ls-files", "--cached", "--others", "--exclude-standard", "-z", "--", rel)
	if err != nil {
		return s.gitFailure(err, dir), true
	}
	if !gitListsOnly(shown, rel) {
		return deny(http.StatusForbidden, "%s is not a file git shows in %s", asked, dir), true
	}
	return fileAnswer{}, false
}

// gitListsOnly reports whether output, from ls-files -z, holds rel once or
// once per stage and nothing else.
func gitListsOnly(output []byte, rel string) bool {
	entry := rel + "\x00"
	rest := string(output)
	if rest == "" {
		return false
	}
	for rest != "" {
		var found bool
		if rest, found = strings.CutPrefix(rest, entry); !found {
			return false
		}
	}
	return true
}

// sameDir reports whether both paths name one directory once links are
// resolved.
func sameDir(a, b string) bool {
	ra, errA := filepath.EvalSymlinks(a)
	rb, errB := filepath.EvalSymlinks(b)
	return errA == nil && errB == nil && ra == rb
}

// beforeLook runs in walkParts just before the look at the last part; it
// exists for tests.
var beforeLook = func(rel string) {}

// swappedSince looks at name again from the handle of its folder and reports
// whether it is no longer the file or folder info describes: gone, a link, or
// another file. Any other failure of the look is returned.
func swappedSince(dir *os.Root, name string, info fs.FileInfo) (bool, error) {
	again, err := dir.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	// A freed inode number can be handed to the new file, so the kind of file is
	// compared as well.
	return again.Mode()&fs.ModeSymlink != 0 || again.Mode().Type() != info.Mode().Type() || !os.SameFile(again, info), nil
}

// beforeFolderOpen runs in walkParts just before a folder part is opened; it
// exists for tests.
var beforeFolderOpen = func(rel string) {}

// afterFolderOpen runs in walkParts once a folder part is opened and checked,
// before the second look; it exists for tests.
var afterFolderOpen = func(rel string) {}

// afterStat runs in readText once the file is looked at; it exists for tests.
var afterStat = func(name string) {}

// beforeOpen runs in readText just before the open; it exists for tests.
var beforeOpen = func(rel string) {}

// readText opens the file name in dir and answers with its text, and the class
// and length of its coloured tokens when colours gives some, or with its base64
// data when it is a PNG, JPEG, GIF or WebP image, refusing a file that is too
// large or neither, or that is no longer the file Lstat saw. rel is the path
// below the project, which names the language and is given to the test hooks.
func readText(colours *richtext.Colourer, dir *os.Root, name, rel, asked string, seen fs.FileInfo) fileAnswer {
	if !seen.Mode().IsRegular() {
		return deny(http.StatusUnsupportedMediaType, "%s is not text or an image docket shows", asked)
	}
	beforeOpen(rel)
	f, err := dir.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		// The open failed: a change only if the name is no longer the file Lstat
		// saw; any other failure is the open's own.
		if swapped, lookErr := swappedSince(dir, name, seen); lookErr == nil && swapped {
			return changed(asked)
		}
		return deny(http.StatusInternalServerError, "cannot open %s: %v", asked, err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return deny(http.StatusInternalServerError, "cannot look at %s: %v", asked, err)
	}
	if !info.Mode().IsRegular() {
		return deny(http.StatusUnsupportedMediaType, "%s is not text or an image docket shows", asked)
	}
	if !os.SameFile(seen, info) {
		return changed(asked)
	}
	afterStat(rel)
	// With the file's handle held its inode number cannot be handed to another
	// file, so a second look tells a link or a new file from the one opened.
	swapped, err := swappedSince(dir, name, info)
	if err != nil {
		return deny(http.StatusInternalServerError, "cannot look at %s: %v", asked, err)
	}
	if swapped {
		return changed(asked)
	}
	tooLarge := func(size int64) fileAnswer {
		return deny(http.StatusRequestEntityTooLarge, "%s is %d bytes, over the %d bytes docket shows", asked, size, maxFileBytes)
	}
	if info.Size() > maxFileBytes {
		return tooLarge(info.Size())
	}
	data, err := io.ReadAll(io.LimitReader(f, maxFileBytes+1))
	if err != nil {
		return deny(http.StatusInternalServerError, "cannot read %s: %v", asked, err)
	}
	if len(data) > maxFileBytes {
		return tooLarge(int64(len(data)))
	}
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return imageAnswer(data, asked)
	}
	text := string(data)
	return fileAnswer{status: http.StatusOK, body: textReply{Path: asked, Kind: "text", Text: text, Tokens: tokenLengths(colours.FileTokens(rel, text))}}
}

// imageAnswer answers with the base64 data of data when it is a PNG, JPEG, GIF
// or WebP image, and refuses it otherwise.
func imageAnswer(data []byte, asked string) fileAnswer {
	mime := http.DetectContentType(data)
	switch mime {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
		var w, h int
		var err error
		if mime == "image/webp" {
			w, h, err = webpSize(data)
		} else {
			var config image.Config
			config, _, err = image.DecodeConfig(bytes.NewReader(data))
			w, h = config.Width, config.Height
		}
		if err != nil {
			return deny(http.StatusUnsupportedMediaType, "%s is not text or an image docket shows", asked)
		}
		if int64(w)*int64(h) > maxImagePixels {
			return deny(http.StatusRequestEntityTooLarge, "%s is %d by %d pixels, over the 40 megapixel limit docket shows", asked, w, h)
		}
		return fileAnswer{status: http.StatusOK, body: map[string]string{"path": asked, "kind": "image", "type": mime, "data": base64.StdEncoding.EncodeToString(data)}}
	}
	return deny(http.StatusUnsupportedMediaType, "%s is not text or an image docket shows", asked)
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

// notRepository tells that git exited non-zero because the directory is in no
// work tree.
func (e *gitError) notRepository() bool {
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
	answer.gitError = firstLine(failed.stderr)
	if answer.gitError == "" {
		fmt.Fprintf(s.stderr, "git %s in %s: %v\n", strings.Join(failed.args, " "), dir, failed.cause)
	}
	return answer
}
