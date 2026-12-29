package project_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"testing"

	"docket/internal/project"

	"github.com/stretchr/testify/require"
)

// madeFolders makes, in a folder of its own that it returns, the folders "api",
// "api/sub", "Web", "docs", ".hidden" and "..dots", the file "notes", and the
// links "to-folder", "to-file" and "to-nothing".
func madeFolders(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, dir := range []string{"api", "api/sub", "Web", "docs", ".hidden", "..dots"} {
		require.NoError(t, os.Mkdir(filepath.Join(root, dir), 0o700), "expected to make the folder")
	}
	require.NoError(t, os.WriteFile(filepath.Join(root, "notes"), nil, 0o600), "expected to make the file")
	for link, to := range map[string]string{"to-folder": "api", "to-file": "notes", "to-nothing": "gone"} {
		require.NoError(t, os.Symlink(filepath.Join(root, to), filepath.Join(root, link)), "expected to make the link")
	}
	return root
}

func TestIsFolder(t *testing.T) {
	root := madeFolders(t)
	t.Chdir(root)
	for name, tc := range map[string]struct {
		path string
		want bool
	}{
		"accepts a folder":                      {path: root + "/api", want: true},
		"accepts a hidden folder":               {path: root + "/.hidden", want: true},
		"accepts a link to a folder":            {path: root + "/to-folder", want: true},
		"refuses nothing given":                 {path: "", want: false},
		"refuses the current folder as a dot":   {path: ".", want: false},
		"refuses a relative folder that exists": {path: "api", want: false},
		"refuses a trailing slash":              {path: root + "/api/", want: false},
		"refuses a way back up":                 {path: root + "/api/../api", want: false},
		"refuses a doubled slash":               {path: root + "//api", want: false},
		"refuses a dot part":                    {path: root + "/./api", want: false},
		"refuses what is missing":               {path: root + "/gone", want: false},
		"refuses what is missing and unclean":   {path: root + "/gone/", want: false},
		"refuses a file":                        {path: root + "/notes", want: false},
		"refuses a link to a file":              {path: root + "/to-file", want: false},
		"refuses a link to nothing":             {path: root + "/to-nothing", want: false},
	} {
		t.Run(name, func(t *testing.T) {
			got := project.IsFolder(tc.path)

			require.Equal(t, tc.want, got, "expected the answer of IsFolder()")
		})
	}
}

func TestKnown(t *testing.T) {
	root := madeFolders(t)
	t.Chdir(root)
	api, web, docs := root+"/api", root+"/Web", root+"/docs"
	gone, notes, unclean := root+"/gone", root+"/notes", root+"/api/"
	for name, tc := range map[string]struct {
		ofSessions, ofUnits []string
		trusted             map[string]bool
		want                []string
	}{
		"lists the sessions' first, then the units', in order with repeats": {
			ofSessions: []string{web, api, web}, ofUnits: []string{docs, api, docs}, trusted: map[string]bool{api: true, docs: true},
			want: []string{web, api, web, docs, api, docs}},
		"needs no trust for a session's":       {ofSessions: []string{api}, ofUnits: nil, trusted: nil, want: []string{api}},
		"takes a session's marked not trusted": {ofSessions: []string{api}, ofUnits: nil, trusted: map[string]bool{api: false}, want: []string{api}},
		"leaves out a unit's not trusted":      {ofSessions: nil, ofUnits: []string{api, web}, trusted: map[string]bool{web: true}, want: []string{web}},
		"leaves out a unit's marked not trusted": {
			ofSessions: nil, ofUnits: []string{api, web}, trusted: map[string]bool{api: false, web: true}, want: []string{web}},
		"leaves out a session's that is no folder": {
			ofSessions: []string{gone, notes, unclean, "api", "", docs}, ofUnits: nil, trusted: nil, want: []string{docs}},
		"leaves out a trusted unit's that is no folder": {
			ofSessions: nil, ofUnits: []string{gone, notes, unclean, "api", "", docs},
			trusted: map[string]bool{gone: true, notes: true, unclean: true, "api": true, "": true, docs: true}, want: []string{docs}},
		"leaves out a unit's both untrusted and no folder": {ofSessions: nil, ofUnits: []string{gone}, trusted: nil, want: nil},
		"is nil for nothing": {ofSessions: nil, ofUnits: nil, trusted: nil, want: nil},
		"is nil when all are left out": {
			ofSessions: []string{gone}, ofUnits: []string{api}, trusted: map[string]bool{}, want: nil},
	} {
		t.Run(name, func(t *testing.T) {
			got := project.Known(tc.ofSessions, tc.ofUnits, tc.trusted)

			require.Equal(t, tc.want, got, "expected the projects of Known()")
		})
	}
}

func TestTrusts(t *testing.T) {
	for name, tc := range map[string]struct {
		project, record string
		want            bool
	}{
		"takes a record under the project":           {project: "/ws/api", record: "/ws/api/r.json", want: true},
		"takes a record deeper under it":             {project: "/ws/api", record: "/ws/api/a/b/r.json", want: true},
		"takes the project itself":                   {project: "/ws/api", record: "/ws/api", want: true},
		"takes a name under it that begins as ..":    {project: "/ws/api", record: "/ws/api/..x/r.json", want: true},
		"refuses the parent":                         {project: "/ws/api", record: "/ws", want: false},
		"refuses a record in the parent":             {project: "/ws/api", record: "/ws/r.json", want: false},
		"refuses a sibling whose name begins alike":  {project: "/ws/api", record: "/ws/api-old/r.json", want: false},
		"refuses a record far outside":               {project: "/ws/api", record: "/other/r.json", want: false},
		"refuses a relative project and record":      {project: "ws/api", record: "ws/api/r.json", want: false},
		"refuses a blank project":                    {project: "", record: "r.json", want: false},
		"refuses a relative record":                  {project: "/ws/api", record: "ws/api/r.json", want: false},
		"refuses a relative project of its record":   {project: "ws/api", record: "/ws/api/r.json", want: false},
		"refuses a record that leads back out":       {project: "/ws/api", record: "/ws/api/../web/r.json", want: false},
		"refuses under a project that leads away":    {project: "/ws/api/../web", record: "/ws/api/r.json", want: false},
		"takes under a project with a slash at end":  {project: "/ws/api/", record: "/ws/api/r.json", want: true},
		"takes under an unclean project, as cleaned": {project: "/ws/web/../api", record: "/ws/api/r.json", want: true},
		"takes an unclean record that stays under":   {project: "/ws/api", record: "/ws//api/./r.json", want: true},
	} {
		t.Run(name, func(t *testing.T) {
			got := project.Trusts(tc.project, tc.record)

			require.Equal(t, tc.want, got, "expected the answer of Trusts()")
		})
	}
}

func TestRemembered_gives_once_each_folder_that_holds_a_record_of_a_unit_logged_for_it(t *testing.T) {
	units := [][2]string{{"/ws/api", "tide"}, {"/ws/api", "reef"}, {"/ws/api", "kelp"}, {"/ws/web", "tide"}, {"/ws/docs", "moon"}}
	records := map[[2]string]bool{{"/ws/api", "reef"}: true, {"/ws/api", "kelp"}: true, {"/ws/docs", "moon"}: true}
	var asked [][2]string
	hasRecord := func(dir, unit string) bool {
		asked = append(asked, [2]string{dir, unit})
		return records[[2]string{dir, unit}]
	}

	got := project.Remembered(slices.Values(units), hasRecord)

	require.Equal(t, map[string]bool{"/ws/api": true, "/ws/docs": true}, got, "expected the folders of Remembered()")
	require.ElementsMatch(t, units, asked, "expected Remembered() to ask hasRecord of every unit")
}

func TestStartable_lists_the_folders_directly_in_the_workspace_that_are_not_hidden_sorted(t *testing.T) {
	root := madeFolders(t)

	got, err := project.Startable(root)

	require.NoError(t, err, "expected Startable to list the workspace")
	require.Equal(t, []string{"Web", "api", "docs"}, got, "expected no hidden folder, file or link")
}

func TestStartable_is_empty_and_not_nil_with_nothing_to_list(t *testing.T) {
	root := madeFolders(t)
	// A blank workspace is not the current folder, though that has folders.
	t.Chdir(root)
	for name, tc := range map[string]struct{ workspace string }{
		"of a blank workspace":        {workspace: ""},
		"of a folder without folders": {workspace: root + "/docs"},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := project.Startable(tc.workspace)

			require.NoError(t, err, "expected Startable to succeed")
			require.Equal(t, []string{}, got, "expected no projects")
		})
	}
}

func TestStartable_says_which_workspace_it_cannot_list(t *testing.T) {
	root := madeFolders(t)
	for name, tc := range map[string]struct {
		workspace, names string
		cause            error
	}{
		"that is missing": {
			workspace: root + "/gone", cause: fs.ErrNotExist,
			names: "cannot list the projects in " + root + "/gone: "},
		"that is a file": {
			workspace: root + "/notes", cause: syscall.ENOTDIR,
			names: "cannot list the projects in " + root + "/notes: "},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := project.Startable(tc.workspace)

			require.ErrorIs(t, err, tc.cause, "expected Startable to wrap the cause")
			require.ErrorContains(t, err, tc.names, "expected the error of Startable to name the workspace")
			require.Nil(t, got, "expected no projects")
		})
	}
}

func TestCanStart(t *testing.T) {
	names := []string{"api", "web"}
	for name, tc := range map[string]struct {
		project, workspace string
		names              []string
		want               bool
	}{
		"allows a name in the workspace":            {project: "/ws/api", workspace: "/ws", names: names, want: true},
		"allows another of the names":               {project: "/ws/web", workspace: "/ws", names: names, want: true},
		"allows it in an unclean workspace":         {project: "/ws/api", workspace: "/ws/", names: names, want: true},
		"refuses a folder that is not a name":       {project: "/ws/docs", workspace: "/ws", names: names, want: false},
		"refuses with no names":                     {project: "/ws/api", workspace: "/ws", names: nil, want: false},
		"refuses the name outside the workspace":    {project: "/other/api", workspace: "/ws", names: names, want: false},
		"refuses a sibling workspace begun alike":   {project: "/ws-old/api", workspace: "/ws", names: names, want: false},
		"refuses the name nested deeper":            {project: "/ws/docs/api", workspace: "/ws", names: names, want: false},
		"refuses a deeper one that is no name":      {project: "/ws/api/sub", workspace: "/ws", names: names, want: false},
		"refuses a name that holds a slash":         {project: "/ws/api/sub", workspace: "/ws", names: []string{"api/sub"}, want: false},
		"refuses the workspace":                     {project: "/ws", workspace: "/ws", names: []string{"ws"}, want: false},
		"refuses the parent of the workspace":       {project: "/ws/..", workspace: "/ws", names: []string{".."}, want: false},
		"refuses a trailing slash":                  {project: "/ws/api/", workspace: "/ws", names: names, want: false},
		"refuses a way back up":                     {project: "/ws/web/../api", workspace: "/ws", names: names, want: false},
		"refuses a doubled slash":                   {project: "/ws//api", workspace: "/ws", names: names, want: false},
		"refuses a relative project":                {project: "api", workspace: "/ws", names: names, want: false},
		"refuses a full path with no workspace":     {project: "/ws/api", workspace: "", names: names, want: false},
		"refuses with no workspace and no names":    {project: "api", workspace: "", names: []string{}, want: false},
		"allows a bare name with a blank workspace": {project: "api", workspace: "", names: names, want: true},
	} {
		t.Run(name, func(t *testing.T) {
			got := project.CanStart(tc.project, tc.workspace, tc.names)

			require.Equal(t, tc.want, got, "expected the answer of CanStart()")
		})
	}
}

func TestCanStart_of_the_names_Startable_gives(t *testing.T) {
	root := madeFolders(t)
	t.Chdir(root)
	for name, tc := range map[string]struct {
		project, workspace string
		want               bool
	}{
		"allows a folder of the workspace":   {project: root + "/api", workspace: root, want: true},
		"refuses a hidden folder":            {project: root + "/.hidden", workspace: root, want: false},
		"refuses a folder begun with ..":     {project: root + "/..dots", workspace: root, want: false},
		"refuses a link to a folder":         {project: root + "/to-folder", workspace: root, want: false},
		"refuses a file":                     {project: root + "/notes", workspace: root, want: false},
		"refuses a folder of no workspace":   {project: "api", workspace: "", want: false},
		"refuses a folder nested in another": {project: root + "/api/sub", workspace: root, want: false},
	} {
		t.Run(name, func(t *testing.T) {
			names, err := project.Startable(tc.workspace)
			require.NoError(t, err, "expected Startable to list the workspace")

			got := project.CanStart(tc.project, tc.workspace, names)

			require.Equal(t, tc.want, got, "expected the answer of CanStart()")
		})
	}
}

func TestShown(t *testing.T) {
	for name, tc := range map[string]struct{ folder, home, want string }{
		"shows home as a tilde":                    {folder: "/home/ann", home: "/home/ann", want: "~/"},
		"shows what is under home from the tilde":  {folder: "/home/ann/code/api", home: "/home/ann", want: "~/code/api/"},
		"cleans a home with a slash at the end":    {folder: "/home/ann/code", home: "/home/ann/", want: "~/code/"},
		"cleans a home that leads back":            {folder: "/home/ann/code", home: "/home/bob/..//ann", want: "~/code/"},
		"keeps a sibling of home begun alike":      {folder: "/home/anna/code", home: "/home/ann", want: "/home/anna/code/"},
		"keeps what is above home":                 {folder: "/home", home: "/home/ann", want: "/home/"},
		"keeps a folder with home further in":      {folder: "/mnt/home/ann/code", home: "/home/ann", want: "/mnt/home/ann/code/"},
		"keeps the folder with no home":            {folder: "/home/ann", home: "", want: "/home/ann/"},
		"keeps a dotted relative one with no home": {folder: "./code", home: "", want: "./code/"},
		"keeps the folder with the root as home":   {folder: "/srv", home: "/", want: "/srv/"},
	} {
		t.Run(name, func(t *testing.T) {
			got := project.Shown(tc.folder, tc.home)

			require.Equal(t, tc.want, got, "expected the text of Shown()")
		})
	}
}

func TestShownWorkspace(t *testing.T) {
	for name, tc := range map[string]struct{ workspace, home, want string }{
		"shows home as a tilde":                   {workspace: "/home/ann", home: "/home/ann", want: "~"},
		"shows what is under home from the tilde": {workspace: "/home/ann/code", home: "/home/ann", want: "~/code"},
		"keeps one outside home":                  {workspace: "/srv/work", home: "/home/ann", want: "/srv/work"},
		"keeps one with no home":                  {workspace: "/srv/work", home: "", want: "/srv/work"},
		"takes off only the slash it added":       {workspace: "/srv/work/", home: "/home/ann", want: "/srv/work/"},
		"is blank for no workspace":               {workspace: "", home: "/home/ann", want: ""},
		"is blank for no workspace and no home":   {workspace: "", home: "", want: ""},
	} {
		t.Run(name, func(t *testing.T) {
			got := project.ShownWorkspace(tc.workspace, tc.home)

			require.Equal(t, tc.want, got, "expected the text of ShownWorkspace()")
		})
	}
}
