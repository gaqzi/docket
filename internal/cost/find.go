// Which transcripts a project has, and which bead each belongs to.

package cost

import (
	"encoding/json"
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
	folders, err := os.ReadDir(projectsDir)
	if err != nil {
		return nil, fmt.Errorf("list the projects folder: %w", err)
	}
	main := folderName(root)
	for _, folder := range folders {
		worktree, isWorktree := strings.CutPrefix(folder.Name(), main+worktreesPart)
		if !folder.IsDir() || !isWorktree && folder.Name() != main {
			continue
		}
		worktreeBead := ""
		if isWorktree {
			worktreeBead = beadOfWorktree(worktree, found.beads)
		}
		if err := found.addFolder(filepath.Join(projectsDir, folder.Name()), root, worktreeBead); err != nil {
			return nil, err
		}
	}
	return found, nil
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
	entries, err := os.ReadDir(projectsDir)
	if err != nil {
		return fmt.Errorf("list the projects folder: %w", err)
	}
	main := folderName(root)
	ofProject := func(entry os.DirEntry) bool {
		return entry.IsDir() && (entry.Name() == main || strings.HasPrefix(entry.Name(), main+worktreesPart))
	}
	if !slices.ContainsFunc(entries, ofProject) {
		return fmt.Errorf("no folder of its transcripts: %s", filepath.Join(projectsDir, folderName(root)))
	}
	return nil
}

// addFolder adds the transcripts of one project folder, whose worktree is
// worktreeBead's, or no bead's when it is empty.
func (t *Transcripts) addFolder(folder, root, worktreeBead string) error {
	sessions, err := listSessions(folder, func(err error) error { return err })
	if err != nil {
		return err
	}
	for _, session := range sessions {
		sessionBead := worktreeBead
		if sessionBead == "" && session.listed {
			sessionBead, err = beadOfSession(session.path, root, t.beads)
			if err != nil {
				return err
			}
		}
		if session.listed {
			t.byBead[sessionBead] = append(t.byBead[sessionBead], transcriptFile{path: session.path, role: mainRole})
		}
		for id, bead := range beadsOfSubagents(session.agents, t.beads, sessionBead) {
			t.byBead[bead] = append(t.byBead[bead], session.agents[id].transcriptFile)
		}
	}
	return nil
}

// sessionFiles are the files of one session in one project folder.
type sessionFiles struct {
	id string
	// path is where its transcript is, when listed, else where it would be:
	// Claude Code moves a transcript, and its subagents may stay.
	path   string
	listed bool
	agents map[string]subagent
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
		if !entry.IsDir() && !isTranscript {
			continue
		}
		session := byID[id]
		if session == nil {
			session = &sessionFiles{id: id, path: filepath.Join(folder, id+".jsonl")}
			byID[id] = session
		}
		if !entry.IsDir() {
			session.listed = true
			continue
		}
		session.agents, err = readSubagents(filepath.Join(folder, id, "subagents"))
		if err != nil {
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
		if entry.IsDir() || !isAgent || !isTranscript {
			return nil
		}
		said, metaErr := readMeta(strings.TrimSuffix(path, ".jsonl") + ".meta.json")
		role := said.AgentType
		if role == "" {
			role = unknownRole
		}
		agents[id] = subagent{
			path: path, role: role, purpose: said.Description, metaErr: metaErr,
			id:     id,
			parent: said.ParentAgentID,
		}
		return nil
	})
	return agents, err
}

// readMeta reads a meta file; a missing one says nothing.
func readMeta(path string) (meta, error) {
	data, err := readRegular(path)
	if errors.Is(err, fs.ErrNotExist) {
		return meta{}, nil
	}
	if err != nil {
		return meta{}, fmt.Errorf("read a meta file: %w", err)
	}
	var said meta
	if err := json.Unmarshal(data, &said); err != nil {
		return meta{}, fmt.Errorf("read the meta file %s: %w", path, err)
	}
	return said, nil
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
	for id, agent := range agents {
		of[id] = sessionBead
		seen := map[string]bool{}
		for ok := true; ok && !seen[agent.id]; agent, ok = agents[agent.parent] {
			seen[agent.id] = true
			if named := namedBead(agent.purpose, beads); named != "" {
				of[id] = named
				break
			}
		}
	}
	return of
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
