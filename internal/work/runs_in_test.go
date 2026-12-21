// The one rule of work.SessionRunsIn as a table: a session runs in a project
// when a session file of the sessions directory names it, as its id or a former
// one, with a working directory equal to the project.

package work_test

import (
	"testing"

	"docket/internal/work"
)

func TestSessionRunsIn_reads_a_sessions_directory_whose_name_holds_glob_characters_literally(t *testing.T) {
	cases := []struct {
		name  string
		dir   string
		other string
		want  bool
	}{
		{"a folder named with a bracketed number", "a[1]", "", true},
		{"a folder named with an unclosed bracket", "a[b", "", true},
		{"a folder named with a class that matches a sibling", "[ab]", "a", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			base := t.TempDir()
			if c.other == "" {
				writeFile(t, base+"/"+c.dir+"/sessions/11.json", `{"sessionId":"s1","cwd":"/x/shop"}`)
			} else {
				writeFile(t, base+"/"+c.dir+"/sessions/readme.txt", `nothing`)
				writeFile(t, base+"/"+c.other+"/sessions/11.json", `{"sessionId":"s1","cwd":"/x/shop"}`)
			}

			got := work.SessionRunsIn(base+"/"+c.dir+"/sessions", "s1", "/x/shop")

			if got != c.want {
				t.Fatalf("expected SessionRunsIn in a folder named %q to be %v, got %v", c.dir, c.want, got)
			}
		})
	}
}

func TestSessionRunsIn_is_true_only_for_a_session_file_naming_the_session_with_the_project_as_its_cwd(t *testing.T) {
	cases := []struct {
		name    string
		files   map[string]string
		missing bool
		id      string
		project string
		want    bool
	}{
		{"a file naming the id with an equal cwd", map[string]string{"11.json": `{"sessionId":"s1","cwd":"/x/shop"}`}, false, "s1", "/x/shop", true},
		{"a file naming the id as a former one with an equal cwd", map[string]string{"11.json": `{"sessionId":"s2","cwd":"/x/shop","formerNames":[{"sessionId":"s1"}]}`}, false, "s1", "/x/shop", true},
		{"a cwd with a trailing slash", map[string]string{"11.json": `{"sessionId":"s1","cwd":"/x/shop/"}`}, false, "s1", "/x/shop", true},
		{"a cwd that is an ancestor of the project", map[string]string{"11.json": `{"sessionId":"s1","cwd":"/x"}`}, false, "s1", "/x/shop", false},
		{"a cwd that is a child of the project", map[string]string{"11.json": `{"sessionId":"s1","cwd":"/x/shop/web"}`}, false, "s1", "/x/shop", false},
		{"a cwd that is a sibling with the project's name as a prefix", map[string]string{"11.json": `{"sessionId":"s1","cwd":"/x/shop-other"}`}, false, "s1", "/x/shop", false},
		{"a file naming another id", map[string]string{"11.json": `{"sessionId":"s2","cwd":"/x/shop"}`}, false, "s1", "/x/shop", false},
		{"a file that is not JSON next to a file that holds", map[string]string{"10.json": `not json`, "11.json": `{"sessionId":"s1","cwd":"/x/shop"}`}, false, "s1", "/x/shop", true},
		{"a file that is not JSON alone", map[string]string{"10.json": `not json`}, false, "s1", "/x/shop", false},
		{"a file for the id in another cwd next to one that holds", map[string]string{"10.json": `{"sessionId":"s1","cwd":"/y"}`, "11.json": `{"sessionId":"s1","cwd":"/x/shop"}`}, false, "s1", "/x/shop", true},
		{"a sessions directory that is missing", nil, true, "s1", "/x/shop", false},
		{"an empty id", map[string]string{"11.json": `{"sessionId":"","cwd":"/x/shop"}`}, false, "", "/x/shop", false},
		{"an empty project", map[string]string{"11.json": `{"sessionId":"s1","cwd":""}`}, false, "s1", "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir() + "/sessions"
			if !c.missing {
				for name, body := range c.files {
					writeFile(t, dir+"/"+name, body)
				}
			}

			got := work.SessionRunsIn(dir, c.id, c.project)

			if got != c.want {
				t.Fatalf("expected SessionRunsIn(%q, %q) to be %v, got %v", c.id, c.project, c.want, got)
			}
		})
	}
}
