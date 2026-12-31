// Package sessionfile is what Claude Code's own files say about its sessions.
// What docket makes of that belongs to the package that asks.
package sessionfile

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"syscall"

	"docket/internal/smallfile"
)

// asWritten takes a session file with a byte that is not UTF-8, or half a
// character, and reads U+FFFD in its place.
var asWritten = jsontext.AllowInvalidUTF8(true)

// Files is what the session files of one folder held when they were read.
type Files struct {
	dir      string
	contents [][]byte
}

// Read reads the session files of sessionsDir, skipping one that cannot be read,
// and hands back the folder itself if it could not be listed, but not one that
// does not exist or is not a directory.
func Read(sessionsDir string) (Files, []*fs.PathError) {
	files := Files{dir: sessionsDir}
	entries, err := os.ReadDir(sessionsDir)
	for _, e := range entries {
		file := filepath.Join(sessionsDir, e.Name())
		if filepath.Ext(file) != ".json" {
			continue
		}
		data, err := smallfile.Read(file)
		if err != nil {
			continue
		}
		files.contents = append(files.contents, data)
	}
	return files, smallfile.Unlisted(err)
}

// Len is the number of session files read.
func (f Files) Len() int {
	return len(f.contents)
}

// Folders returns the working directories of the files that name one, in the
// order the files were read.
func (f Files) Folders() []string {
	var folders []string
	for _, data := range f.contents {
		if cwd, err := cwdOf(data); err == nil {
			folders = append(folders, cwd)
		}
	}
	return folders
}

// Holds reports whether the process pid runs and its session file names session,
// as its id or a former one. It reads that file again at the call. pid is the
// text that names the file.
func (f Files) Holds(pid, session string) bool {
	number, err := strconv.Atoi(pid)
	if err != nil || number <= 0 || !pidRuns(number) {
		return false
	}
	data, err := smallfile.Read(filepath.Join(f.dir, pid+".json"))
	if err != nil {
		return false
	}
	return holdsSession(data, session)
}

// NameOf returns the name of the first session file that holds id, or "" when id
// is empty or no file holds it.
func (f Files) NameOf(id string) string {
	if id == "" {
		return ""
	}
	for _, data := range f.contents {
		if !holdsSession(data, id) {
			continue
		}
		var s struct {
			Name string `json:"name"`
		}
		if json.Unmarshal(data, &s, asWritten) == nil {
			return s.Name
		}
	}
	return ""
}

// RunsIn reports whether a session file in sessionsDir holds session id with a
// working directory equal to project, after cleaning both. An ancestor or a
// descendant does not match. An empty argument, a missing directory and
// unreadable or invalid files give false. It also hands back sessionsDir if it
// could not be listed, as Read does.
func RunsIn(sessionsDir, id, project string) (bool, []*fs.PathError) {
	if sessionsDir == "" || id == "" || project == "" {
		return false, nil
	}
	entries, err := os.ReadDir(sessionsDir)
	unreadable := smallfile.Unlisted(err)
	for _, e := range entries {
		path := filepath.Join(sessionsDir, e.Name())
		if filepath.Ext(path) != ".json" {
			continue
		}
		data, err := smallfile.Read(path)
		if err != nil || !holdsSession(data, id) {
			continue
		}
		cwd, err := cwdOf(data)
		if err == nil && filepath.Clean(cwd) == filepath.Clean(project) {
			return true, unreadable
		}
	}
	return false, unreadable
}

var errNoCwd = errors.New("session file has no cwd")

func cwdOf(data []byte) (string, error) {
	var s struct {
		Cwd string `json:"cwd"`
	}
	if err := json.Unmarshal(data, &s, asWritten); err != nil {
		return "", err
	}
	if s.Cwd == "" {
		return "", errNoCwd
	}
	return s.Cwd, nil
}

func pidRuns(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}

// idFields is the part of a session file that holds its session ids.
type idFields struct {
	SessionID   string     `json:"sessionId"`
	FormerNames []formerID `json:"formerNames"`
}

type formerID struct {
	SessionID string `json:"sessionId"`
}

// holdsSession reports whether a session file names id as its session id or
// as a former one.
func holdsSession(data []byte, id string) bool {
	return slices.Contains(sessionIDs(data), id)
}

// sessionIDs returns the session id of a session file and its former ones, nil
// for a file that is not valid.
func sessionIDs(data []byte) []string {
	var s idFields
	if err := json.Unmarshal(data, &s, asWritten); err != nil {
		return nil
	}
	return s.ids()
}

// ids returns the session id and the former ones, "" for one not given.
func (f idFields) ids() []string {
	ids := []string{f.SessionID}
	for _, former := range f.FormerNames {
		ids = append(ids, former.SessionID)
	}
	return ids
}
