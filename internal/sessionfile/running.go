package sessionfile

import (
	"cmp"
	"encoding/json/v2"
	"maps"
	"path/filepath"
	"slices"
	"strings"
)

// Running is a session whose process runs, as its session file gives it. A pid
// that now runs a process with another start time than the file's is not the
// session's process.
type Running struct {
	Session string `json:"session"`
	// Formerly holds the session's former ids, sorted and never nil. No id is
	// in two lines, and none is a running session's own id.
	Formerly []string `json:"formerly"`
	// Name is empty when the file gives none or a blank one.
	Name string `json:"name"`
	// Project is the base name of the working directory, or of the repository
	// above it for one under .claude/worktrees.
	Project string `json:"project"`
	// Status and WaitingFor are as written, empty when the file gives none.
	Status     string `json:"status"`
	WaitingFor string `json:"waitingFor,omitempty"`
}

type runningFile struct {
	namingFile

	PID        int    `json:"pid"`
	ProcStart  any    `json:"procStart"`
	Cwd        string `json:"cwd"`
	Status     string `json:"status"`
	WaitingFor string `json:"waitingFor"`
}

// Running lists one line for each session id of the files whose process
// runs, ordered by id and never nil.
func (f Files) Running() []Running {
	live := runningFiles(f.contents)
	lines := linesByID(live)
	for former, owner := range formerOwners(live) {
		if _, current := lines[former]; current || former == "" {
			continue
		}
		line := lines[owner]
		line.Formerly = append(line.Formerly, former)
		lines[owner] = line
	}
	running := slices.AppendSeq([]Running{}, maps.Values(lines))
	for _, line := range running {
		slices.Sort(line.Formerly)
	}
	slices.SortFunc(running, func(a, b Running) int { return cmp.Compare(a.Session, b.Session) })
	return running
}

// runningFiles keeps the files that give a session id and a working directory
// and name a process that runs, leaving out one whose pid now runs a process
// with another start time than the file's procStart.
func runningFiles(files [][]byte) []runningFile {
	var running []runningFile
	for _, data := range files {
		var f runningFile
		if json.Unmarshal(data, &f, asWritten) != nil {
			continue
		}
		if f.SessionID == "" || f.Cwd == "" || f.PID <= 0 || !pidRuns(f.PID) {
			continue
		}
		if procStart, _ := f.ProcStart.(string); isPidReused(f.PID, procStart) {
			continue
		}
		running = append(running, f)
	}
	return running
}

// linesByID makes the line of each session id, without former ids, from the
// file of the id with the later statusUpdatedAt.
func linesByID(files []runningFile) map[string]Running {
	lines := map[string]Running{}
	updated := map[string]float64{}
	for _, f := range files {
		if at, ok := updated[f.SessionID]; ok && f.StatusUpdatedAt <= at {
			continue
		}
		updated[f.SessionID] = f.StatusUpdatedAt
		name := f.Name
		if strings.TrimSpace(name) == "" {
			name = ""
		}
		repository, _, _ := strings.Cut(f.Cwd, "/.claude/worktrees/")
		lines[f.SessionID] = Running{Session: f.SessionID, Formerly: []string{}, Name: name,
			Project: filepath.Base(repository), Status: f.Status, WaitingFor: f.WaitingFor}
	}
	return lines
}

// formerOwners gives each former id of the files the session id of the file
// that was called it last, by until.
func formerOwners(files []runningFile) map[string]string {
	owners := map[string]string{}
	until := map[string]float64{}
	for _, f := range files {
		for _, was := range f.FormerNames {
			if at, ok := until[was.SessionID]; ok && was.Until <= at {
				continue
			}
			until[was.SessionID] = was.Until
			owners[was.SessionID] = f.SessionID
		}
	}
	return owners
}
