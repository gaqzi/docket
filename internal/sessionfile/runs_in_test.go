// The one rule of sessionfile.RunsIn as a table: a session runs in a project
// when a session file of the sessions directory names it, as its id or a former
// one, with a working directory equal to the project.

package sessionfile_test

import (
	"testing"

	"docket/internal/sessionfile"
	"docket/internal/testsetup"

	"github.com/stretchr/testify/require"
)

func TestSessionRunsIn_reads_a_sessions_directory_whose_name_holds_glob_characters_literally(t *testing.T) {
	cases := []struct {
		name  string
		dir   string
		files map[string]string
		want  bool
	}{
		{"a folder named with a bracketed number", "a[1]", map[string]string{"a[1]/sessions/11.json": `{"sessionId":"s1","cwd":"/x/shop"}`}, true},
		{"a folder named with an unclosed bracket", "a[b", map[string]string{"a[b/sessions/11.json": `{"sessionId":"s1","cwd":"/x/shop"}`}, true},
		{"a folder named with a class that matches a sibling", "[ab]", map[string]string{"[ab]/sessions/readme.txt": `nothing`, "a/sessions/11.json": `{"sessionId":"s1","cwd":"/x/shop"}`}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			base := t.TempDir()
			testsetup.WriteFiles(t, base, c.files)

			got, _ := sessionfile.RunsIn(base+"/"+c.dir+"/sessions", "s1", "/x/shop")

			require.Equal(t, c.want, got, "expected SessionRunsIn in a folder named %q", c.dir)
		})
	}
}

func TestSessionRunsIn_is_true_only_for_a_session_file_naming_the_session_with_the_project_as_its_cwd(t *testing.T) {
	cases := []struct {
		name    string
		files   map[string]string
		id      string
		project string
		want    bool
	}{
		{"a file naming the id with an equal cwd", map[string]string{"11.json": `{"sessionId":"s1","cwd":"/x/shop"}`}, "s1", "/x/shop", true},
		{"a file naming the id as a former one with an equal cwd", map[string]string{"11.json": `{"sessionId":"s2","cwd":"/x/shop","formerNames":[{"sessionId":"s1"}]}`}, "s1", "/x/shop", true},
		{"a cwd with a trailing slash", map[string]string{"11.json": `{"sessionId":"s1","cwd":"/x/shop/"}`}, "s1", "/x/shop", true},
		{"a cwd that is an ancestor of the project", map[string]string{"11.json": `{"sessionId":"s1","cwd":"/x"}`}, "s1", "/x/shop", false},
		{"a cwd that is a child of the project", map[string]string{"11.json": `{"sessionId":"s1","cwd":"/x/shop/web"}`}, "s1", "/x/shop", false},
		{"a cwd that is a sibling with the project's name as a prefix", map[string]string{"11.json": `{"sessionId":"s1","cwd":"/x/shop-other"}`}, "s1", "/x/shop", false},
		{"a file naming another id", map[string]string{"11.json": `{"sessionId":"s2","cwd":"/x/shop"}`}, "s1", "/x/shop", false},
		{"a file that is not JSON next to a file that holds", map[string]string{"10.json": `not json`, "11.json": `{"sessionId":"s1","cwd":"/x/shop"}`}, "s1", "/x/shop", true},
		{"a file that is not JSON alone", map[string]string{"10.json": `not json`}, "s1", "/x/shop", false},
		{"a file for the id in another cwd next to one that holds", map[string]string{"10.json": `{"sessionId":"s1","cwd":"/y"}`, "11.json": `{"sessionId":"s1","cwd":"/x/shop"}`}, "s1", "/x/shop", true},
		{"a sessions directory that is missing", nil, "s1", "/x/shop", false},
		{"an empty id", map[string]string{"11.json": `{"sessionId":"","cwd":"/x/shop"}`}, "", "/x/shop", false},
		{"an empty project", map[string]string{"11.json": `{"sessionId":"s1","cwd":""}`}, "s1", "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir() + "/sessions"
			testsetup.WriteFiles(t, dir, c.files)

			got, _ := sessionfile.RunsIn(dir, c.id, c.project)

			require.Equal(t, c.want, got, "expected SessionRunsIn(%q, %q)", c.id, c.project)
		})
	}
}
