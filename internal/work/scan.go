package work

import (
	"cmp"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// Unit is one line of work as the board shows it.
type Unit struct {
	Unit     string `json:"unit"`
	Project  string `json:"project"`
	Title    string `json:"title"`
	Standing string `json:"standing"`
	Step     string `json:"step"`
	// WaitingOn is "human" or an RFC 3339 time; Until is that time as HH:MM in
	// its own offset, set only for a blocked unit; Why says what it waits for.
	WaitingOn string `json:"waitingOn,omitempty"`
	Until     string `json:"until,omitempty"`
	Why       string `json:"why,omitempty"`
}

// Scan lists the units found under the working directories of the sessions
// in sessionsDir, ordered by Order. A session file, a record or a directory
// that cannot be read is skipped; a missing sessionsDir finds nothing. The
// result is never nil.
func Scan(sessionsDir string) []Unit {
	units := []Unit{}
	seen := map[string]bool{}
	files, _ := filepath.Glob(filepath.Join(sessionsDir, "*.json"))
	for _, file := range files {
		cwd, err := sessionCwd(file)
		if err != nil || seen[cwd] {
			continue
		}
		seen[cwd] = true
		for _, path := range recordPaths(cwd) {
			text, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			record, err := Parse(string(text))
			if err != nil {
				continue
			}
			units = append(units, toUnit(filepath.Base(path), record))
		}
	}
	return Order(units)
}

func sessionCwd(file string) (string, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	var s struct {
		Cwd string `json:"cwd"`
	}
	if err := json.Unmarshal(data, &s); err != nil {
		return "", err
	}
	if s.Cwd == "" {
		return "", errNoCwd
	}
	return s.Cwd, nil
}

func recordPaths(cwd string) []string {
	var paths []string
	for _, pattern := range []string{".dispatch/*/work-status/*", ".claude/worktrees/*/.dispatch/*/work-status/*"} {
		found, _ := filepath.Glob(filepath.Join(cwd, pattern))
		paths = append(paths, found...)
	}
	return paths
}

func toUnit(file string, r Record) Unit {
	u := Unit{Unit: file, Project: filepath.Base(r.Project), Title: r.Title, Standing: r.Standing, Step: r.Step, WaitingOn: r.WaitingOn, Why: r.Why}
	if r.Standing == "blocked" {
		for _, layout := range []string{time.RFC3339, "2006-01-02T15:04Z07:00"} {
			if t, err := time.Parse(layout, r.WaitingOn); err == nil {
				u.Until = t.Format("15:04")
				break
			}
		}
	}
	return u
}

// Order sorts units in place by standing (done, blocked, working, landed,
// then any other), project, then unit, and returns them.
func Order(units []Unit) []Unit {
	rank := func(standing string) int {
		if i := slices.Index([]string{"done", "blocked", "working", "landed"}, standing); i >= 0 {
			return i
		}
		return 4
	}
	slices.SortStableFunc(units, func(a, b Unit) int {
		return cmp.Or(cmp.Compare(rank(a.Standing), rank(b.Standing)),
			cmp.Compare(a.Project, b.Project), cmp.Compare(a.Unit, b.Unit))
	})
	return units
}
