package server

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"slices"
	"strings"

	"docket/internal/board"
	"docket/internal/server/internal/attachment"
)

const (
	maxAttachmentBytes = 32 << 20
	maxAttachments     = 20
	maxNameBytes       = 200
	maxTextBytes       = 1 << 20
	maxPageBytes       = 16 << 20
	logName            = "log.jsonl"
	pageName           = "page.json"
	seqName            = "seq"
)

// BuildLabel names the build in a report: the VCS revision of info, with
// "-modified" appended when the tree was dirty, or "unknown" when ok is false
// or info holds no revision. It takes the results of debug.ReadBuildInfo.
func BuildLabel(info *debug.BuildInfo, ok bool) string {
	if !ok || info == nil {
		return unknownCommit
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
		return unknownCommit
	case modified == "true":
		return revision + "-modified"
	}
	return revision
}

// unknownCommit is the label of a build, or of a page, whose commit is not known.
const unknownCommit = "unknown"

// pageCommitPattern matches the commits a report may name as its page's.
var pageCommitPattern = regexp.MustCompile(`^(unknown|[0-9a-f]{1,64}(-modified)?)$`)

// upload is a report's multipart body once read: the attachments are already
// stored in the staging folder, and the page is as sent but for its commit,
// which is held apart.
type upload struct {
	text  string
	names []string
	page  pageParts
	// pageCommit is the commit of the page the report was filed from.
	pageCommit string
	staging    string
}

type pageParts struct {
	Model    json.RawMessage `json:"model"`
	Messages json.RawMessage `json:"messages"`
	Scroll   json.RawMessage `json:"scroll"`
	// Connection is the page's record of its connection, kept as sent.
	Connection json.RawMessage `json:"connection,omitempty"`
	// RestoreFrom marks how the page is restored; it is kept exactly as sent.
	RestoreFrom json.RawMessage `json:"restoreFrom,omitempty"`
	// Commit is recorded in the report's line, and not kept in page.json.
	Commit string `json:"commit,omitempty"`
}

func (p pageParts) violation() string {
	switch {
	case len(p.Model) == 0:
		return "model is missing"
	case len(p.Scroll) == 0:
		return "scroll is missing"
	case len(p.Messages) == 0 || p.Messages[0] != '[':
		return "messages is missing or not an array"
	case len(p.Connection) != 0 && p.Connection[0] != '[' && string(p.Connection) != "null":
		return "connection is not an array"
	case p.Commit != "" && !pageCommitPattern.MatchString(p.Commit):
		return fmt.Sprintf("commit %.80q is not unknown or 1 to 64 lowercase hex digits, with or without -modified", p.Commit)
	}
	return ""
}

func refused(format string, args ...any) error {
	return &board.RefusalError{Kind: board.Invalid, Text: fmt.Sprintf(format, args...)}
}

func (s *server) postReport(w http.ResponseWriter, r *http.Request) {
	page, mark, ok := s.pageChange(w, r)
	if !ok {
		return
	}
	up, err := s.readUpload(r)
	if err != nil {
		s.writeFailure(w, err)
		return
	}
	defer func() { _ = os.RemoveAll(up.staging) }() //nolint:errcheck // a no-op once renamed, and a folder left behind harms no report (agreed cleanup-failure-dropped)
	s.mu.Lock()
	defer s.mu.Unlock()
	// Another copy may have been filed while this one was uploading.
	if s.answerResent(w, mark.Change) {
		return
	}
	stored, err := resolvePage(s.board, up.page)
	if err != nil {
		s.writeFailure(w, err)
		return
	}
	if err := storePage(up.staging, stored); err != nil {
		s.writeFailure(w, err)
		return
	}
	filed := board.Filed{
		Mark: board.FiledMarkOf(mark.Change), ID: s.board.NextReportID(), Text: up.text,
		Build: s.build, PageCommit: up.pageCommit, Attachments: up.names, Page: board.PageFolder,
	}
	// Once stopping, the line would be refused, so no folder is moved or placed:
	// docket may exit before the placed one is removed.
	if s.stopping.Load() {
		s.writeFailure(w, errStopping)
		return
	}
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
			_, _ = fmt.Fprintln(s.stderr, removeErr) //nolint:errcheck // there is nobody left to tell (agreed write-failure-dropped)
		}
		s.writeFailure(w, err)
		return
	}
	// The report is filed, so a failure here is reported on stderr and not
	// answered with a 500.
	if err := os.WriteFile(filepath.Join(folder, seqName), []byte(fmt.Sprintf("%d\n", line.Seq)), 0o600); err != nil {
		_, _ = fmt.Fprintf(s.stderr, "cannot write the seq of report %s: %v\n", filed.ID, err) //nolint:errcheck // there is nobody left to tell (agreed write-failure-dropped)
	}
	s.writeChangeReply(w, line)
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
	aside := fmt.Sprintf("%s.orphan-%d", folder, s.clock.Now().Unix())
	if err := os.Rename(folder, aside); err != nil {
		return &publicError{text: "cannot move aside the existing folder of report " + id, cause: err}
	}
	_, _ = fmt.Fprintf(s.stderr, "report folder %s already existed; moved to %s\n", folder, aside) //nolint:errcheck // there is nobody left to tell (agreed write-failure-dropped)
	return nil
}

// storePage writes the page as page.json in the folder.
func storePage(folder string, page pageParts) error {
	pageJSON, err := json.Marshal(page)
	if err != nil {
		return &publicError{text: "cannot encode the page of the report", cause: err}
	}
	if err := os.WriteFile(filepath.Join(folder, pageName), pageJSON, 0o600); err != nil {
		return &publicError{text: "cannot store the page of the report", cause: err}
	}
	return nil
}

// readUpload reads the report's parts, storing each attachment in a new staging
// folder inside the reports folder. On error nothing is left behind.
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
			_ = os.RemoveAll(staging) //nolint:errcheck // the upload has already failed (agreed cleanup-failure-dropped)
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
			if slices.Contains([]string{"", ".", "..", "/", logName, pageName, seqName}, name) || seen[name] {
				return upload{}, refused("attachment names must differ and none may be %s, %s or %s", logName, pageName, seqName)
			}
			if len(name) > maxNameBytes {
				return upload{}, refused("an attachment name is at most %d bytes", maxNameBytes)
			}
			if len(up.names) >= maxAttachments {
				return upload{}, refused("a report holds at most %d attachments", maxAttachments)
			}
			n, err := storeAttachment(filepath.Join(up.staging, name), p, maxAttachmentBytes-attached)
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
	var page pageParts
	if err := json.Unmarshal(pageRaw, &page); err != nil {
		return upload{}, refused("page is not valid: %v", err)
	}
	if v := page.violation(); v != "" {
		return upload{}, refused("page is not valid: %s", v)
	}
	if up.names == nil {
		up.names = []string{}
	}
	up.pageCommit = cmp.Or(page.Commit, unknownCommit)
	page.Commit = ""
	if string(page.Connection) == "null" {
		page.Connection = nil
	}
	up.page = page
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

// storeAttachment stores r at dest, taking at most room bytes, and returns its
// size.
func storeAttachment(dest string, r io.Reader, room int) (int, error) {
	n, err := attachment.Store(dest, r, room)
	if errors.Is(err, attachment.ErrTooLarge) {
		return 0, refused("attachments over 32 MiB")
	}
	if lost, ok := errors.AsType[*attachment.StoreError](err); ok {
		return 0, &publicError{text: lost.Error(), cause: lost.Err}
	}
	return n, err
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
	var line map[string]json.RawMessage
	var d board.Filed
	if err := json.Unmarshal(data, &line); err != nil {
		s.writeFailure(w, &publicError{text: "cannot read report " + id, cause: err})
		return
	}
	if err := json.Unmarshal(data, &d); err != nil {
		s.writeFailure(w, &publicError{text: "cannot read report " + id, cause: err})
		return
	}
	if d.Page != board.PageFolder {
		writeJSON(w, http.StatusOK, data)
		return
	}
	raw, err := os.ReadFile(filepath.Join(s.reportsDir, id, pageName))
	if err == nil {
		var page map[string]json.RawMessage
		if err = json.Unmarshal(raw, &page); err == nil {
			maps.Copy(line, page)
			writeJSON(w, http.StatusOK, line)
			return
		}
	}
	s.writeFailure(w, &publicError{text: "cannot read the page of report " + id, cause: err})
}
