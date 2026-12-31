package feed_test

import (
	"encoding/json/v2"
	"slices"
	"strings"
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

const (
	session     = "5f0c9a31-aaaa-4bbb-8ccc-000000000001"
	noRex       = "rex could not open the tab: no server running"
	cannotAsk   = "rex could not ask for the hand-off: no server running"
	cannotClose = "rex could not close the tab: no server running"
)

var fonts = feed.Known{Name: "Fix fonts", Project: "/w/shop", HandOffPath: "/state/docket/handovers/S1.md"}

// noted is the line that puts an entry about the session of fonts on an empty feed.
func noted(event, title, text string) log.Entry {
	return log.Entry{Session: session, Action: logline.ActionFeedNoted, Data: logline.FeedNoted{
		Event: event, ID: "f1", Project: "/w/shop", Name: "Fix fonts", Title: title, Text: text}}
}

func TestFeed_After_notes_each_line_that_needs_the_owner(t *testing.T) {
	const openTitle = "The tab of Fix fonts is still open"
	const openText = "The session is done, but docket could not close its tab:\n\n" + cannotClose +
		"\n\nPress \"Close tab\" on its line on the Work tab, or close the tab yourself."
	tests := []struct {
		name   string
		action string
		data   any
		want   []log.Entry
	}{
		{"a failed restart", logline.ActionRestartFailed, logline.RestartFailed{Error: noRex},
			[]log.Entry{noted("restart-failed", "Fix fonts was not restarted",
				"Docket could not start the session that was to go on from its hand-off:\n\n"+noRex+
					"\n\nThe rest of its task is in /state/docket/handovers/S1.md. To go on with it, start a session in /w/shop and tell it to read that file.")}},
		{"a hand-off docket could not ask for", logline.ActionHandOffAskFailed, logline.AskFailed{Error: cannotAsk},
			[]log.Entry{noted("landing-stuck", "Fix fonts is stuck in its landing",
				"It wrote no hand-off within 10 minutes, and docket could not ask it for one:\n\n"+cannotAsk+
					"\n\nGo to its tab and tell it to finish its landing, or remove it on the Work tab.")}},
		{"a tab docket could not close", logline.ActionCloseFailed, logline.CloseFailed{Error: cannotClose},
			[]log.Entry{noted("tab-open", openTitle, openText)}},
		{"a replaced session whose tab is still open", logline.ActionReplaced, logline.Replaced{TabLabel: "shy-fox-1a2b", CloseError: cannotClose},
			[]log.Entry{noted("tab-open", openTitle, openText)}},
		{"a replaced session whose tab is closed", logline.ActionReplaced, logline.Replaced{TabLabel: "shy-fox-1a2b"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := feed.New().After(session, tt.action, tt.data, fonts)

			require.Equal(t, tt.want, got, "expected the lines that follow %s", tt.action)
		})
	}
}

// notedData is the data of the one line that follows, which is to be a
// feed.noted line.
func notedData(t *testing.T, got []log.Entry) logline.FeedNoted {
	t.Helper()
	require.Len(t, got, 1, "expected one line to follow")
	data, ok := got[0].Data.(logline.FeedNoted)
	require.True(t, ok, "expected the data of a feed.noted line, got %T", got[0].Data)
	return data
}

func TestFeed_After_calls_the_session_by_its_name_cut_to_100_characters_else_by_its_id(t *testing.T) {
	tests := []struct {
		name                         string
		given, stored, calledInTitle string
	}{
		{"with no name", "", "", "5f0c9a31"},
		{"with a name of 100 characters", strings.Repeat("é", 100), strings.Repeat("é", 100), strings.Repeat("é", 100)},
		{"with a name of 101 characters", strings.Repeat("é", 101), strings.Repeat("é", 100) + "…", strings.Repeat("é", 100) + "…"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := feed.New().After(session, logline.ActionRestartFailed, logline.RestartFailed{Error: noRex}, feed.Known{Name: tt.given})

			data := notedData(t, got)
			require.Equal(t, []string{tt.stored, tt.calledInTitle + " was not restarted"}, []string{data.Name, data.Title}, "expected the name and the title")
		})
	}
}

func TestFeed_After_cuts_a_reason_to_2000_characters(t *testing.T) {
	tests := []struct {
		name, reason, want string
	}{
		{"of 2000 characters", strings.Repeat("é", 2000), strings.Repeat("é", 2000)},
		{"of 2001 characters", strings.Repeat("é", 2001), strings.Repeat("é", 2000) + "…"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := feed.New().After(session, logline.ActionCloseFailed, logline.CloseFailed{Error: tt.reason}, fonts)

			require.Equal(t, "The session is done, but docket could not close its tab:\n\n"+tt.want+
				"\n\nPress \"Close tab\" on its line on the Work tab, or close the tab yourself.", notedData(t, got).Text, "expected the text")
		})
	}
}

func TestFeed_After_notes_an_end_that_stops_a_landing_and_no_other(t *testing.T) {
	tests := []struct {
		name    string
		landing bool
		want    []log.Entry
	}{
		{"with no landing to stop", false, nil},
		{"with a landing to stop", true, []log.Entry{noted("landing-cut-short", "Fix fonts ended before its landing was finished",
			"It was landing when it ended, and it left no finished hand-off. Work you approved may not be on main, and what was left of its task is not written down. To look, run claude --resume "+session+" in /w/shop.")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			known := fonts
			known.Landing = tt.landing

			got := feed.New().After(session, logline.ActionEnded, struct{}{}, known)

			require.Equal(t, tt.want, got, "expected the lines that follow the end")
		})
	}
}

func TestFeed_After_notes_a_device_that_was_on_and_is_gone(t *testing.T) {
	gone := func(host string) []log.Entry {
		return []log.Entry{{Action: logline.ActionFeedNoted, Data: logline.FeedNoted{
			Event: "device-gone", ID: "f1", Name: "docket", Title: "A device no longer gets notifications",
			Text: "The push service " + host + " no longer knows it, so docket sends it nothing more. To get notifications there again, open docket on that device and turn them on."}}}
	}
	tests := []struct {
		name     string
		device   bool
		endpoint string
		want     []log.Entry
	}{
		{"that was not on any more", false, "https://push.example/secret", nil},
		{"named by the host of its push service alone", true, "https://user:pw@push.example/secret?key=1", gone("push.example")},
		{"with a port in the address", true, "https://push.example:8443/secret", gone("push.example:8443")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := feed.New().After(session, logline.ActionForgotten, logline.Forgotten{Endpoint: tt.endpoint}, feed.Known{Device: tt.device})

			require.Equal(t, tt.want, got, "expected the lines that follow the forgotten device")
		})
	}
}

func TestFeed_After_notes_a_second_gone_device_while_the_entry_of_the_first_is_unread(t *testing.T) {
	f, set := newFeed()
	on := feed.Known{Device: true}
	tell(t, set, 1, f.After(session, logline.ActionForgotten, logline.Forgotten{Endpoint: "https://push.example/a"}, on))

	got := f.After(session, logline.ActionForgotten, logline.Forgotten{Endpoint: "https://push.example/b"}, on)

	require.Equal(t, "f2", notedData(t, got).ID, "expected a second entry")
}

func TestFeed_After_notes_the_same_thing_again_once_its_entry_is_read(t *testing.T) {
	f, set := newFeed()
	known := fonts
	known.Landing = true
	tell(t, set, 1, f.After(session, logline.ActionEnded, struct{}{}, known))
	tell(t, set, 2, []log.Entry{{Session: "p1", Action: logline.ActionFeedRead, Data: logline.FeedRead{ID: "f1"}}})

	got := f.After(session, logline.ActionEnded, struct{}{}, known)

	data := notedData(t, got)
	require.Equal(t, []string{"landing-cut-short", "f2"}, []string{data.Event, data.ID}, "expected a new entry")
}

func TestFeed_After_notes_no_open_tab_of_a_session_the_owner_has_removed(t *testing.T) {
	tests := []struct {
		name   string
		action string
		data   any
	}{
		{"a tab docket could not close", logline.ActionCloseFailed, logline.CloseFailed{Error: cannotClose}},
		{"a replaced session whose tab is still open", logline.ActionReplaced, logline.Replaced{TabLabel: "shy-fox-1a2b", CloseError: cannotClose}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			known := fonts
			known.Removed = true

			got := feed.New().After(session, tt.action, tt.data, known)

			require.Nil(t, got, "expected no line to follow")
		})
	}
}

// tell has the set take the lines, the first at seq.
func tell(t *testing.T, set *projection.Set, seq int, lines []log.Entry) {
	t.Helper()
	for i, e := range lines {
		require.NoError(t, set.Apply(appended(t, seq+i, e)), "expected Apply to take the entry")
	}
}

// appended is the line of the seq that says the entry, on the day of posted.
func appended(t *testing.T, seq int, e log.Entry) log.Line {
	t.Helper()
	data, err := json.Marshal(e.Data, logjson.Writing)
	require.NoError(t, err, "expected the data of the line to encode")
	return log.Line{Seq: seq, At: time.Date(2026, 3, 10, 8, 0, 0, 0, time.UTC), Session: e.Session, Action: e.Action, Data: data}
}

func TestFeed_Unread_shows_an_entry_of_dockets_as_written_no_markdown_read(t *testing.T) {
	f, set := newFeed()
	require.NoError(t, set.Apply(posted(t, 1, "f1", "Same", "two")), "expected Apply to take f1")
	known := feed.Known{Name: "fix *all*\nfonts", Project: "/w/shop", HandOffPath: "/state/*docket*/S1.md"}
	tell(t, set, 2, f.After(session, logline.ActionRestartFailed, logline.RestartFailed{Error: "**no**\n\n- server"}, known))
	want := slices.Concat(
		richtext.PlainText("Docket could not start the session that was to go on from its hand-off:"),
		richtext.PlainText("**no**\n\n- server"),
		richtext.PlainText("The rest of its task is in /state/*docket*/S1.md. To go on with it, start a session in /w/shop and tell it to read that file."))

	got := f.Unread()

	require.Equal(t, []feed.Entry{entry("f1", "Same", "two"), {ID: "f2", AtMillis: 1773129600000, Session: session, Name: "fix *all*\nfonts",
		Project: "/w/shop", ProjectName: "shop", Title: "fix *all*\nfonts was not restarted",
		TitleDoc: richtext.PlainText("fix *all*\nfonts was not restarted"), Doc: want}}, got, "expected the entries of Unread()")
}

func TestFeed_Unread_shows_an_entry_about_a_device_with_no_session_and_no_project(t *testing.T) {
	f, set := newFeed()
	tell(t, set, 1, f.After(session, logline.ActionForgotten, logline.Forgotten{Endpoint: "https://push.example/a"}, feed.Known{Device: true}))
	const text = "The push service push.example no longer knows it, so docket sends it nothing more. To get notifications there again, open docket on that device and turn them on."

	got := f.Unread()

	require.Equal(t, []feed.Entry{{ID: "f1", AtMillis: 1773129600000, Name: "docket", Title: "A device no longer gets notifications",
		TitleDoc: richtext.PlainText("A device no longer gets notifications"), Doc: richtext.PlainText(text)}}, got, "expected the entry of Unread()")
}

// raises is the line, of each event of a session, that puts an entry about it on
// the feed.
var raises = map[string]struct {
	action string
	data   any
}{
	"restart-failed":    {logline.ActionRestartFailed, logline.RestartFailed{Error: noRex}},
	"landing-stuck":     {logline.ActionHandOffAskFailed, logline.AskFailed{Error: cannotAsk}},
	"landing-cut-short": {logline.ActionEnded, struct{}{}},
	"tab-open":          {logline.ActionCloseFailed, logline.CloseFailed{Error: cannotClose}},
}

// holding is a feed with an unread entry, f1, of the event about the session.
func holding(t *testing.T, event string) *feed.Feed {
	t.Helper()
	f, set := newFeed()
	known := fonts
	known.Landing = true
	tell(t, set, 1, f.After(session, raises[event].action, raises[event].data, known))
	require.Len(t, f.Unread(), 1, "expected an entry of %s", event)
	return f
}

func TestFeed_After_settles_an_entry_at_the_lines_that_say_its_matter_is_over(t *testing.T) {
	removed := logline.Removed{Session: session}
	tests := []struct {
		event, by string
		data      any
		action    string
		settles   bool
	}{
		{"restart-failed", "p1", removed, logline.ActionRemoved, true},
		{"restart-failed", session, struct{}{}, logline.ActionLandTyped, false},
		{"restart-failed", session, struct{}{}, logline.ActionEnded, false},
		{"landing-stuck", session, logline.HandOffComplete{}, logline.ActionHandOffComplete, true},
		{"landing-stuck", session, logline.CalledOff{Thread: "c1"}, logline.ActionLandCalledOff, true},
		{"landing-stuck", session, struct{}{}, logline.ActionEnded, true},
		{"landing-stuck", "p1", removed, logline.ActionRemoved, true},
		{"landing-stuck", session, logline.Linked{TabLabel: "shy-fox-1a2b"}, logline.ActionLinked, false},
		{"landing-stuck", "another", struct{}{}, logline.ActionEnded, false},
		{"landing-cut-short", session, struct{}{}, logline.ActionLandTyped, true},
		{"landing-cut-short", "p1", removed, logline.ActionRemoved, true},
		{"landing-cut-short", session, logline.Linked{TabLabel: "shy-fox-1a2b"}, logline.ActionLinked, false},
		{"tab-open", session, logline.Closed{Tab: "window:w1"}, logline.ActionClosed, true},
		{"tab-open", "p1", logline.Closed{Session: session, Tab: "window:w1"}, logline.ActionClosed, true},
		{"tab-open", "p1", removed, logline.ActionRemoved, true},
		{"tab-open", session, struct{}{}, logline.ActionEnded, false},
	}
	for _, tt := range tests {
		t.Run(tt.event+" at "+tt.action+" of "+tt.by, func(t *testing.T) {
			f := holding(t, tt.event)

			got := f.After(tt.by, tt.action, tt.data, feed.Known{Removed: true})

			require.Equal(t, settledIf(tt.settles), got, "expected the lines that follow")
		})
	}
}

// settledIf is the line that takes f1 off, nil unless it settles.
func settledIf(settles bool) []log.Entry {
	if !settles {
		return nil
	}
	return []log.Entry{{Session: session, Action: logline.ActionFeedSettled, Data: logline.FeedSettled{ID: "f1"}}}
}

func TestFeed_After_leaves_each_entry_at_a_remove_that_leaves_the_session_on_the_board(t *testing.T) {
	f := holding(t, "tab-open")

	got := f.After("p1", logline.ActionRemoved, logline.Removed{Session: session}, feed.Known{})

	require.Nil(t, got, "expected no line to follow")
}

func TestFeed_a_settled_entry_is_off_the_feed(t *testing.T) {
	f, set := newFeed()
	require.NoError(t, set.Apply(posted(t, 1, "f1", "Tide", "high")), "expected Apply to take f1")

	err := set.Apply(appended(t, 2, settledIf(true)[0]))

	require.NoError(t, err, "expected Apply to take the line")
	require.Empty(t, f.Unread(), "expected no entry left")
}

func TestFeed_After_takes_the_entry_off_before_the_one_that_stands_in_its_place(t *testing.T) {
	tests := []struct {
		name   string
		action string
		data   any
		want   string
	}{
		{"a failed restart", logline.ActionRestartFailed, logline.RestartFailed{Error: noRex}, "restart-failed"},
		{"an end with no finished hand-off", logline.ActionEnded, struct{}{}, "landing-cut-short"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := holding(t, "landing-stuck")
			known := fonts
			known.Landing = true

			got := f.After(session, tt.action, tt.data, known)

			require.Len(t, got, 2, "expected two lines")
			require.Equal(t, settledIf(true)[0], got[0], "expected the entry taken off first")
			data := notedData(t, got[1:])
			require.Equal(t, []string{tt.want, "f2"}, []string{data.Event, data.ID}, "expected the next entry")
		})
	}
}
