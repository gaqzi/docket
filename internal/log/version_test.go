package log_test

import (
	"encoding/json/jsontext"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
)

// storedLine is the text of a line with the members given ahead of its own.
func storedLine(members, data string) string {
	return `{` + members + `"seq":1,"at":"2026-12-17T10:00:00Z","session":"p1","action":"card.answered","data":` + data + `}` + "\n"
}

func readAs(data string) log.Line {
	return log.Line{Seq: 1, At: time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC), Session: "p1", Action: "card.answered", Data: jsontext.Value(data)}
}

func TestReadLine_reads_a_line_with_its_data_as_it_stands(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, members, data string
	}{
		{"an older line, its format left in", "", `{"format":"change", "change":"k1","n":1.50}`},
		{"one that says version 1", `"v":1,`, `{"format":"change","change":"k1"}`},
		{"one of version 2", `"v":2,`, `{"card":"c1","later":[]}`},
		{"one of version 3", `"v":3,`, `{"card":"c1","later":[]}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			line, err := log.ReadLine([]byte(storedLine(tt.members, tt.data)))

			require.NoError(t, err, "expected the line to be read")
			require.Equal(t, readAs(tt.data), line, "expected the line")
		})
	}
}

func TestReadLine_refuses_a_line_it_does_not_take(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, text, want string
	}{
		{"version 0", storedLine(`"v":0,`, `{}`), "unknown version 0"},
		{"version 4", storedLine(`"v":4,`, `{}`), "unknown version 4"},
		{"a version that is a text", storedLine(`"v":"2",`, `{}`), `unknown version "2"`},
		{"a version of null", storedLine(`"v":null,`, `{}`), "unknown version null"},
		{"a format on version 2", storedLine(`"v":2,`, `{"format":"change"}`), "data of card.answered has a format"},
		{"a format on version 3", storedLine(`"v":3,`, `{"format":"change"}`), "data of card.answered has a format"},
		{"a name twice on an older line", storedLine(``, `{"card":"c1","card":"c1"}`), "duplicate object member name"},
		{"a name twice on version 2", storedLine(`"v":2,`, `{"card":"c1","card":"c1"}`), "duplicate object member name"},
		{"a name of the line twice", storedLine(`"session":"p1",`, `{}`), "duplicate object member name"},
		{"a byte that is not UTF-8 on an older line", storedLine(``, "{\"card\":\"\xff\"}"), "invalid UTF-8"},
		{"a byte that is not UTF-8 on version 2", storedLine(`"v":2,`, "{\"card\":\"\xff\"}"), "invalid UTF-8"},
		{"half a character", storedLine(``, `{"card":"\ud83d"}`), "invalid"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := log.ReadLine([]byte(tt.text))

			require.ErrorContains(t, err, tt.want, "expected the line refused")
		})
	}
}
