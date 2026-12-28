// Package feed is what you are told that needs no answer: the entries sessions
// post, those you have not marked read, and how each is shown. Reading and
// checking the request that posts one is not of it.
package feed

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"docket/internal/log"
	"docket/internal/log/projection"
	"docket/internal/logline"
	"docket/internal/richtext"
)

// MaxTitle is how many bytes the title of an entry may be at most.
const MaxTitle = 200

// Entry is an unread entry of the feed as the page shows it. AtMillis is the time
// it was posted, in unix ms, and ProjectName the name of the project's folder,
// that of its repository for a worktree under .claude/worktrees.
type Entry struct {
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

// Feed is the entries you have not marked read. It changes by a line alone, told
// to its Projection, and is not safe for concurrent use.
type Feed struct {
	file file
	// docs holds each entry that has been shown, rendered, by id.
	docs map[string]entryDoc
}

// New returns an empty Feed.
func New() *Feed {
	return &Feed{docs: map[string]entryDoc{}}
}

// Projection returns what the Feed takes of the log, and its state file.
func (f *Feed) Projection() projection.Projection {
	return projection.Projection{Name: "feed", Format: 2, Holds: &f.file, Takes: map[string]projection.Plan{
		log.ActionOpened: projection.Nothing, logline.ActionFeedPosted: f.file.planPosted, logline.ActionFeedRead: f.file.planRead,
	}, Added: true}
}

// file is what the state file of the feed holds, under the names of its fields.
type file struct {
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

func (f *file) planPosted(l log.Line) (func(), error) {
	var d logline.FeedPosted
	if err := logline.Read(l, &d); err != nil {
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

func (f *file) planRead(l log.Line) (func(), error) {
	var d logline.FeedRead
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	i := f.index(d.ID)
	if i < 0 {
		return nil, log.Refuse(log.NotFound, "unknown entry %s", d.ID)
	}
	return func() { f.Entries = slices.Delete(f.Entries, i, i+1) }, nil
}

// index is that of the unread entry with the id, -1 for none.
func (f *file) index(id string) int {
	return slices.IndexFunc(f.Entries, func(e feedEntry) bool { return e.ID == id })
}

// NextID returns the id the next entry gets.
func (f *Feed) NextID() string {
	return fmt.Sprintf("f%d", f.file.Last+1)
}

// Unread returns the unread entries, oldest first; never nil. The rendered
// blocks are shared with later calls and are not to be changed.
func (f *Feed) Unread() []Entry {
	entries := []Entry{}
	for _, e := range f.file.Entries {
		doc := f.renderedEntry(e)
		repository, _, _ := strings.Cut(e.Project, "/.claude/worktrees/")
		entries = append(entries, Entry{ID: e.ID, AtMillis: e.At.UnixMilli(), Session: e.Session, Name: e.Name,
			Project: e.Project, ProjectName: filepath.Base(repository),
			Title: e.Title, TitleDoc: doc.title, Doc: doc.text})
	}
	return entries
}

// renderedEntry is the entry's title as plain text and its text parsed as
// markdown, rendered once: an entry never changes.
func (f *Feed) renderedEntry(e feedEntry) entryDoc {
	doc, rendered := f.docs[e.ID]
	if !rendered {
		doc = entryDoc{title: richtext.PlainText(e.Title), text: richtext.Markdown(e.Text)}
		f.docs[e.ID] = doc
	}
	return doc
}
