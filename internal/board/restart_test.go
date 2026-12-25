package board_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/board"
	"docket/internal/log"
)

// entryWritten is an entry with its data as the log would hold it.
type entryWritten struct {
	session, action string
	data            map[string]any
}

func entriesWritten(t *testing.T, entries []log.Entry) []entryWritten {
	t.Helper()
	var written []entryWritten
	for _, e := range entries {
		raw, err := json.Marshal(e.Data)
		require.NoError(t, err, "expected the data of %s to encode", e.Action)
		w := entryWritten{session: e.Session, action: e.Action}
		require.NoError(t, json.Unmarshal(raw, &w.data), "expected the data of %s to be an object", e.Action)
		written = append(written, w)
	}
	return written
}

func keys(seq int) log.Line {
	return line(seq, "docket", board.ActionKeys, `{"private":"abc"}`)
}

func turnedOn(seq int, endpoint string) log.Line {
	return line(seq, "p1", board.ActionNotifyOn, `{"host":"docket","endpoint":"`+endpoint+`","p256dh":"p","auth":"a"}`)
}

func deviceData(endpoint string) map[string]any {
	return map[string]any{"host": "docket", "endpoint": endpoint, "p256dh": "p", "auth": "a"}
}

func TestState_NewFileLines(t *testing.T) {
	t.Parallel()
	key := entryWritten{action: board.ActionKeys, data: map[string]any{"private": "abc"}}
	cases := []struct {
		name  string
		lines []log.Line
		want  []entryWritten
	}{
		{"nothing about notifications", nil, nil},
		{"the signing key and each device still on, in order, with no change id",
			[]log.Line{keys(1), changed(turnedOn(2, "https://push.example/a"), "k1"), turnedOn(3, "https://push.example/b"),
				turnedOn(4, "https://push.example/c"),
				changed(line(5, "p1", board.ActionNotifyOff, `{"endpoint":"https://push.example/b"}`), "k2")},
			[]entryWritten{key,
				{action: board.ActionNotifyOn, data: deviceData("https://push.example/a")},
				{action: board.ActionNotifyOn, data: deviceData("https://push.example/c")}}},
		{"a key and a forgotten device",
			[]log.Line{keys(1), turnedOn(2, "https://push.example/a"),
				line(3, "docket", board.ActionForgotten, `{"endpoint":"https://push.example/a"}`)},
			[]entryWritten{key}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t, c.lines...)

			got := s.NewFileLines()

			require.Equal(t, c.want, entriesWritten(t, got), "expected the lines of the new file")
		})
	}
}

func TestRestart_applies_the_named_rows_remembers_the_repeats_and_applies_the_lines(t *testing.T) {
	t.Parallel()
	older := func(l log.Line) log.Row { return log.Row{File: olderName, Line: l} }
	repeat := changed(reportFiled(4, "r1"), "k1")

	s, err := board.Restart(
		[]log.Row{older(asked(1, "s1", "c1")), older(answered(2, "c1", "8080")), older(sent(3, "s1", "b1"))},
		[]log.Row{older(repeat)},
		[]log.Line{startedAt41(lastIDs), asked(42, "s1", "c13")})

	require.NoError(t, err, "expected Restart to build the state")
	batch, ok := s.NextBatch("s1")
	require.True(t, ok, "expected the batch not picked up")
	require.Equal(t, board.Batch{ID: "b1", Text: "c1: a\n"}, batch, "expected the answer of the named rows")
	marked, ok := s.Marked("k1")
	require.True(t, ok, "expected the repeat remembered")
	require.Equal(t, repeat, marked, "expected the line of the repeat")
	_, held := s.Report("r1")
	require.False(t, held, "expected the repeat not applied")
	require.Equal(t, 42, s.Seq(), "expected the seq of the last line")
	require.Equal(t, []string{"c14"}, s.NextCardIDs(1), "expected the ids to go on from the lines")
}

func TestRestart_fails_naming_what_is_refused(t *testing.T) {
	t.Parallel()
	older := func(l log.Line) []log.Row { return []log.Row{{File: olderName, Line: l}} }
	cases := []struct {
		name    string
		apply   []log.Row
		repeats []log.Row
		lines   []log.Line
		file    string
		seq     string
	}{
		{"a row to apply", older(answered(8, "c1", "8080")), nil, nil, olderName, "seq 8"},
		{"a row of repeats with no change id", nil, older(reportFiled(9, "r1")), nil, olderName, "seq 9"},
		{"a line", nil, nil, []log.Line{startedAt41(""), answered(42, "c1", "8080")}, "", "seq 42"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := board.Restart(c.apply, c.repeats, c.lines)

			require.ErrorContains(t, err, c.file, "expected the error to name the file")
			require.ErrorContains(t, err, c.seq, "expected the error to name the seq")
		})
	}
}

func TestState_IsEmpty(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		lines []log.Line
		want  bool
	}{
		{"no card", nil, true},
		{"an open card", []log.Line{asked(1, "s1", "c1")}, false},
		{"a parked card", []log.Line{asked(1, "s1", "c1"), later(2, "c1")}, false},
		{"an answered card not sent", []log.Line{asked(1, "s1", "c1"), answered(2, "c1", "8080")}, false},
		{"a sent card not picked up", []log.Line{asked(1, "s1", "c1"), answered(2, "c1", "8080"), sent(3, "s1", "b1")}, true},
		{"a withdrawn card", []log.Line{asked(1, "s1", "c1"), withdrawn(2, "s1", `["c1"]`)}, true},
		{"one card withdrawn and one open", []log.Line{asked(1, "s1", "c1", "c2"), withdrawn(2, "s1", `["c1"]`)}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t, c.lines...)

			got := s.IsEmpty()

			require.Equal(t, c.want, got, "expected IsEmpty")
		})
	}
}
