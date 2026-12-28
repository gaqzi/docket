package logline

// The actions of the owner's feed.
const (
	// ActionFeedPosted is a session putting an entry on the feed.
	ActionFeedPosted = "feed.posted"
	// ActionFeedRead is the owner marking an entry read, which takes it off.
	ActionFeedRead = "feed.read"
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
