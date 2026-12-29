// Which transcripts a project has, and which bead each belongs to.

package cost

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

const (
	mainRole    = "main"
	unknownRole = "unknown"
	// worktreesPart stands between a project's folder name and a worktree's.
	worktreesPart = "--claude-worktrees-"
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
	byBead map[string][]transcript
}

// transcript is one transcript file, with what its place and meta file say.
type transcript struct {
	path    string
	role    string
	purpose string
	// metaErr is why its meta file cannot be taken, which fails its line.
	metaErr error
}

// subagent is a transcript of a subagent, with what decides its bead.
type subagent struct {
	transcript

	id, parent string
}

// meta is what is read of a subagent's .meta.json.
type meta struct {
	AgentType     string `json:"agentType"`
	Description   string `json:"description"`
	ParentAgentID string `json:"parentAgentId"`
}

// Find attributes every transcript of the project at root, whose main checkout
// it is, among the folders of projectsDir. It reads folder names and meta files
// only. It fails when projectsDir does not exist, or when it or a folder in it
// cannot be read. A meta file that cannot be read, or is not JSON, names
// no bead and no parent: its transcript is the worktree's bead's, or no bead's,
// and Line fails for that one.
func Find(projectsDir, root string, beads []Bead) (*Transcripts, error) {
	found := &Transcripts{beads: map[string]Bead{}, byBead: map[string][]transcript{}}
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
		if err := found.addFolder(filepath.Join(projectsDir, folder.Name()), worktreeBead); err != nil {
			return nil, err
		}
	}
	return found, nil
}

// addFolder adds the transcripts of one project folder, whose worktree is
// worktreeBead's, or no bead's when it is empty.
func (t *Transcripts) addFolder(folder, worktreeBead string) error {
	entries, err := readDir(folder)
	if err != nil {
		return fmt.Errorf("list the transcripts: %w", err)
	}
	for _, entry := range entries {
		path := filepath.Join(folder, entry.Name())
		if !entry.IsDir() {
			if filepath.Ext(path) == ".jsonl" {
				t.byBead[worktreeBead] = append(t.byBead[worktreeBead], transcript{path: path, role: mainRole})
			}
			continue
		}
		agents, err := readSubagents(filepath.Join(path, "subagents"))
		if err != nil {
			return err
		}
		for id, bead := range beadsOfSubagents(agents, t.beads, worktreeBead) {
			t.byBead[bead] = append(t.byBead[bead], agents[id].transcript)
		}
	}
	return nil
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
// one its description or a parent's names, else worktreeBead.
func beadsOfSubagents(agents map[string]subagent, beads map[string]Bead, worktreeBead string) map[string]string {
	of := map[string]string{}
	for id, agent := range agents {
		of[id] = worktreeBead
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
