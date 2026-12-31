package log_test

import (
	"encoding/json/jsontext"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/logline"
)

// storedLine is the text of a line with the members given ahead of its own.
func storedLine(members, data string) string {
	return `{` + members + `"seq":1,"at":"2026-12-17T10:00:00Z","session":"p1","action":"card.answered","data":` + data + `}` + "\n"
}

func readAs(session, data string) log.Line {
	return log.Line{Seq: 1, At: time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC), Session: session, Action: "card.answered", Data: jsontext.Value(data)}
}

func TestReadLine_turns_an_older_line_and_keeps_its_data_as_it_stands(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, members, data, want string
	}{
		{"a line that says version 1", `"v":1,`, `{"format":"change","change":"k1"}`, `{"change":"k1"}`},
		{"nothing to turn", "", `{"card":"c1", "n":1.50}`, `{"card":"c1", "n":1.50}`},
		{"the last of a name that stands twice", "", `{"card":"c1","answer":"8080","answer":"9090"}`, `{"card":"c1","answer":"9090"}`},
		{"the last of a name twice deep inside, a number kept", "",
			`{"model":[{"tab":"a","n":9007199254740993,"tab":"b"}]}`, `{"model":[{"n":9007199254740993,"tab":"b"}]}`},
		{"U+FFFD for a byte that is not UTF-8", "", "{\"answer\":\"80\xff\"}", "{\"answer\":\"80\ufffd\"}"},
		{"U+FFFD for half a character", "", `{"answer":"yes \ud83d"}`, "{\"answer\":\"yes \ufffd\"}"},
		{"a format dropped", "", `{"format":"change","change":"k1"}`, `{"change":"k1"}`},
		{"data of null", "", `null`, `null`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			line, stood, err := log.ReadLine([]byte(storedLine(tt.members, tt.data)), logline.Turn)

			require.NoError(t, err, "expected the line to be read")
			require.Equal(t, readAs("p1", tt.want), line, "expected the line of version 2")
			require.Equal(t, jsontext.Value(tt.data), stood, "expected the data as it stands")
		})
	}
}

func TestReadLine_takes_a_byte_that_is_not_UTF_8_in_the_session_of_an_older_line(t *testing.T) {
	t.Parallel()
	text := `{"seq":1,"at":"2026-12-17T10:00:00Z","session":"p` + "\xff" + `","action":"card.answered","data":{}}`

	line, _, err := log.ReadLine([]byte(text), logline.Turn)

	require.NoError(t, err, "expected the line to be read")
	require.Equal(t, readAs("p\ufffd", `{}`), line, "expected U+FFFD in the session")
}

func TestReadLine_reads_a_line_of_version_2_as_it_is(t *testing.T) {
	t.Parallel()

	line, stood, err := log.ReadLine([]byte(storedLine(`"v":2,`, `{"card":"c1","later":[]}`)), logline.Turn)

	require.NoError(t, err, "expected the line to be read")
	require.Equal(t, readAs("p1", `{"card":"c1","later":[]}`), line, "expected the line")
	require.Equal(t, jsontext.Value(`{"card":"c1","later":[]}`), stood, "expected the data as it stands")
}

func TestReadLine_refuses_a_line_it_does_not_take(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, text, want string
	}{
		{"version 0", storedLine(`"v":0,`, `{}`), "unknown version 0"},
		{"version 3", storedLine(`"v":3,`, `{}`), "unknown version 3"},
		{"a version that is a text", storedLine(`"v":"2",`, `{}`), `unknown version "2"`},
		{"a version of null", storedLine(`"v":null,`, `{}`), "unknown version null"},
		{"a format on version 2", storedLine(`"v":2,`, `{"format":"change"}`), "data of card.answered has a format"},
		{"a name twice on version 2", storedLine(`"v":2,`, `{"card":"c1","card":"c1"}`), "duplicate object member name"},
		{"a name of the line twice on version 2", storedLine(`"v":2,"session":"p1",`, `{}`), "duplicate object member name"},
		{"a byte that is not UTF-8 on version 2", storedLine(`"v":2,`, "{\"card\":\"\xff\"}"), "invalid UTF-8"},
		{"half a character on version 2", storedLine(`"v":2,`, `{"card":"\ud83d"}`), "invalid"},
		{"a format an older line cannot have", storedLine(``, `{"format":"nope"}`), `unknown format "nope"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, _, err := log.ReadLine([]byte(tt.text), logline.Turn)

			require.ErrorContains(t, err, tt.want, "expected the line refused")
		})
	}
}

func TestClean_refuses_what_is_not_one_JSON_value(t *testing.T) {
	t.Parallel()
	for _, value := range []string{`{"a":1} x`, `{"a":1}{}`, `{"a":"` + "\xff" + `"}]`} {
		t.Run(value, func(t *testing.T) {
			t.Parallel()

			_, err := log.Clean(jsontext.Value(value))

			require.Error(t, err, "expected it refused")
		})
	}
}
