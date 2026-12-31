package richtext_test

import (
	"encoding/json/v2"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/richtext"
)

// pathCase is one text and the paths of the file links in it.
type pathCase struct {
	Name    string   `json:"name"`
	Project string   `json:"project"`
	Text    string   `json:"text"`
	Paths   []string `json:"paths"`
}

// sharedPathCases is the table the page's test reads too: the JSON between the
// triple quotes of its Elm module, which Elm takes as written only while it
// holds no backslash. No paths is nil.
func sharedPathCases(t *testing.T) []pathCase {
	t.Helper()
	raw, err := os.ReadFile("../../web/tests/Kit/PathCases.elm")
	require.NoError(t, err, "expected the shared cases to be read")
	parts := strings.Split(string(raw), `"""`)
	require.Len(t, parts, 3, "expected one triple-quoted text in the module")
	require.NotContains(t, parts[1], `\`, "expected no backslash in the table, which Elm would read as an escape")
	var cases []pathCase
	require.NoError(t, json.Unmarshal([]byte(parts[1]), &cases), "expected the table to be JSON")
	require.NotEmpty(t, cases, "expected cases in the table")
	for i := range cases {
		cases[i].Paths = append([]string(nil), cases[i].Paths...)
	}
	return cases
}

func TestPaths_gives_the_paths_of_the_links_the_page_makes(t *testing.T) {
	for _, tt := range sharedPathCases(t) {
		t.Run(tt.Name, func(t *testing.T) {
			got := richtext.Paths(tt.Project, tt.Text)

			require.Equal(t, tt.Paths, got, "expected the paths of %q in the project %q", tt.Text, tt.Project)
		})
	}
}
