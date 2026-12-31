// The areas file and the two guides to the page agree with each other and with
// the repo: what script/context prints of an area names things that exist.

package script_test

import (
	"encoding/json/v2"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// redirects is what goes to one other area instead: a string, or a list of
// them.
type redirects []string

func (r *redirects) UnmarshalJSON(data []byte) error {
	var one string
	if err := json.Unmarshal(data, &one); err == nil {
		*r = redirects{one}
		return nil
	}
	return json.Unmarshal(data, (*[]string)(r))
}

type areaEntry struct {
	Side    bool                 `json:"side"`
	About   string               `json:"about"`
	Belongs string               `json:"belongs"`
	NotHere map[string]redirects `json:"not_here"`
	Owns    map[string]string    `json:"owns"`
	Borrows []string             `json:"borrows"`
	MayUse  []string             `json:"may_use"`
	Loads   []string             `json:"loads"`
	Dirs    []string             `json:"dirs"`
	Rules   []string             `json:"rules"`
}

func repoAreas(t *testing.T) map[string]areaEntry {
	t.Helper()
	var file struct {
		Areas map[string]areaEntry `json:"areas"`
	}
	require.NoError(t, json.Unmarshal([]byte(realFile(t, "../../"+areasFile)), &file), "expected the areas file to be readable")
	return file.Areas
}

// missingFields names each field an area must have and lacks: every area says
// what it is about, and a subject, which is no side and not docket, also what
// belongs to it, what does not, and its words.
func missingFields(name string, a areaEntry) []string {
	subject := !a.Side && name != "docket"
	var found []string
	for _, f := range []struct {
		field   string
		missing bool
	}{
		{"about", a.About == ""},
		{"belongs", subject && a.Belongs == ""},
		{"not_here", subject && len(a.NotHere) == 0},
		{"owns", subject && len(a.Owns) == 0},
		{"borrows", subject && len(a.Borrows) == 0},
	} {
		if f.missing {
			found = append(found, fmt.Sprintf("%s has no %s", name, f.field))
		}
	}
	return found
}

func isThere(path string) bool {
	_, err := os.Stat(filepath.Join("..", "..", path))
	return err == nil
}

// areaProblems says everything the areas file names that it or the repo does
// not have, and every word with two owners.
func areaProblems(areas map[string]areaEntry) []string {
	owners := map[string][]string{}
	for _, name := range slices.Sorted(maps.Keys(areas)) {
		for word := range areas[name].Owns {
			owners[word] = append(owners[word], name)
		}
	}

	var problems []string
	for _, word := range slices.Sorted(maps.Keys(owners)) {
		if len(owners[word]) > 1 {
			problems = append(problems, fmt.Sprintf("%q is owned by %v", word, owners[word]))
		}
	}
	for _, name := range slices.Sorted(maps.Keys(areas)) {
		a := areas[name]
		problems = append(problems, missingFields(name, a)...)
		for _, word := range a.Borrows {
			if len(owners[word]) != 1 || owners[word][0] == name {
				problems = append(problems, fmt.Sprintf("%s borrows %q, owned by %v", name, word, owners[word]))
			}
		}
		for _, other := range slices.Concat(a.MayUse, a.Loads, slices.Sorted(maps.Keys(a.NotHere))) {
			if _, ok := areas[other]; !ok {
				problems = append(problems, fmt.Sprintf("%s names the area %q, which is none", name, other))
			}
		}
		for _, dir := range a.Dirs {
			if !isThere(dir) {
				problems = append(problems, fmt.Sprintf("%s names the folder %s, which is not there", name, dir))
			}
		}
		for _, rules := range a.Rules {
			if !isThere(".claude/rules/" + rules + ".md") {
				problems = append(problems, fmt.Sprintf("%s names the rules %q, which have no file", name, rules))
			}
		}
	}
	return problems
}

func TestAreasFile_every_word_area_folder_and_rules_file_it_names_is_there(t *testing.T) {
	t.Parallel()
	areas := repoAreas(t)

	problems := areaProblems(areas)

	require.Empty(t, problems, "expected the areas file to agree with itself and the repo")
}

func TestAreasFile_work_has_its_folder_on_the_server(t *testing.T) {
	t.Parallel()
	areas := repoAreas(t)

	require.Contains(t, areas["work"].Dirs, "internal/work/", "expected work to name its package")
}

var backticked = regexp.MustCompile("`([^`\n]+)`")

// namedFiles is what a guide names in backticks as a file or folder: a path,
// or the name of a script or module. A name with a placeholder is none.
func namedFiles(text string) []string {
	var found []string
	for _, m := range backticked.FindAllStringSubmatch(text, -1) {
		name := m[1]
		isFile := strings.Contains(name, "/") || strings.HasSuffix(name, ".ts") || strings.HasSuffix(name, ".elm")
		if isFile && !strings.ContainsAny(name, "<* ") {
			found = append(found, name)
		}
	}
	return found
}

// guideNames is true when the named file is in the repo; a bare name, such as
// you.ts, stands for the file of that name in a section's folder of e2e.
func guideNames(t *testing.T, name string) bool {
	t.Helper()
	if strings.Contains(name, "/") {
		return isThere(name)
	}
	found, err := filepath.Glob(filepath.Join("..", "..", "e2e", "*", name))
	require.NoError(t, err, "expected to look for %s", name)
	return len(found) > 0
}

func TestGuides_every_file_they_name_is_there(t *testing.T) {
	t.Parallel()
	for _, guide := range []string{"browser-tests", "changing-the-page"} {
		t.Run(guide, func(t *testing.T) {
			t.Parallel()
			named := namedFiles(realFile(t, "../../.claude/rules/"+guide+".md"))

			missing := slices.DeleteFunc(slices.Clone(named), func(name string) bool { return guideNames(t, name) })

			require.NotEmpty(t, named, "expected the guide to name files")
			require.Empty(t, missing, "expected every file the guide names to be there")
		})
	}
}
