package projectfile

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"image"

	// The GIF, JPEG and PNG header readers imageAnswer decodes sizes with.
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf8"
)

const (
	// maxFileBytes is the largest file docket shows.
	maxFileBytes = 1 << 20
	// maxImagePixels is the most pixels, width times height, of an image docket shows.
	maxImagePixels = 40_000_000
)

// Answer is what a file request is answered with: a file's text, an image, or a
// refusal.
type Answer struct {
	Status int
	// Refusal says why the file is not shown, when Status is not 200.
	Refusal string
	// Text is the text of a text file.
	Text string
	// ImageType is the media type of an image, "" for a text file.
	ImageType string
	// ImageData is the image in base64.
	ImageData string
}

func deny(status int, format string, args ...any) Answer {
	return Answer{Status: status, Refusal: fmt.Sprintf(format, args...)}
}

// Git runs git with the arguments in dir and returns its stdout. An error that
// tells through a NotRepository method that dir is in no work tree is refused
// as such.
type Git func(ctx context.Context, dir string, args ...string) ([]byte, error)

// GitError is a failed git run, which the caller answers for: Dir is where git
// ran and Err what Git returned. Find it with errors.As.
type GitError struct {
	Dir string
	Err error
}

func (e *GitError) Error() string { return fmt.Sprintf("git in %s: %v", e.Dir, e.Err) }

// Unwrap gives what Git returned.
func (e *GitError) Unwrap() error { return e.Err }

// Reader reads the files of projects.
type Reader struct {
	fs  calls
	git Git
}

// NewReader returns a Reader that reads through files and asks git. Hand it
// OS{}, or a value that embeds OS.
func NewReader(files calls, git Git) *Reader {
	return &Reader{fs: files, git: git}
}

// Read walks to the planned file, asks git whether it shows it where the area
// calls for that, and answers with the first check that fails, or with the
// file's text or image. asked is the path as the request named it. It returns a
// *GitError, and no answer, when git fails.
func (r *Reader) Read(ctx context.Context, plan Plan, project, asked string) (Answer, error) {
	// The trailing "/." makes the open demand a folder, as in walkParts.
	root, err := r.fs.OpenProject(project + "/.")
	if err != nil {
		return deny(http.StatusInternalServerError, "cannot open %s: %v", project, err), nil
	}
	defer closeFolder(root)
	dir, name, seen, answer, failed := r.walkParts(root, plan.Rel, asked, project)
	if failed {
		return answer, nil
	}
	if dir != root {
		defer closeFolder(dir)
	}
	answer, refused, err := r.checkArea(ctx, plan, asked, project)
	if err != nil {
		return Answer{}, err
	}
	if refused {
		return answer, nil
	}
	return r.readText(dir, name, asked, seen), nil
}

func closeFolder(dir *os.Root) {
	_ = dir.Close() //nolint:errcheck // closing an os.Root always returns nil
}

// changed answers for a path whose folder or file is no longer the one docket
// looked at.
func changed(asked string) Answer {
	return deny(http.StatusConflict, "%s changed while docket was reading it, try again", asked)
}

// walkParts looks at each part of rel with Lstat from the handle of the folder
// before it: a link is refused and a missing part is not found. Each folder
// part is then opened from that same handle and must be the folder Lstat saw,
// so a part swapped after the look is never followed. It returns the handle of
// the last folder, the name of the file in it and what Lstat saw of the file.
// The caller closes the handle unless it is root.
func (r *Reader) walkParts(root *os.Root, rel, asked, project string) (*os.Root, string, fs.FileInfo, Answer, bool) {
	notFound := deny(http.StatusNotFound, "%s was not found in %s", asked, project)
	dir := root
	closeDir := func() {
		if dir != root {
			closeFolder(dir)
		}
	}
	parts := strings.Split(rel, "/")
	for i, part := range parts {
		last := i == len(parts)-1
		info, err := r.fs.Lstat(dir, part)
		var refusal Answer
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
			return dir, part, info, Answer{}, false
		}
		if refusal.Status != 0 {
			closeDir()
			return nil, "", nil, refusal, true
		}
		// The trailing "/." makes the open demand a folder, so a pipe swapped in
		// for it fails at once with "not a directory" and never blocks.
		next, err := r.fs.OpenRoot(dir, part+"/.")
		if err != nil {
			// A change only if the part is no longer the folder Lstat saw; any
			// other failure is the open's own.
			swapped, lookErr := r.swappedSince(dir, part, info)
			closeDir()
			if lookErr == nil && swapped {
				return nil, "", nil, changed(asked), true
			}
			return nil, "", nil, deny(http.StatusInternalServerError, "cannot look at %s in %s: %v", asked, project, err), true
		}
		opened, err := r.fs.StatFolder(next)
		if err != nil {
			closeFolder(next)
			closeDir()
			return nil, "", nil, deny(http.StatusInternalServerError, "cannot look at %s in %s: %v", asked, project, err), true
		}
		if !os.SameFile(info, opened) {
			closeFolder(next)
			closeDir()
			return nil, "", nil, changed(asked), true
		}
		// With the folder's handle held its inode number cannot be handed to
		// another folder, so a second look tells a link or a new folder from
		// the one opened.
		swapped, err := r.swappedSince(dir, part, opened)
		if err != nil || swapped {
			closeFolder(next)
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
func (r *Reader) checkArea(ctx context.Context, plan Plan, asked, project string) (Answer, bool, error) {
	switch plan.Area {
	case areaScratch:
		if plan.Dotted {
			return deny(http.StatusForbidden, "%s has a part starting with a dot", asked), true, nil
		}
		return Answer{}, false, nil
	case areaWorktree:
		dir := filepath.Join(project, ".claude", "worktrees", plan.Worktree)
		return r.checkGitShows(ctx, dir, strings.TrimPrefix(plan.Rel, ".claude/worktrees/"+plan.Worktree+"/"), asked, true)
	}
	return r.checkGitShows(ctx, project, plan.Rel, asked, false)
}

// checkGitShows asks git in dir whether it is a work tree and shows rel. When
// own is set, dir must be the top level of its work tree.
func (r *Reader) checkGitShows(ctx context.Context, dir, rel, asked string, own bool) (Answer, bool, error) {
	top, err := r.git(ctx, dir, "rev-parse", "--show-toplevel")
	notTree := deny(http.StatusForbidden, "%s is not a git work tree", dir)
	var outside interface{ NotRepository() bool }
	if errors.As(err, &outside) && outside.NotRepository() {
		return notTree, true, nil
	}
	if err != nil {
		return Answer{}, true, &GitError{Dir: dir, Err: err}
	}
	if own && !sameDir(strings.TrimSpace(string(top)), dir) {
		return notTree, true, nil
	}
	shown, err := r.git(ctx, dir, "--literal-pathspecs", "ls-files", "--cached", "--others", "--exclude-standard", "-z", "--", rel)
	if err != nil {
		return Answer{}, true, &GitError{Dir: dir, Err: err}
	}
	if !gitListsOnly(shown, rel) {
		return deny(http.StatusForbidden, "%s is not a file git shows in %s", asked, dir), true, nil
	}
	return Answer{}, false, nil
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

// swappedSince looks at name again from the handle of its folder and reports
// whether it is no longer the file or folder info describes: gone, a link, or
// another file. Any other failure of the look is returned.
func (r *Reader) swappedSince(dir *os.Root, name string, info fs.FileInfo) (bool, error) {
	again, err := r.fs.Lstat(dir, name)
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

// readText opens the file name in dir and answers with its text, or with its
// base64 data when it is a PNG, JPEG, GIF or WebP image, refusing a
// file that is too large or neither, or that is no longer the file Lstat saw.
func (r *Reader) readText(dir *os.Root, name, asked string, seen fs.FileInfo) Answer {
	if !seen.Mode().IsRegular() {
		return deny(http.StatusUnsupportedMediaType, "%s is not text or an image docket shows", asked)
	}
	f, err := r.fs.OpenFile(dir, name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		// The open failed: a change only if the name is no longer the file Lstat
		// saw; any other failure is the open's own.
		if swapped, lookErr := r.swappedSince(dir, name, seen); lookErr == nil && swapped {
			return changed(asked)
		}
		return deny(http.StatusInternalServerError, "cannot open %s: %v", asked, err)
	}
	defer func() { _ = f.Close() }()
	info, err := r.fs.Stat(f)
	if err != nil {
		return deny(http.StatusInternalServerError, "cannot look at %s: %v", asked, err)
	}
	if !info.Mode().IsRegular() {
		return deny(http.StatusUnsupportedMediaType, "%s is not text or an image docket shows", asked)
	}
	if !os.SameFile(seen, info) {
		return changed(asked)
	}
	// With the file's handle held its inode number cannot be handed to another
	// file, so a second look tells a link or a new file from the one opened.
	swapped, err := r.swappedSince(dir, name, info)
	if err != nil {
		return deny(http.StatusInternalServerError, "cannot look at %s: %v", asked, err)
	}
	if swapped {
		return changed(asked)
	}
	tooLarge := func(size int64) Answer {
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
	return Answer{Status: http.StatusOK, Text: string(data)}
}

// imageAnswer answers with the base64 data of data when it is a PNG, JPEG, GIF
// or WebP image, and refuses it otherwise.
func imageAnswer(data []byte, asked string) Answer {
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
		return Answer{Status: http.StatusOK, ImageType: mime, ImageData: base64.StdEncoding.EncodeToString(data)}
	}
	return deny(http.StatusUnsupportedMediaType, "%s is not text or an image docket shows", asked)
}
