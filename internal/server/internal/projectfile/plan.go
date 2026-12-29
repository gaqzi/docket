// Package projectfile reads one file of a project for the file route: whether
// the page may read it, where the path asked for lies, the walk to it, whether
// git shows it and what it holds.
package projectfile

import (
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
)

// maxPathBytes is PATH_MAX on Linux.
const maxPathBytes = 4096

// The areas of a project a path can be in. The scratch area is the project's
// top-level tmp/ and .dispatch/ folders, shown without asking git.
const (
	areaProject  = "project"
	areaScratch  = "scratch"
	areaWorktree = "worktree"
)

// Plan is where a path asked for lies: Rel is the clean path below the project,
// Area one of "project", "scratch" and "worktree". Worktree names the worktree
// of a worktree path, and Dotted tells that a part of a scratch path below its
// tmp/ or .dispatch/ folder starts with a dot.
type Plan struct {
	Rel      string
	Area     string
	Worktree string
	Dotted   bool
}

// Refusal is an answer decided before the file system is looked at.
type Refusal struct {
	Status int
	Text   string
}

// CheckPath refuses an empty path, one over 4096 bytes or one holding a NUL.
func CheckPath(path string) *Refusal {
	if path == "" || len(path) > maxPathBytes || strings.ContainsRune(path, 0) {
		return &Refusal{Status: http.StatusBadRequest, Text: "path is not a file path"}
	}
	return nil
}

// Readable is the plan of a file or folder of a project the page may read: never
// of /, and only for a session that runs there now, which runs tells. It refuses
// a session that does not run in the project, then the project /, and then what
// PlanPath refuses.
func Readable(session, project, path string, runs bool) (Plan, *Refusal) {
	if !runs {
		return Plan{}, &Refusal{Status: http.StatusForbidden, Text: fmt.Sprintf("%s is not running in %s", session, project)}
	}
	if filepath.Clean(project) == "/" {
		return Plan{}, &Refusal{Status: http.StatusForbidden, Text: "/ is not a project docket reads files from"}
	}
	return PlanPath(project, path)
}

// PlanPath makes the path relative to the project and names its area, refusing
// what CheckPath refuses and a path outside the project. It looks at the text
// only, never at the file system.
func PlanPath(project, path string) (Plan, *Refusal) {
	if refusal := CheckPath(path); refusal != nil {
		return Plan{}, refusal
	}
	outside := &Refusal{Status: http.StatusForbidden, Text: fmt.Sprintf("%s is outside %s", path, project)}
	rel := filepath.Clean(path)
	if filepath.IsAbs(path) {
		var under bool
		rel, under = strings.CutPrefix(rel, project+"/")
		if !under {
			return Plan{}, outside
		}
	}
	if rel == "." || rel == ".." || strings.HasPrefix(rel, "../") {
		return Plan{}, outside
	}
	parts := strings.Split(rel, "/")
	switch {
	case len(parts) > 1 && (parts[0] == "tmp" || parts[0] == ".dispatch"):
		dotted := false
		for _, part := range parts[1:] {
			dotted = dotted || strings.HasPrefix(part, ".")
		}
		return Plan{Rel: rel, Area: areaScratch, Dotted: dotted}, nil
	case len(parts) > 3 && parts[0] == ".claude" && parts[1] == "worktrees":
		return Plan{Rel: rel, Area: areaWorktree, Worktree: parts[2]}, nil
	}
	return Plan{Rel: rel, Area: areaProject}, nil
}
