// What docket reads of a log it wrote with encoding/json: the values of its
// lines and the state they give. The files of testdata/v1-read were taken with
// that reading, from the lines of testdata/v1-bytes, and never change.

package things_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/logjson"
	"docket/internal/logline"
	"docket/internal/things"
)

func TestState_reads_each_line_v1_wrote_to_the_values_and_state_v1_read(t *testing.T) {
	t.Parallel()
	for _, path := range []string{"testdata/v1-bytes/two-days.txt", "testdata/v1-bytes/types.txt",
		"testdata/v1-bytes/raw.txt", "../server/testdata/v1-bytes/file-opened.txt"} {
		name := filepath.Base(path)
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			want, err := os.ReadFile(filepath.Join("testdata/v1-read", name))
			require.NoError(t, err, "setup: read what v1 read")

			got := valuesRead(t, path)

			require.Equal(t, string(want), got, "expected the values of each line and state file as v1 read them")
		})
	}
}

// valuesRead reads each log line of the file, which holds other rows too, and
// applies it to a board. It returns the values of each line, why the board
// refused one, and the values of each state file at the end.
func valuesRead(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	require.NoError(t, err, "setup: read the lines v1 wrote")
	board := things.New()
	var out strings.Builder
	for text := range strings.Lines(string(raw)) {
		if !strings.HasPrefix(text, `{"seq"`) {
			continue
		}
		l, err := log.ReadLine([]byte(text))
		require.NoError(t, err, "expected the line %s to be read", text)
		fmt.Fprintf(&out, "%d %s %q %s %s\n", l.Seq, l.At.Format(time.RFC3339Nano), l.Session, l.Action, values(t, l.Data, l.Action))
		if err := board.Apply(l); err != nil {
			fmt.Fprintf(&out, "  refused: %v\n", err)
		}
	}
	files := texts(t, board)
	for _, name := range slices.Sorted(maps.Keys(files)) {
		fmt.Fprintf(&out, "%s.json %s\n", name, values(t, files[name], ""))
	}
	return out.String()
}

// values is the JSON value with its names sorted and left out where they say
// nothing: a format, a null, and a list or a map with nothing in it. The cards of
// a session.removed line stay, as none and an empty list differ there.
func values(t *testing.T, text []byte, action string) string {
	t.Helper()
	var read any
	require.NoError(t, json.Unmarshal(text, &read, logjson.Reading), "expected %s to decode", text)
	kept := ""
	if action == logline.ActionRemoved {
		kept = "cards"
	}
	out, err := json.Marshal(plainValue(read, kept), json.Deterministic(true), jsontext.AllowInvalidUTF8(true))
	require.NoError(t, err, "expected the values of %s to encode", text)
	return string(out)
}

// plainValue returns v without what says nothing, but the member of the name kept.
func plainValue(v any, kept string) any {
	switch v := v.(type) {
	case map[string]any:
		delete(v, "format")
		for name, of := range v {
			v[name] = plainValue(of, kept)
			if name != kept && isEmpty(v[name]) {
				delete(v, name)
			}
		}
	case []any:
		for i := range v {
			v[i] = plainValue(v[i], kept)
		}
	}
	return v
}

func isEmpty(v any) bool {
	switch v := v.(type) {
	case map[string]any:
		return len(v) == 0
	case []any:
		return len(v) == 0
	}
	return v == nil
}
