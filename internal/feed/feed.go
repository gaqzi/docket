// Package feed is what you are told that needs no answer: the entries sessions
// post and those docket puts there itself, those you have not marked read, how
// each is shown, what docket has one of its own for and in what words, and when
// one of those needs nothing any more. Reading and checking the request that
// posts one is not of it, nor is finding out that something went wrong.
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
	return projection.Projection{Name: "feed", Format: 4, Holds: &f.file, Takes: map[string]projection.Plan{
		log.ActionOpened: projection.Nothing, logline.ActionFeedPosted: f.file.planPosted, logline.ActionFeedRead: f.file.planRead,
		logline.ActionFeedNoted: f.file.planNoted, logline.ActionFeedSettled: f.file.planSettled,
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
	// Event is what docket saw, for an entry of its own, "" for a session's.
	Event string `json:",omitempty"`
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
	return f.planEntry(feedEntry{ID: d.ID, At: l.At, Session: l.Session, Name: d.Name, Project: d.Project, Title: d.Title, Text: d.Text})
}

func (f *file) planNoted(l log.Line) (func(), error) {
	var d logline.FeedNoted
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	return f.planEntry(feedEntry{ID: d.ID, At: l.At, Session: l.Session, Name: d.Name, Project: d.Project, Title: d.Title, Text: d.Text, Event: d.Event})
}

// planEntry adds the entry after the others, with the next number.
func (f *file) planEntry(e feedEntry) (func(), error) {
	if e.ID == "" {
		return nil, log.Refuse(log.Invalid, "entry id is empty")
	}
	if f.index(e.ID) >= 0 {
		return nil, log.Refuse(log.Conflict, "entry %s already posted", e.ID)
	}
	return func() {
		f.Entries = append(f.Entries, e)
		f.Last++
	}, nil
}

func (f *file) planSettled(l log.Line) (func(), error) {
	var d logline.FeedSettled
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	return f.planGone(d.ID)
}

func (f *file) planRead(l log.Line) (func(), error) {
	var d logline.FeedRead
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	return f.planGone(d.ID)
}

// planGone takes the unread entry with the id off.
func (f *file) planGone(id string) (func(), error) {
	i := f.index(id)
	if i < 0 {
		return nil, log.Refuse(log.NotFound, "unknown entry %s", id)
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
		entries = append(entries, Entry{ID: e.ID, AtMillis: e.At.UnixMilli(), Session: e.Session, Name: e.Name,
			Project: e.Project, ProjectName: projectName(e.Project),
			Title: e.Title, TitleDoc: doc.title, Doc: doc.text})
	}
	return entries
}

// projectName is the name of the folder of the project, that of its repository
// for a worktree, and "" for no project.
func projectName(project string) string {
	if project == "" {
		return ""
	}
	repository, _, _ := strings.Cut(project, "/.claude/worktrees/")
	return filepath.Base(repository)
}

// renderedEntry is the entry's title as plain text and its text rendered, once:
// an entry never changes. A session's text is markdown.
func (f *Feed) renderedEntry(e feedEntry) entryDoc {
	doc, rendered := f.docs[e.ID]
	if !rendered {
		doc = entryDoc{title: richtext.PlainText(e.Title), text: textDoc(e)}
		f.docs[e.ID] = doc
	}
	return doc
}

// textDoc is the text of the entry rendered. That of docket's own holds names,
// paths and what programs wrote, so no markdown is read in it: it is shown as
// its paragraphs, the one with the reason, which may hold empty lines itself,
// between the first and the last.
func textDoc(e feedEntry) []richtext.Block {
	if e.Event == "" {
		return richtext.Markdown(e.Text)
	}
	lead, rest, more := strings.Cut(e.Text, "\n\n")
	if !more {
		return richtext.PlainText(lead)
	}
	reason, tail, _ := strings.CutLast(rest, "\n\n")
	return slices.Concat(richtext.PlainText(lead), richtext.PlainText(reason), richtext.PlainText(tail))
}
