package project

import (
	"fmt"
	"iter"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// IsFolder reports whether path is absolute, clean and an existing directory.
func IsFolder(path string) bool {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// Known lists, of the sessions' project paths and those of the units, those
// worth a bd lookup: absolute, clean paths of existing directories, and for
// units only trusted ones. The sessions' come first, then the units', in their
// order and with repeats.
func Known(ofSessions, ofUnits []string, trusted map[string]bool) []string {
	var projects []string
	for _, project := range ofSessions {
		if IsFolder(project) {
			projects = append(projects, project)
		}
	}
	for _, project := range ofUnits {
		if trusted[project] && IsFolder(project) {
			projects = append(projects, project)
		}
	}
	return projects
}

// Trusts reports whether the record at path record makes project one to trust:
// project is absolute and the record lies under it.
func Trusts(project, record string) bool {
	rel, err := filepath.Rel(project, record)
	return err == nil && filepath.IsAbs(project) && rel != ".." && !strings.HasPrefix(rel, "../")
}

// Remembered gives, never nil, the folders docket trusts after a restart, as each
// still holds a record of a unit logged for it. units holds the project path and
// unit of each status logged; hasRecord says whether the folder holds a record of
// the unit, and is asked of every one of them.
func Remembered(units iter.Seq[[2]string], hasRecord func(project, unit string) bool) map[string]bool {
	remembered := map[string]bool{}
	for unit := range units {
		if hasRecord(unit[0], unit[1]) {
			remembered[unit[0]] = true
		}
	}
	return remembered
}

// Startable returns the names of the directories directly in workspace that
// are not hidden, sorted; never nil. A blank workspace has none.
func Startable(workspace string) ([]string, error) {
	projects := []string{}
	if workspace == "" {
		return projects, nil
	}
	entries, err := os.ReadDir(workspace)
	if err != nil {
		return nil, fmt.Errorf("cannot list the projects in %s: %w", workspace, err)
	}
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			projects = append(projects, e.Name())
		}
	}
	return projects, nil
}

// CanStart reports whether project is the directory of one of the names in
// workspace.
func CanStart(project, workspace string, names []string) bool {
	name := filepath.Base(project)
	return slices.Contains(names, name) && project == filepath.Join(workspace, name)
}

// Shown is folder with a trailing slash, and with "~" for the home folder when
// folder is it or under it.
func Shown(folder, home string) string {
	shown := folder + "/"
	if home == "" {
		return shown
	}
	if rest, ok := strings.CutPrefix(shown, filepath.Clean(home)+"/"); ok {
		return "~/" + rest
	}
	return shown
}

// ShownWorkspace is Shown of the workspace without its trailing slash, and ""
// for no workspace.
func ShownWorkspace(workspace, home string) string {
	if workspace == "" {
		return ""
	}
	return strings.TrimSuffix(Shown(workspace, home), "/")
}
