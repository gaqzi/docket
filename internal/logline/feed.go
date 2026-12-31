package logline

// The actions of the owner's feed.
const (
	// ActionFeedPosted is a session putting an entry on the feed.
	ActionFeedPosted = "feed.posted"
	// ActionFeedRead is the owner marking an entry read, which takes it off.
	ActionFeedRead = "feed.read"
	// ActionFeedNoted is docket putting an entry of its own on the feed, and
	// ActionFeedSettled its taking one off that needs nothing any more.
	ActionFeedNoted   = "feed.noted"
	ActionFeedSettled = "feed.settled"
)

// FeedPosted is the data of a feed.posted line: the entry's id, the folder of
// the session's project, the name it then had, "" for none, and the entry's
// title and markdown text.
type FeedPosted struct {
	Mark

	ID      string `json:"id"`
	Project string `json:"project"`
	Name    string `json:"name"`
	Title   string `json:"title"`
	Text    string `json:"text"`
}

// FeedRead is the data of a feed.read line.
type FeedRead struct {
	Mark

	ID string `json:"id"`
}

// FeedNoted is the data of a feed.noted line, logged under the session the entry
// is about, or none for a device: what docket saw, the entry's id, the folder of
// the session's project, the name it then had, "" for none, and the entry's
// title and text. The text is plain, its paragraphs apart by an empty line.
type FeedNoted struct {
	Event   string `json:"event"`
	ID      string `json:"id"`
	Project string `json:"project"`
	Name    string `json:"name"`
	Title   string `json:"title"`
	Text    string `json:"text"`
}

// FeedSettled is the data of a feed.settled line, logged as the entry's
// feed.noted line is.
type FeedSettled struct {
	ID string `json:"id"`
}
