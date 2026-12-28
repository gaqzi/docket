package board

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"docket/internal/log"
	"docket/internal/richtext"
)

// FeedFile is the name of the state file of the owner's feed.
const FeedFile = "feed"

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

// FeedEntry is an unread entry of the feed as the page shows it. AtMillis is the time
// it was posted, in unix ms, and ProjectName the name of the project's folder,
// that of its repository for a worktree under .claude/worktrees.
type FeedEntry struct {
	ID          string           `json:"id"`
	AtMillis    int64            `json:"at"`
	Session     string           `json:"session"`
	Name        string           `json:"name"`
	Project     string           `json:"project"`
	ProjectName string           `json:"projectName"`
	Title       string           `json:"title"`
	TitleDoc    []richtext.Block `json:"titleDoc"`
	Doc         []richtext.Block `json:"doc"`
}

// feed is the entries the owner has not marked read.
type feed struct {
	// Last is the number of the last entry id given.
	Last int
	// Entries are the unread ones, oldest first.
	Entries []feedEntry
}

type feedEntry struct {
	ID      string
	At      time.Time
	Session string
	Name    string
	Project string
	Title   string
	Text    string
}

// entryDoc is the title and the text of an entry, rendered.
type entryDoc struct {
	title, text []richtext.Block
}

func (f *feed) planPosted(l log.Line) (func(), error) {
	var d FeedPosted
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	if d.ID == "" {
		return nil, log.Refuse(log.Invalid, "entry id is empty")
	}
	if f.index(d.ID) >= 0 {
		return nil, log.Refuse(log.Conflict, "entry %s already posted", d.ID)
	}
	return func() {
		f.Entries = append(f.Entries, feedEntry{ID: d.ID, At: l.At, Session: l.Session, Name: d.Name, Project: d.Project, Title: d.Title, Text: d.Text})
		f.Last++
	}, nil
}

func (f *feed) planRead(l log.Line) (func(), error) {
	var d FeedRead
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	i := f.index(d.ID)
	if i < 0 {
		return nil, log.Refuse(log.NotFound, "unknown entry %s", d.ID)
	}
	return func() { f.Entries = slices.Delete(f.Entries, i, i+1) }, nil
}

// index is that of the unread entry with the id, -1 for none.
func (f *feed) index(id string) int {
	return slices.IndexFunc(f.Entries, func(e feedEntry) bool { return e.ID == id })
}

// planFeedPosted takes a feed.posted line for the project's folder.
func (s *sessions) planFeedPosted(l log.Line) (func(), error) {
	var d FeedPosted
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	return func() { s.addFolder(d.Project) }, nil
}

// NextFeedID returns the id the next entry of the feed gets.
func (s *State) NextFeedID() string {
	return fmt.Sprintf("f%d", s.feed.Last+1)
}

// Feed returns the unread entries of the feed, oldest first; never nil. The
// rendered blocks are shared with later calls and are not to be changed.
func (s *State) Feed() []FeedEntry {
	entries := []FeedEntry{}
	for _, e := range s.feed.Entries {
		doc := s.renderedEntry(e)
		repository, _, _ := strings.Cut(e.Project, "/.claude/worktrees/")
		entries = append(entries, FeedEntry{ID: e.ID, AtMillis: e.At.UnixMilli(), Session: e.Session, Name: e.Name,
			Project: e.Project, ProjectName: filepath.Base(repository),
			Title: e.Title, TitleDoc: doc.title, Doc: doc.text})
	}
	return entries
}

// renderedEntry is the entry's title as plain text and its text parsed as
// markdown, rendered once: an entry never changes.
func (s *State) renderedEntry(e feedEntry) entryDoc {
	doc, rendered := s.entryDocs[e.ID]
	if !rendered {
		doc = entryDoc{title: richtext.PlainText(e.Title), text: richtext.Markdown(e.Text)}
		s.entryDocs[e.ID] = doc
	}
	return doc
}
