package change_test

import (
	"encoding/json/jsontext"
	"testing"
	"time"

	"docket/internal/change"
	"docket/internal/log"
	"docket/internal/log/projection"

	"github.com/stretchr/testify/require"
)

func unchanged(l log.Line) (log.Line, error) { return l, nil }

// newSeen returns a Seen and the Set that tells it lines. A second projection
// takes the kind card.answered, which a Seen only gets as one of every other.
func newSeen() (*change.Seen, *projection.Set) {
	s := change.New()
	cards := projection.Projection{Takes: map[string]projection.Plan{"card.answered": projection.Nothing}}
	return s, projection.New(unchanged, s.Projection(), cards)
}

func apply(t *testing.T, set *projection.Set, lines ...log.Line) {
	t.Helper()
	for _, l := range lines {
		require.NoError(t, set.Apply(l), "expected Apply to take line %d", l.Seq)
	}
}

func line(seq int, action, data string) log.Line {
	return log.Line{Seq: seq, At: time.Date(2026, 3, 10, 8, 0, 0, 0, time.UTC), Session: "s1", Action: action, Data: jsontext.Value(data)}
}

func answered(seq int, card, answer string) log.Line {
	return line(seq, "card.answered", `{"card":"`+card+`","answer":"`+answer+`"}`)
}

// taken is a card.answered line of the card, sent with the change id k1.
func taken(seq int, card string) log.Line {
	return line(seq, "card.answered", `{"card":"`+card+`","change":"k1","format":"change"}`)
}

// kept is the line of taken as a Seen gives it back.
func kept(seq int, card string) log.Line {
	return line(seq, "card.answered", `{"card":"`+card+`"}`)
}

func opened(seq int) log.Line { return line(seq, log.ActionOpened, `{}`) }

// everyField has each field a Reply keeps, and others it does not.
const everyField = `{"card":"c1","cards":["c2","c3"],"batch":"b1","id":"r1","asks":[{"id":"c4","title":"Which port?"}],` +
	`"token":"t1","window":"@1","answer":"8080","project":"/work/tides","change":"k1","format":"change"}`

// onlyReplyFields is everyField cut down to a Reply.
const onlyReplyFields = `{"card":"c1","cards":["c2","c3"],"batch":"b1","id":"r1","asks":[{"id":"c4"}],"token":"t1","window":"@1"}`

func TestSeen_First_knows_a_change_for_its_log_file_and_the_one_after(t *testing.T) {
	cases := []struct {
		name  string
		then  []log.Line
		want  log.Line
		known bool
	}{
		{"known in this log file", nil, kept(1, "c1"), true},
		{"known from the file before", []log.Line{opened(2)}, kept(1, "c1"), true},
		{"gone after two new files", []log.Line{opened(2), opened(3)}, log.Line{}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s, set := newSeen()
			apply(t, set, taken(1, "c1"))
			apply(t, set, c.then...)

			got, ok := s.First("k1")

			require.Equal(t, c.known, ok, "expected whether First knows k1")
			require.Equal(t, c.want, got, "expected the line First gives for k1")
		})
	}
}

func TestSeen_First_gives_the_line_of_this_log_file_over_that_of_the_one_before(t *testing.T) {
	s, set := newSeen()
	apply(t, set, taken(1, "c1"), opened(2), taken(3, "c2"))

	got, ok := s.First("k1")

	require.True(t, ok, "expected First to know k1")
	require.Equal(t, kept(3, "c2"), got, "expected the line of this log file")
}

func TestSeen_Apply_keeps_a_line_with_its_data_cut_down_to_a_reply(t *testing.T) {
	s, set := newSeen()
	apply(t, set, line(1, "card.answered", everyField))

	got, ok := s.First("k1")

	require.True(t, ok, "expected First to know k1")
	require.Equal(t, line(1, "card.answered", onlyReplyFields), got, "expected the line with the fields of a Reply alone")
}

func TestSeen_Apply_does_not_remember_a_line_with_no_change_id(t *testing.T) {
	s, set := newSeen()
	apply(t, set, answered(1, "c1", "8080"))

	_, ok := s.First("")

	require.False(t, ok, "expected no line for the id \"\"")
}

func TestSeen_Apply_refuses_a_line_it_cannot_keep_and_keeps_nothing(t *testing.T) {
	cases := []struct {
		name string
		data string
		text string
	}{
		{"data that is no Reply", `{"card":7,"change":"k1","format":"change"}`, "data of card.answered is not valid"},
		{"a mark of an unknown format", `{"card":"c1","change":"k1","format":"later"}`, `data of card.answered has an unknown format "later"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s, set := newSeen()

			err := set.Apply(line(1, "card.answered", c.data))

			var refusal *log.RefusalError
			require.ErrorAs(t, err, &refusal, "expected Apply to refuse the line")
			require.Equal(t, log.Invalid, refusal.Kind, "expected the line to be Invalid")
			require.ErrorContains(t, err, c.text, "expected the text of the refusal")
			_, ok := s.First("k1")
			require.False(t, ok, "expected nothing kept for k1")
		})
	}
}

func TestSeen_Remember_keeps_a_line_with_its_data_cut_down_to_a_reply(t *testing.T) {
	s := change.New()

	err := s.Remember(line(7, "card.answered", everyField))

	require.NoError(t, err, "expected Remember to take the line")
	got, ok := s.First("k1")
	require.True(t, ok, "expected First to know k1")
	require.Equal(t, line(7, "card.answered", onlyReplyFields), got, "expected the line with the fields of a Reply alone")
}

func TestSeen_Remember_keeps_a_line_as_one_of_the_log_file_before(t *testing.T) {
	s, set := newSeen()
	require.NoError(t, s.Remember(taken(7, "c1")), "expected Remember to take the line")
	apply(t, set, opened(8))

	_, ok := s.First("k1")

	require.False(t, ok, "expected k1 gone after one new log file")
}

func TestState_Remember_refuses_a_line_with_no_change_id(t *testing.T) {
	s := change.New()

	err := s.Remember(answered(7, "c1", "8080"))

	require.Error(t, err, "expected Remember to refuse a line with no change id")
}

func TestSeen_Remember_refuses_a_line_with_no_change_id_as_invalid(t *testing.T) {
	s := change.New()

	err := s.Remember(line(7, "asks.posted", `{}`))

	want := &log.RefusalError{Kind: log.Invalid, Text: "data of asks.posted has no change"}
	require.Equal(t, want, err, "expected the refusal of the line")
}

func TestSeen_Remember_refuses_a_line_it_cannot_keep_and_keeps_nothing(t *testing.T) {
	cases := []struct {
		name string
		data string
		text string
	}{
		{"data that is no Reply", `{"card":7,"change":"k1","format":"change"}`, "data of card.answered is not valid"},
		{"a mark of an unknown format", `{"card":"c1","change":"k1","format":"later"}`, `data of card.answered has an unknown format "later"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := change.New()

			err := s.Remember(line(7, "card.answered", c.data))

			var refusal *log.RefusalError
			require.ErrorAs(t, err, &refusal, "expected Remember to refuse the line")
			require.Equal(t, log.Invalid, refusal.Kind, "expected the line to be Invalid")
			require.ErrorContains(t, err, c.text, "expected the text of the refusal")
			_, ok := s.First("k1")
			require.False(t, ok, "expected nothing kept for k1")
		})
	}
}
