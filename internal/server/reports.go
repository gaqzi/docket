package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"docket/internal/board"
)

const (
	maxAttachmentBytes = 32 << 20
	maxAttachments     = 20
	maxNameBytes       = 200
	maxTextBytes       = 1 << 20
	maxPageBytes       = 16 << 20
	logName            = "log.jsonl"
)

// BuildLabel names the build in a report: the VCS revision of info, with
// "-modified" appended when the tree was dirty, or "unknown" when ok is false
// or info holds no revision. It takes the results of debug.ReadBuildInfo.
func BuildLabel(info *debug.BuildInfo, ok bool) string {
	if !ok || info == nil {
		return "unknown"
	}
	var revision, modified string
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			revision = setting.Value
		case "vcs.modified":
			modified = setting.Value
		}
	}
	switch {
	case revision == "":
		return "unknown"
	case modified == "true":
		return revision + "-modified"
	}
	return revision
}

// upload is a report's multipart body once read: the attachments are already
// stored in the staging folder.
type upload struct {
	text    string
	page    pageParts
	names   []string
	staging string
}

type pageParts struct {
	Model    json.RawMessage `json:"model"`
	Messages json.RawMessage `json:"messages"`
	Scroll   json.RawMessage `json:"scroll"`
}

func (p pageParts) violation() string {
	switch {
	case len(p.Model) == 0:
		return "model is missing"
	case len(p.Scroll) == 0:
		return "scroll is missing"
	case len(p.Messages) == 0 || p.Messages[0] != '[':
		return "messages is missing or not an array"
	}
	return ""
}

func refused(format string, args ...any) error {
	return &board.Refusal{Kind: board.Invalid, Text: fmt.Sprintf(format, args...)}
}

func (s *server) postReport(w http.ResponseWriter, r *http.Request) {
	page, ok := pageID(w, r)
	if !ok {
		return
	}
	up, err := s.readUpload(r)
	if err != nil {
		s.writeFailure(w, err)
		return
	}
	defer func() { _ = os.RemoveAll(up.staging) }() // a no-op once renamed
	s.mu.Lock()
	defer s.mu.Unlock()
	filed := board.Filed{ID: s.board.NextReportID(), Text: up.text, Build: s.build, Attachments: up.names,
		Model: up.page.Model, Messages: up.page.Messages, Scroll: up.page.Scroll}
	// The folder is placed before the report is recorded, so that a failure to
	// place it never leaves a report filed behind a 500.
	folder := filepath.Join(s.reportsDir, filed.ID)
	// A folder already there is a leftover of a crash between the move and the
	// record, and would block every later report under this id. Nothing is
	// deleted: it is renamed aside, to a name outside the r<N> pattern.
	if err := s.moveAsideOrphan(folder, filed.ID); err != nil {
		s.writeFailure(w, err)
		return
	}
	if err := os.Rename(up.staging, folder); err != nil {
		s.writeFailure(w, &publicError{text: "cannot place the folder of report " + filed.ID, cause: err})
		return
	}
	line, err := s.record(page, board.ActionReportFiled, filed)
	if err != nil {
		if removeErr := os.RemoveAll(folder); removeErr != nil {
			fmt.Fprintln(s.stderr, removeErr)
		}
		s.writeFailure(w, err)
		return
	}
	// The report is filed, so a failure here is reported on stderr and not
	// answered with a 500.
	if err := s.writeReportLog(folder, filed.ID, line.Seq); err != nil {
		fmt.Fprintln(s.stderr, err)
	}
	writeJSON(w, http.StatusOK, map[string]string{"id": filed.ID})
}

// moveAsideOrphan renames folder to "<folder>.orphan-<unix seconds>" when it
// exists, and writes both paths to stderr. It returns a publicError when the
// folder cannot be checked or renamed.
func (s *server) moveAsideOrphan(folder, id string) error {
	if _, err := os.Lstat(folder); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return &publicError{text: "cannot check the folder of report " + id, cause: err}
	}
	aside := fmt.Sprintf("%s.orphan-%d", folder, time.Now().Unix())
	if err := os.Rename(folder, aside); err != nil {
		return &publicError{text: "cannot move aside the existing folder of report " + id, cause: err}
	}
	fmt.Fprintf(s.stderr, "report folder %s already existed; moved to %s\n", folder, aside)
	return nil
}

// readUpload reads the report's parts, storing each attachment in a new
// staging folder inside the reports folder. On error nothing is left behind.
func (s *server) readUpload(r *http.Request) (up upload, err error) {
	mr, err := r.MultipartReader()
	if err != nil {
		return upload{}, refused("invalid form: %v", err)
	}
	if err := os.MkdirAll(s.reportsDir, 0o700); err != nil {
		return upload{}, &publicError{text: "cannot create the reports folder", cause: err}
	}
	staging, err := os.MkdirTemp(s.reportsDir, ".staging-")
	if err != nil {
		return upload{}, &publicError{text: "cannot create a staging folder", cause: err}
	}
	up.staging = staging
	defer func() {
		if err != nil {
			_ = os.RemoveAll(staging)
		}
	}()
	var pageRaw []byte
	attached := 0
	seen := map[string]bool{}
	for {
		p, nextErr := mr.NextPart()
		if errors.Is(nextErr, io.EOF) {
			break
		}
		if nextErr != nil {
			return upload{}, refused("invalid form: %v", nextErr)
		}
		switch p.FormName() {
		case "text":
			b, err := readCapped(p, maxTextBytes)
			if errors.Is(err, errTooLarge) {
				return upload{}, refused("text is over %d bytes", maxTextBytes)
			}
			if err != nil {
				return upload{}, refused("invalid form: %v", err)
			}
			up.text = string(b)
		case "page":
			pageRaw, err = readCapped(p, maxPageBytes)
			if errors.Is(err, errTooLarge) {
				return upload{}, refused("page is not valid: over %d bytes", maxPageBytes)
			}
			if err != nil {
				return upload{}, refused("invalid form: %v", err)
			}
		case "files":
			name := path.Base(filepath.ToSlash(p.FileName()))
			if slices.Contains([]string{"", ".", "..", "/", logName}, name) || seen[name] {
				return upload{}, refused("attachment names must differ and none may be %s", logName)
			}
			if len(name) > maxNameBytes {
				return upload{}, refused("an attachment name is at most %d bytes", maxNameBytes)
			}
			if len(up.names) >= maxAttachments {
				return upload{}, refused("a report holds at most %d attachments", maxAttachments)
			}
			n, err := store(filepath.Join(up.staging, name), p, maxAttachmentBytes-attached)
			if err != nil {
				return upload{}, err
			}
			attached += n
			up.names = append(up.names, name)
			seen[name] = true
		}
	}
	if strings.TrimSpace(up.text) == "" && len(up.names) == 0 {
		return upload{}, refused("a report needs text or a file")
	}
	if err := json.Unmarshal(pageRaw, &up.page); err != nil {
		return upload{}, refused("page is not valid: %v", err)
	}
	if v := up.page.violation(); v != "" {
		return upload{}, refused("page is not valid: %s", v)
	}
	if up.names == nil {
		up.names = []string{}
	}
	return up, nil
}

var errTooLarge = errors.New("too large")

// readCapped reads all of r, failing with errTooLarge past limit bytes.
func readCapped(r io.Reader, limit int) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, int64(limit)+1))
	if err != nil {
		return nil, err
	}
	if len(b) > limit {
		return nil, errTooLarge
	}
	return b, nil
}

// store writes r to the file at dest and returns its size; a refusal when r
// holds more than room bytes. A failure names only the file's base name; the
// full cause stays reachable for the log.
func store(dest string, r io.Reader, room int) (int, error) {
	fail := func(err error) error {
		return &publicError{text: "cannot store attachment " + filepath.Base(dest), cause: err}
	}
	f, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return 0, fail(err)
	}
	n, err := io.Copy(f, io.LimitReader(r, int64(room)+1))
	if err != nil {
		_ = f.Close()
		return 0, fail(err)
	}
	if err := f.Close(); err != nil {
		return 0, fail(err)
	}
	if n > int64(room) {
		return 0, refused("attachments over 32 MiB")
	}
	return int(n), nil
}

// writeReportLog writes the log up to line seq into the report's folder.
// The caller holds s.mu.
func (s *server) writeReportLog(folder, id string, seq int) error {
	var out []byte
	for _, line := range s.log.Lines()[:seq] {
		text, err := json.Marshal(line)
		if err != nil {
			return fmt.Errorf("cannot encode log line %d for report %s: %w", line.Seq, id, err)
		}
		out = append(append(out, text...), '\n')
	}
	if err := os.WriteFile(filepath.Join(folder, logName), out, 0o600); err != nil {
		return fmt.Errorf("cannot write the log of report %s: %w", id, err)
	}
	return nil
}

func (s *server) getReport(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s.mu.Lock()
	data, ok := s.board.Report(id)
	s.mu.Unlock()
	if !ok {
		writeError(w, http.StatusNotFound, "No report "+id)
		return
	}
	writeJSON(w, http.StatusOK, data)
}
