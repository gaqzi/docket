// The check of which package under internal/ may use which, by the table under
// "## Packages" in docs/packages.md. The rule and its readers are helpers here,
// as nothing but the check uses them.
package internal_test

import (
	"cmp"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"
)

// source is one Go file, by its path from the repository's root, and the paths
// it imports.
type source struct {
	file    string
	imports []string
}

// complaints says where code and list, a package to what it may use, disagree,
// sorted by file.
func complaints(list map[string][]string, code []source) []string {
	uses := map[string]map[string]bool{}
	var found []string
	for _, src := range code {
		pkg := packageOf(strings.TrimPrefix(path.Dir(src.file), "internal/"))
		if uses[pkg] == nil {
			uses[pkg] = map[string]bool{}
		}
		for _, imported := range src.imports {
			inDocket, ours := strings.CutPrefix(imported, "docket/")
			other := packageOf(strings.TrimPrefix(inDocket, "internal/"))
			if !ours || other == pkg {
				continue
			}
			uses[pkg][other] = true
			if may, listed := list[pkg]; listed && !slices.Contains(may, other) {
				found = append(found, refusal(src.file, pkg, other, may))
			}
		}
	}
	found = append(found, unlisted(list, uses)...)
	found = append(found, unmet(list, uses)...)
	slices.Sort(found)
	return found
}

// packageOf names the package of a folder under internal/: what is in a
// package's own internal/ is part of it.
func packageOf(folder string) string {
	pkg, _, _ := strings.Cut(folder+"/", "/internal/")
	return strings.TrimSuffix(pkg, "/")
}

func refusal(file, pkg, other string, may []string) string {
	allowed := cmp.Or(strings.Join(may, ", "), "nothing")
	return fmt.Sprintf("%s: %s may not use %s; it may use %s (docs/packages.md)", file, pkg, other, allowed)
}

// unlisted names each package of the code that has no row.
func unlisted(list map[string][]string, uses map[string]map[string]bool) []string {
	var found []string
	for pkg := range uses {
		if _, listed := list[pkg]; !listed {
			found = append(found, fmt.Sprintf("internal/%s has no row in docs/packages.md: say there what it is for and what it may use", pkg))
		}
	}
	return found
}

// unmet names each row without a folder, and each use a row allows that the
// package does not make.
func unmet(list map[string][]string, uses map[string]map[string]bool) []string {
	var found []string
	for pkg, may := range list {
		used, exists := uses[pkg]
		if !exists {
			found = append(found, fmt.Sprintf("docs/packages.md has a row for %s, and there is no internal/%s", pkg, pkg))
			continue
		}
		for _, other := range may {
			if !used[other] {
				found = append(found, fmt.Sprintf("docs/packages.md lets %s use %s, and it does not", pkg, other))
			}
		}
	}
	return found
}

// listIn reads the list from the text of docs/packages.md: the first and last
// columns of the first table under "## Packages".
func listIn(page string) (map[string][]string, error) {
	_, section, _ := strings.Cut(page, "\n## Packages\n")
	section, _, _ = strings.Cut(section, "\n## ")
	var table []string
	for line := range strings.Lines(section) {
		if strings.HasPrefix(line, "|") {
			row := strings.TrimSuffix(strings.TrimRight(line, " \n"), "|")
			table = append(table, strings.TrimPrefix(row, "|"))
		} else if table != nil {
			break
		}
	}
	// The first two lines are the header and the rule under it.
	if len(table) < 3 {
		return nil, errors.New(`docs/packages.md has no table of packages under "## Packages"`)
	}
	list := map[string][]string{}
	for _, row := range table[2:] {
		cells := strings.Split(row, "|")
		pkg, mayUse := strings.Trim(cells[0], " `"), cells[len(cells)-1]
		if _, listed := list[pkg]; listed {
			return nil, fmt.Errorf("docs/packages.md has more than one row for %s: keep one", pkg)
		}
		if strings.TrimSpace(mayUse) == "" {
			return nil, fmt.Errorf(`docs/packages.md has an empty "May use" cell for %s: for none, write the word "nothing"`, pkg)
		}
		list[pkg] = names(mayUse)
	}
	return list, nil
}

// names splits a "May use" cell.
func names(cell string) []string {
	if strings.TrimSpace(cell) == "nothing" {
		return nil
	}
	var found []string
	for name := range strings.SplitSeq(cell, ",") {
		found = append(found, strings.TrimSpace(name))
	}
	return found
}

// listAt reads the list from the file at path.
func listAt(path string) (map[string][]string, error) {
	page, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return listIn(string(page))
}

// sourcesIn reads the Go files under internal/ of root that are not tests,
// leaving out what Go itself ignores.
func sourcesIn(root fs.FS) ([]source, error) {
	var code []source
	err := fs.WalkDir(root, "internal", func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ignored(entry) {
			return fs.SkipDir
		}
		if entry.IsDir() || !isCode(entry.Name()) {
			return nil
		}
		imports, err := importsOf(root, file)
		code = append(code, source{file, imports})
		return err
	})
	return code, err
}

// ignored reports a folder Go does not build.
func ignored(entry fs.DirEntry) bool {
	name := entry.Name()
	return entry.IsDir() && (name == "testdata" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_"))
}

// isCode reports a Go file that Go builds and that is not a test.
func isCode(name string) bool {
	return strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go") &&
		!strings.HasPrefix(name, ".") && !strings.HasPrefix(name, "_")
}

func importsOf(root fs.FS, file string) ([]string, error) {
	text, err := fs.ReadFile(root, file)
	if err != nil {
		return nil, err
	}
	parsed, err := parser.ParseFile(token.NewFileSet(), file, text, parser.ImportsOnly)
	if err != nil {
		return nil, err
	}
	var imports []string
	for _, spec := range parsed.Imports {
		imported, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			return nil, err
		}
		imports = append(imports, imported)
	}
	return imports, nil
}

func TestPackagesUseWhatTheListSays(t *testing.T) {
	list, err := listAt("../docs/packages.md")
	require.NoError(t, err, "expected listAt to read the list of docs/packages.md")
	code, err := sourcesIn(os.DirFS(".."))
	require.NoError(t, err, "expected sourcesIn to read the files under internal/")

	got := complaints(list, code)

	require.Equal(t, []string(nil), got, "expected complaints to find the tree as docs/packages.md says")
}

func TestPackageUseThatDisagreesWithTheListIsToldOf(t *testing.T) {
	tests := []struct {
		name string
		list map[string][]string
		code []source
		want []string
	}{
		{
			name: "an import the list does not allow",
			list: map[string][]string{"log": {"clock"}},
			code: []source{{"internal/log/next.go", []string{"docket/internal/clock", "docket/internal/things"}}},
			want: []string{"internal/log/next.go: log may not use things; it may use clock (docs/packages.md)"},
		},
		{
			name: "a file in a package's internal folder counts as the package",
			list: map[string][]string{"log": {"clock"}},
			code: []source{
				{"internal/log/log.go", []string{"docket/internal/clock"}},
				{"internal/log/internal/x/x.go", []string{"docket/internal/things"}},
			},
			want: []string{"internal/log/internal/x/x.go: log may not use things; it may use clock (docs/packages.md)"},
		},
		{
			name: "a package that may use nothing",
			list: map[string][]string{"clock": nil},
			code: []source{{"internal/clock/clock.go", []string{"docket/internal/log"}}},
			want: []string{"internal/clock/clock.go: clock may not use log; it may use nothing (docs/packages.md)"},
		},
		{
			name: "a folder without a row is told of once",
			list: map[string][]string{"log": nil, "clock": nil},
			code: []source{
				{"internal/log/log.go", nil},
				{"internal/clock/clock.go", nil},
				{"internal/odd/odd.go", []string{"docket/internal/log"}},
				{"internal/odd/more.go", nil},
			},
			want: []string{"internal/odd has no row in docs/packages.md: say there what it is for and what it may use"},
		},
		{
			name: "a row without a folder",
			list: map[string][]string{"log": nil, "gone": {"log"}},
			code: []source{{"internal/log/log.go", nil}},
			want: []string{"docs/packages.md has a row for gone, and there is no internal/gone"},
		},
		{
			name: "an allowed use that no file makes",
			list: map[string][]string{"log": {"clock", "errout"}},
			code: []source{{"internal/log/log.go", []string{"docket/internal/clock"}}},
			want: []string{"docs/packages.md lets log use errout, and it does not"},
		},
		{
			name: "a folder not under internal is a package of its own",
			list: map[string][]string{"session": nil, "session/landing": {"session"}},
			code: []source{
				{"internal/session/session.go", []string{"docket/internal/session/landing"}},
				{"internal/session/landing/landing.go", []string{"docket/internal/session"}},
			},
			want: []string{"internal/session/session.go: session may not use session/landing; it may use nothing (docs/packages.md)"},
		},
		{
			name: "an import of another's internal package or of web is named by its package",
			list: map[string][]string{"server": {"clock", "log"}},
			code: []source{{"internal/server/server.go", []string{
				"docket/internal/clock", "docket/internal/log/internal/datedname", "docket/web",
			}}},
			want: []string{"internal/server/server.go: server may not use web; it may use clock, log (docs/packages.md)"},
		},
		{
			name: "its own internal packages and other modules are no use",
			list: map[string][]string{"log": nil},
			code: []source{
				{"internal/log/log.go", []string{"os", "example.com/docket/internal/things", "docket/internal/log/internal/datedname"}},
				{"internal/log/internal/datedname/datedname.go", []string{"docket/internal/log"}},
			},
			want: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := complaints(tt.list, tt.code)

			require.Equal(t, tt.want, got, "expected complaints of the list and the code")
		})
	}
}

func TestPackageUseComplaintsAreAllGivenByFile(t *testing.T) {
	list := map[string][]string{"log": {"clock"}, "gone": nil}
	code := []source{
		{"internal/rex/rex.go", nil},
		{"internal/log/next.go", []string{"docket/internal/work", "docket/internal/things"}},
		{"internal/log/log.go", []string{"docket/internal/things"}},
	}

	got := complaints(list, code)

	require.Equal(t, []string{
		"docs/packages.md has a row for gone, and there is no internal/gone",
		"docs/packages.md lets log use clock, and it does not",
		"internal/log/log.go: log may not use things; it may use clock (docs/packages.md)",
		"internal/log/next.go: log may not use things; it may use clock (docs/packages.md)",
		"internal/log/next.go: log may not use work; it may use clock (docs/packages.md)",
		"internal/rex has no row in docs/packages.md: say there what it is for and what it may use",
	}, got, "expected complaints to give every complaint, sorted by file")
}

func TestPackageListIsTheLastColumnOfTheFirstTableUnderPackages(t *testing.T) {
	page := "# What each package is for\n\n" +
		"## Packages\n\nOne row for each.\n\n" +
		"| Package  | In one sentence | May use       |\n" +
		"| -------- | --------------- | ------------- |\n" +
		"| `clock`  | Tells the time. | nothing       |\n" +
		"| `server` | Serves, a lot.  | clock, web    |\n\n" +
		"| Word   | Today |\n| ------ | ----- |\n| `idle` | same  |\n\n" +
		"## Later\n\n| Package | Its code |\n| ------- | -------- |\n| `feed`  | feed.go  |\n"

	got, err := listIn(page)

	require.NoError(t, err, "expected listIn to read the table under Packages")
	require.Equal(t, map[string][]string{"clock": nil, "server": {"clock", "web"}}, got, "expected listIn to read that table alone")
}

func TestPackageListWithoutATableUnderPackagesIsAnError(t *testing.T) {
	const table = "| Package | May use |\n| ------- | ------- |\n"
	tests := []struct {
		name string
		page string
	}{
		{name: "no Packages heading", page: "## Words\n\n" + table + "| `log` | nothing |\n"},
		{name: "a table in a later section only", page: "# Title\n\n## Packages\n\nNone yet.\n\n## Words\n\n" + table + "| `log` | nothing |\n"},
		{name: "a table without rows", page: "# Title\n\n## Packages\n\n" + table},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := listIn(tt.page)

			require.Error(t, err, "expected listIn to refuse a page without a list")
		})
	}
}

func TestPackageListWithABadRowIsAnErrorNamingItsPackage(t *testing.T) {
	const head = "## Packages\n\n| Package | In one sentence | May use |\n| ------- | --------------- | ------- |\n"
	tests := []struct {
		name string
		rows string
	}{
		{name: "a second row for a package", rows: "| `log` | Keeps the log. | clock |\n| `log` | Keeps the log. | things |\n"},
		{name: "an empty May use cell", rows: "| `log` | things, more |  |\n"},
		{name: "an empty May use cell padded to its column", rows: "| `log`   | things, more    |         |\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := listIn("# Title\n\n" + head + tt.rows)

			require.ErrorContains(t, err, "log", "expected listIn to refuse the row and name its package")
		})
	}
}

func TestPackageListThatIsMissingIsAnError(t *testing.T) {
	_, err := listAt(t.TempDir() + "/packages.md")

	require.ErrorIs(t, err, fs.ErrNotExist, "expected listAt to fail without its file")
}

func TestPackageSourcesLeaveOutTestsAndWhatGoIgnores(t *testing.T) {
	code := &fstest.MapFile{Data: []byte("package a\n\nimport (\n\t\"os\"\n\tb \"docket/internal/things\"\n)\n")}
	root := fstest.MapFS{
		"internal/log/log.go":        code,
		"internal/log/log_test.go":   code,
		"internal/log/_draft.go":     code,
		"internal/log/.draft.go":     code,
		"internal/log/notes.md":      code,
		"internal/log/testdata/a.go": code,
		"internal/log/_old/a.go":     code,
		"internal/log/.cache/a.go":   code,
		"cmd/docket/main.go":         code,
	}

	got, err := sourcesIn(root)

	require.NoError(t, err, "expected sourcesIn to read the files")
	require.Equal(t, []source{{"internal/log/log.go", []string{"os", "docket/internal/things"}}}, got, "expected sourcesIn to read log.go alone")
}
