// What a session on no bead was for, from what it did: the owner's sense of the
// purposes. What it did is told by internal/cost.

package trend

import (
	"path/filepath"
	"slices"
	"strings"
)

// Did is what a session did itself.
type Did struct {
	// Skills are those it loaded, as named, and Roles those of the agents it ran.
	Skills, Roles []string
	// Files are the paths of those it changed.
	Files     []string
	Committed bool
}

// enoughFiles is how many changed files of the project make a session one that
// built.
const enoughFiles = 3

// PurposeOf is what a session of the project at root was for: define, build,
// both or other.
func PurposeOf(root string, did Did) string {
	defines := slices.ContainsFunc(did.Skills, defining)
	switch {
	case builds(root, did, defines) && defines:
		return "both"
	case builds(root, did, defines):
		return "build"
	case defines:
		return "define"
	}
	return "other"
}

// builds reports whether what the session of the project at root did is
// building. A commit alone is, unless it defines.
func builds(root string, did Did, defines bool) bool {
	ran := func(role string) bool {
		return slices.ContainsFunc(did.Roles, func(of string) bool { return bare(of) == role })
	}
	return ran("implementer") || ran("builder") || did.Committed && (ran("worker") || !defines) || changedCode(root, did.Files) >= enoughFiles
}

// changedCode counts the files of the project at root among paths, each once,
// that are no notes: they lie under its folder, where its worktrees are too,
// and not in a tmp/ at the top of it or of a worktree.
func changedCode(root string, paths []string) int {
	code := map[string]bool{}
	for _, path := range paths {
		file, err := filepath.Rel(root, path)
		if err != nil || !filepath.IsLocal(file) || strings.HasSuffix(file, ".md") {
			continue
		}
		parts := strings.Split(file, string(filepath.Separator))
		if len(parts) > 3 && parts[0] == ".claude" && parts[1] == "worktrees" {
			parts = parts[3:]
		}
		if parts[0] != "tmp" {
			code[file] = true
		}
	}
	return len(code)
}

// defining reports whether loading the skill defines.
func defining(skill string) bool {
	name := bare(skill)
	return name == "feature-design" || name == "review-reports" || strings.HasPrefix(name, "story-definition")
}

// bare is the name of a skill or a role without a leading "/" and what stands
// before ":".
func bare(name string) string {
	name = strings.TrimPrefix(name, "/")
	return name[strings.LastIndexByte(name, ':')+1:]
}
