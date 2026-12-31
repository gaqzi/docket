// Which transcripts a project has, by session, and which bead each belongs to.

package cost

import (
	"cmp"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

const (
	mainRole    = "main"
	unknownRole = "unknown"
	// worktreesPart stands between a project's folder name and a worktree's.
	worktreesPart = "--claude-worktrees-"
	// worktreesDir stands between a project's folder and a worktree's name.
	worktreesDir = "/.claude/worktrees/"
)

// ProjectsDir is the folder of Claude Code's transcripts: projects in
// configDir, or in ~/.claude when that is empty.
func ProjectsDir(configDir string) (string, error) {
	if configDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("find Claude Code's folder: %w", err)
		}
		configDir = filepath.Join(home, ".claude")
	}
	return filepath.Join(configDir, "projects"), nil
}

// Transcripts are a project's transcripts, each attributed to a bead or to none.
type Transcripts struct {
	beads map[string]Bead
	// byBead holds the transcripts of each bead, and under "" those of none.
	byBead map[string][]transcriptFile
}

// transcriptFile is one transcript file, with what its place and meta file say.
type transcriptFile struct {
	path    string
	role    string
	purpose string
	// metaErr is why its meta file cannot be taken, which fails its line.
	metaErr error
	// metaMissing says that it has no meta file.
	metaMissing bool
}

// subagent is a transcript of a subagent, with what decides its bead.
type subagent struct {
	transcriptFile

	id, parent string
}

// meta is what is read of a subagent's .meta.json.
type meta struct {
	AgentType     string `json:"agentType"`
	Description   string `json:"description"`
	ParentAgentID string `json:"parentAgentId"`
}

// Find attributes every transcript of the project at root, whose main checkout
// it is, among the folders of projectsDir. It reads folder names and meta files,
// and the transcript of each session that is not in a bead's worktree. It fails
// when projectsDir does not exist, when it or a folder in it cannot be read, or,
// naming the file, when such a session cannot be read, as it may be on any
// bead. A meta file that cannot be read, or is not JSON, names no bead and no
// parent: its transcript is its session's bead's, or no bead's, and Line fails
// for that one.
func Find(projectsDir, root string, beads []Bead) (*Transcripts, error) {
	found := &Transcripts{beads: map[string]Bead{}, byBead: map[string][]transcriptFile{}}
	for _, b := range beads {
		found.beads[b.ID] = b
	}
	sessions, err := sessionsOf(projectsDir, root, found.beads, func(err error) error { return err })
	if err != nil {
		return nil, err
	}
	for _, id := range slices.Sorted(maps.Keys(sessions)) {
		if err := found.addSession(sessions[id], root); err != nil {
			return nil, err
		}
	}
	return found, nil
}

// addSession adds the transcripts of one session: each on the bead of the
// worktree's folder it is in, else on the one its rows tell. Its subagents that
// name no bead are on that of the longest one.
func (t *Transcripts) addSession(s *session, root string) error {
	ofSession := s.bead
	for _, file := range s.files {
		bead := file.bead
		if bead == "" {
			var err error
			if bead, err = beadOfSession(file.path, root, t.beads); err != nil {
				return err
			}
		}
		if file.path == s.path {
			ofSession = bead
		}
		t.byBead[bead] = append(t.byBead[bead], transcriptFile{path: file.path, role: mainRole})
	}
	for id, bead := range beadsOfSubagents(s.agents, t.beads, ofSession) {
		t.byBead[bead] = append(t.byBead[bead], s.agents[id].transcriptFile)
	}
	return nil
}

// CheckProjectsDir fails, naming it, unless projectsDir can be listed: without
// that no transcript of any project can be read.
func CheckProjectsDir(projectsDir string) error {
	if _, err := os.ReadDir(projectsDir); err != nil {
		return fmt.Errorf("list the projects folder: %w", err)
	}
	return nil
}

// HasFolder fails, naming the folder that is not there, unless projectsDir
// holds one of the transcripts of the project at root: that of its main
// checkout or of a worktree.
func HasFolder(projectsDir, root string) error {
	folders, err := projectFolders(projectsDir, root, nil)
	if err != nil {
		return err
	}
	if len(folders) == 0 {
		return fmt.Errorf("no folder of its transcripts: %s", filepath.Join(projectsDir, folderName(root)))
	}
	return nil
}

// projectFolder is a folder of a project's transcripts: of its main checkout,
// or of a worktree.
type projectFolder struct {
	path string
	// bead is the bead whose worktree's it is, "" when it is no bead's.
	bead string
}

// projectFolders returns the folders of the project at root among those of
// projectsDir, in the order of their names.
func projectFolders(projectsDir, root string, beads map[string]Bead) ([]projectFolder, error) {
	entries, err := os.ReadDir(projectsDir)
	if err != nil {
		return nil, fmt.Errorf("list the projects folder: %w", err)
	}
	main := folderName(root)
	var folders []projectFolder
	for _, entry := range entries {
		worktree, isWorktree := strings.CutPrefix(entry.Name(), main+worktreesPart)
		if !entry.IsDir() || !isWorktree && entry.Name() != main {
			continue
		}
		folder := projectFolder{path: filepath.Join(projectsDir, entry.Name())}
		if isWorktree {
			folder.bead = beadOfWorktree(worktree, beads)
		}
		folders = append(folders, folder)
	}
	return folders, nil
}

// sessionFiles are the files of one session in one project folder.
type sessionFiles struct {
	id string
	// path is its transcript, "" when the folder has none: Claude Code moves a
	// transcript, and its subagents may stay.
	path   string
	agents map[string]subagent
	// unlisted says that the folder of its agents could not be listed.
	unlisted bool
}

// listSessions returns the sessions that a folder of transcripts holds files of,
// in the order of their ids. fail is told of a folder that cannot be listed; the
// error it returns ends the listing, and with nil the listing goes on without
// what that folder holds.
func listSessions(folder string, fail func(error) error) ([]sessionFiles, error) {
	entries, err := readDir(folder)
	if err != nil {
		return nil, fail(fmt.Errorf("list the transcripts: %w", err))
	}
	byID := map[string]*sessionFiles{}
	for _, entry := range entries {
		id, isTranscript := strings.CutSuffix(entry.Name(), ".jsonl")
		// A file named ".jsonl" is of no session.
		if id == "" || !entry.IsDir() && !isTranscript {
			continue
		}
		session := byID[id]
		if session == nil {
			session = &sessionFiles{id: id}
			byID[id] = session
		}
		if !entry.IsDir() {
			session.path = filepath.Join(folder, entry.Name())
			continue
		}
		session.agents, err = readSubagents(filepath.Join(folder, id, "subagents"))
		if err != nil {
			session.unlisted = true
			if err := fail(err); err != nil {
				return nil, err
			}
		}
	}
	sessions := make([]sessionFiles, 0, len(byID))
	for _, id := range slices.Sorted(maps.Keys(byID)) {
		sessions = append(sessions, *byID[id])
	}
	return sessions, nil
}

// session is what there is of one session in the folders of its project.
type session struct {
	id string
	// files are its transcripts: Claude Code writes one, and each is counted.
	files []folderTranscript
	// path is its transcript, "" when there is none; of two, the longer one.
	path string
	size int64
	// bead is the bead whose worktree's folder holds the transcript, or without
	// one its subagents, "" for none.
	bead   string
	agents map[string]subagent
	// unlisted says that a folder of its agents could not be listed.
	unlisted bool
}

// sessionsOf returns the sessions of the project at root, by id, from all its
// folders. fail is as in listSessions.
func sessionsOf(projectsDir, root string, beads map[string]Bead, fail func(error) error) (map[string]*session, error) {
	folders, err := projectFolders(projectsDir, root, beads)
	if err != nil {
		return nil, err
	}
	sessions := map[string]*session{}
	for _, folder := range folders {
		listed, err := listSessions(folder.path, fail)
		if err != nil {
			return nil, err
		}
		for _, files := range listed {
			s := sessions[files.id]
			if s == nil {
				s = &session{id: files.id, agents: map[string]subagent{}}
				sessions[files.id] = s
			}
			s.add(files, folder.bead)
		}
	}
	return sessions, nil
}

// folderTranscript is a session's transcript in one folder.
type folderTranscript struct {
	path string
	// bead is that of the folder, "" for none.
	bead string
}

// add adds what a folder, of the worktree of bead, holds of the session.
func (s *session) add(files sessionFiles, bead string) {
	maps.Copy(s.agents, files.agents)
	s.unlisted = s.unlisted || files.unlisted
	if files.path == "" {
		if s.path == "" && bead != "" {
			s.bead = bead
		}
		return
	}
	s.files = append(s.files, folderTranscript{path: files.path, bead: bead})
	var size int64
	// One that cannot be looked at is taken as empty: reading it says why.
	if info, err := os.Stat(files.path); err == nil {
		size = info.Size()
	}
	if s.path == "" || size > s.size {
		s.path, s.size, s.bead = files.path, size, bead
	}
}

// readDir is os.ReadDir, with nothing in a folder that does not exist.
func readDir(dir string) ([]os.DirEntry, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return entries, err
}

// readSubagents returns the subagents of one session by id, from the
// agent-<id>.jsonl files at any depth under dir.
func readSubagents(dir string) (map[string]subagent, error) {
	agents := map[string]subagent{}
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("list the subagents: %w", err)
		}
		name, isAgent := strings.CutPrefix(entry.Name(), "agent-")
		id, isTranscript := strings.CutSuffix(name, ".jsonl")
		if entry.IsDir() || !isAgent || !isTranscript || id == "" {
			return nil
		}
		said, missing, metaErr := readMeta(strings.TrimSuffix(path, ".jsonl") + ".meta.json")
		role := said.AgentType
		if role == "" {
			role = unknownRole
		}
		agents[id] = subagent{
			path: path, role: role, purpose: said.Description, metaErr: metaErr, metaMissing: missing,
			id:     id,
			parent: said.ParentAgentID,
		}
		return nil
	})
	return agents, err
}

// readMeta reads a meta file; a missing one says nothing.
func readMeta(path string) (said meta, missing bool, err error) {
	data, err := readRegular(path)
	if errors.Is(err, fs.ErrNotExist) {
		return meta{}, true, nil
	}
	if err != nil {
		return meta{}, false, fmt.Errorf("read a meta file: %w", err)
	}
	if err := json.Unmarshal(data, &said, asWritten); err != nil {
		return meta{}, false, fmt.Errorf("read the meta file %s: %w", path, err)
	}
	return said, false, nil
}

// readRegular is os.ReadFile of a file that openRegular opens.
func readRegular(path string) (data []byte, err error) {
	file, _, err := openRegular(path)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	return io.ReadAll(file)
}

// beadsOfSubagents returns the bead of each subagent of one session, by id: the
// one its description or a parent's names, else sessionBead.
func beadsOfSubagents(agents map[string]subagent, beads map[string]Bead, sessionBead string) map[string]string {
	of := map[string]string{}
	for id := range agents {
		named, _ := beadNamedFor(id, agents, beads)
		of[id] = cmp.Or(named, sessionBead)
	}
	return of
}

// beadNamedFor is the bead that the description of the subagent id, or of a
// parent of it, names, or "" when none does. whole is false when none is named
// and a meta file that could have named one is missing or cannot be taken.
func beadNamedFor(id string, agents map[string]subagent, beads map[string]Bead) (named string, whole bool) {
	seen := map[string]bool{}
	for !seen[id] {
		seen[id] = true
		agent, ok := agents[id]
		if !ok || agent.metaMissing || agent.metaErr != nil {
			return "", false
		}
		if named := namedBead(agent.purpose, beads); named != "" {
			return named, true
		}
		if agent.parent == "" {
			break
		}
		id = agent.parent
	}
	return "", true
}

// namedBead is the bead whose id the description names, or "" when it names
// none or more than one. An id stands alone: it is not part of a longer word of
// letters, digits, ".", "-" and "_", though such punctuation may end it.
func namedBead(description string, beads map[string]Bead) string {
	named := ""
	words := strings.FieldsFuncSeq(description, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune(".-_", r)
	})
	for word := range words {
		word = strings.Trim(word, ".-_")
		if _, isBead := beads[word]; !isBead || word == named {
			continue
		}
		if named != "" {
			return ""
		}
		named = word
	}
	return named
}

// beadOfWorktree is the bead whose id the worktree's folder name starts with,
// the longest when several fit, or "" when none does.
func beadOfWorktree(worktree string, beads map[string]Bead) string {
	longest := ""
	for id := range beads {
		name := folderName(id)
		if (worktree == name || strings.HasPrefix(worktree, name+"-")) && len(id) > len(longest) {
			longest = id
		}
	}
	return longest
}

// folderName is how Claude Code writes a path in the name of a folder: every
// character but an ASCII letter or digit is a "-".
func folderName(path string) string {
	return strings.Map(func(r rune) rune {
		if r <= unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			return r
		}
		return '-'
	}, path)
}
