package feed_test

import (
	"encoding/json/v2"
	"testing"
	"time"

	"docket/internal/feed"
	"docket/internal/log"
	"docket/internal/log/projection"
	"docket/internal/logjson"
	"docket/internal/logline"
	"docket/internal/richtext"

	"github.com/stretchr/testify/require"
)

func unchanged(l log.Line) (log.Line, error) { return l, nil }

// newFeed returns a Feed and the Set that tells it lines.
func newFeed() (*feed.Feed, *projection.Set) {
	f := feed.New()
	return f, projection.New(unchanged, f.Projection())
}

// posted is the line of the seq that posts an entry with the id, title and text.
func posted(t *testing.T, seq int, id, title, text string) log.Line {
	t.Helper()
	data, err := json.Marshal(logline.FeedPosted{ID: id, Project: "/work/tides", Name: "moon", Title: title, Text: text}, logjson.Writing)
	require.NoError(t, err, "expected the data of the line to encode")
	return log.Line{Seq: seq, At: time.Date(2026, 3, 10, 8, 0, 0, 0, time.UTC), Session: "s1", Action: logline.ActionFeedPosted, Data: data}
}

// entry is the unread entry that a line of posted with the id, title and text gives.
func entry(id, title, text string) feed.Entry {
	return feed.Entry{ID: id, AtMillis: 1773129600000, Session: "s1", Name: "moon", Project: "/work/tides", ProjectName: "tides",
		Title: title, TitleDoc: richtext.PlainText(title), Doc: richtext.Markdown(text)}
}

func TestFeed_Unread_shows_each_of_two_entries_with_one_title_its_own_text(t *testing.T) {
	f, set := newFeed()
	require.NoError(t, set.Apply(posted(t, 1, "f1", "Same", "**one**")), "expected Apply to take f1")
	require.NoError(t, set.Apply(posted(t, 2, "f2", "Same", "two")), "expected Apply to take f2")

	got := f.Unread()

	require.Equal(t, []feed.Entry{entry("f1", "Same", "**one**"), entry("f2", "Same", "two")}, got, "expected the entries of Unread()")
}

func TestFeed_an_entry_with_an_empty_id_is_refused(t *testing.T) {
	_, set := newFeed()

	err := set.Apply(posted(t, 1, "", "Tide", "high"))

	require.Equal(t, &log.RefusalError{Kind: log.Invalid, Text: "entry id is empty"}, err, "expected Apply to refuse the empty id")
}

func TestFeed_an_entry_with_an_id_already_posted_is_refused(t *testing.T) {
	_, set := newFeed()
	require.NoError(t, set.Apply(posted(t, 1, "f1", "Tide", "high")), "expected Apply to take f1")

	err := set.Apply(posted(t, 2, "f1", "Ebb", "low"))

	require.Equal(t, &log.RefusalError{Kind: log.Conflict, Text: "entry f1 already posted"}, err, "expected Apply to refuse the second f1")
}
