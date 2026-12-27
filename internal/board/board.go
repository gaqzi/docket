// Package board is the docket's state: the cards each session has asked, built
// by applying log lines in order. It does no I/O.
package board

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"docket/internal/board/internal/cardtext"
	"docket/internal/log"
	"docket/internal/richtext"
)

// The actions a log line can carry.
const (
	ActionPosted      = "asks.posted"
	ActionAnswered    = "card.answered"
	ActionLater       = "card.later"
	ActionUndone      = "card.undone"
	ActionSent        = "session.sent"
	ActionWithdrawn   = "cards.withdrawn"
	ActionClaimed     = "batch.claimed"
	ActionReportFiled = "report.filed"
	ActionStatus      = "status"
	ActionFileOpened  = "file.opened"
	ActionPrioritized = "bead.prioritized"
)

// The Mark.Format values of an asks.posted line: formatKind says the line
// carries the kind of work its asks come from, formatKindChange that it carries
// a change id too. The follows formats say the same, and that an ask of the line
// follows an earlier card.
const (
	formatKind              = "kind"
	formatKindChange        = "kind-change"
	formatKindFollows       = "kind-follows"
	formatKindChangeFollows = "kind-change-follows"
)

// The Mark.Format values of a report.filed line: formatPageCommit says the line
// carries the commit of the page it was filed from, formatPageCommitChange that
// it carries a change id too.
const (
	formatPageCommit       = "page-commit"
	formatPageCommitChange = "page-commit-change"
)

// Posted is the data of an asks.posted line. A line of the kind format has
// Format set to formatKind and a Kind; one of the kind-change format has Format
// set to formatKindChange, a Kind and a Change; one of the kind-follows or
// kind-change-follows format has the same as these and an ask with Follows; a
// line from before these formats has none of them.
type Posted struct {
	Mark

	Project  string `json:"project"`
	Source   string `json:"source"`
	Kind     string `json:"kind,omitempty"`
	Briefing string `json:"briefing"`
	// Blocks is the briefing as lines written before the rename carry it.
	Blocks string `json:"blocks,omitempty"`
	Asks   []Ask  `json:"asks"`
}

// Detail is a titled note under an ask.
type Detail struct {
	Title  string `json:"title"`
	Body   string `json:"body"`
	Option string `json:"option,omitempty"`
}

// Ask is one question with its options, recommendation and reasons, under the
// card id it was given.
type Ask struct {
	ID             string   `json:"id"`
	Question       string   `json:"question"`
	Options        []string `json:"options"`
	Recommendation string   `json:"recommendation"`
	Why            string   `json:"why"`
	Details        []Detail `json:"details"`
	// Follows is the id of the session's earlier card this ask continues, ""
	// for none. Quoted is set when that card was already sent or withdrawn.
	Follows string `json:"follows,omitempty"`
	Quoted  *Quote `json:"quoted,omitempty"`
}

// formatChange is the Mark.Format of a line that carries a change id.
const formatChange = "change"

// Mark is the part of a line's data that names the change the page or a session
// sent, so that a resend is known. It is empty for a change sent with no id.
type Mark struct {
	Change string `json:"change,omitempty"`
	Format string `json:"format,omitempty"`
}

// MarkOf returns the Mark of the change id, the zero Mark for "".
func MarkOf(id string) Mark {
	if id == "" {
		return Mark{}
	}
	return Mark{Change: id, Format: formatChange}
}

// PostedMarkOf returns the Format and Change of the asks.posted line of the
// asks for the change id. For "", asks sent with no id, the format is formatKind
// and there is no Change; else it is formatKindChange. When one of the asks
// follows a card, it is the follows format of either.
func PostedMarkOf(id string, asks []Ask) Mark {
	follows := anyFollows(asks)
	switch {
	case id == "" && follows:
		return Mark{Format: formatKindFollows}
	case id == "":
		return Mark{Format: formatKind}
	case follows:
		return Mark{Change: id, Format: formatKindChangeFollows}
	}
	return Mark{Change: id, Format: formatKindChange}
}

func anyFollows(asks []Ask) bool {
	return slices.ContainsFunc(asks, func(a Ask) bool { return a.Follows != "" })
}

// FiledMarkOf returns the Format and Change of the report.filed line for the
// change id. For "", a report sent with no id, that is formatPageCommit and no
// Change.
func FiledMarkOf(id string) Mark {
	if id == "" {
		return Mark{Format: formatPageCommit}
	}
	return Mark{Change: id, Format: formatPageCommitChange}
}

// Answered is the data of a card.answered line.
type Answered struct {
	Mark

	Card   string `json:"card"`
	Answer string `json:"answer"`
}

// Later is the data of a card.later line.
type Later struct {
	Mark

	Card string `json:"card"`
}

// Undone is the data of a card.undone line.
type Undone struct {
	Mark

	Card string `json:"card"`
}

// Withdrawn is the data of a cards.withdrawn line.
type Withdrawn struct {
	Mark

	Cards []string `json:"cards"`
}

// Prioritized is the data of a bead.prioritized line: the bead, the project bd
// ran in and the priority it was set to.
type Prioritized struct {
	Mark

	ID       string `json:"id"`
	Project  string `json:"project"`
	Priority int    `json:"priority"`
}

// formatClaimedKind is the Claimed.Format value of a batch.claimed line that
// carries the kind of what is claimed.
const formatClaimedKind = "kind"

// Claimed is the data of a batch.claimed line. The line of a message has Format
// formatClaimedKind and Kind "message". That of answers has neither, as has every
// line from before this format.
type Claimed struct {
	Batch  string `json:"batch"`
	Format string `json:"format,omitempty"`
	Kind   string `json:"kind,omitempty"`
}

// ClaimedOf returns the data of the line that claims the batch.
func ClaimedOf(batch Batch) Claimed {
	if batch.Kind != messageKind {
		return Claimed{Batch: batch.ID}
	}
	return Claimed{Batch: batch.ID, Format: formatClaimedKind, Kind: batch.Kind}
}

// PageFolder is the Filed.Page value that says the page as it stood is kept in
// the report's folder, in page.json, and not in the line.
const PageFolder = "folder"

// Filed is the data of a report.filed line: what the owner wrote, the build
// that served the page, and the names of the attachments. A line in the folder
// format has Page set to PageFolder and holds the page (its model, the messages
// since it loaded, and its scroll) in the report's folder; a line from before
// that format holds the page itself in Model, Messages and Scroll. A line of the
// page-commit or page-commit-change format has a PageCommit, the commit of the
// page the report was filed from; a line from before these formats has none.
type Filed struct {
	Mark

	ID          string          `json:"id"`
	Text        string          `json:"text"`
	Build       string          `json:"build"`
	PageCommit  string          `json:"pageCommit,omitempty"`
	Attachments []string        `json:"attachments"`
	Page        string          `json:"page,omitempty"`
	Model       json.RawMessage `json:"model,omitempty"`
	Messages    json.RawMessage `json:"messages,omitempty"`
	Scroll      json.RawMessage `json:"scroll,omitempty"`
}

// Kind says why a line was refused.
type Kind int

// The reasons a line is refused; the server maps them to 404, 409 and 400.
const (
	Invalid Kind = iota + 1
	NotFound
	Conflict
)

// RefusalError is the error for a line that does not fit the state. Its text is
// the one shown to the caller.
type RefusalError struct {
	Kind Kind
	Text string
}

func (r *RefusalError) Error() string { return r.Text }

func refuse(kind Kind, format string, args ...any) error {
	return &RefusalError{Kind: kind, Text: fmt.Sprintf(format, args...)}
}

// Card is one ask as the page shows it. Status is "open", "answered", "later",
// "sent" or "withdrawn"; Answer is empty unless the card is answered or sent.
// Kind is empty for a card from a line written before asks had a kind. Follows
// is nil for a card that follows none.
type Card struct {
	ID             string           `json:"id"`
	Source         string           `json:"source"`
	Briefing       string           `json:"briefing"`
	BriefingDoc    []richtext.Block `json:"briefingDoc"`
	Kind           string           `json:"kind"`
	Question       string           `json:"question"`
	Options        []string         `json:"options"`
	Recommendation string           `json:"recommendation"`
	Why            string           `json:"why"`
	WhyDoc         []richtext.Block `json:"whyDoc"`
	Details        []CardDetail     `json:"details"`
	Status         string           `json:"status"`
	Answer         string           `json:"answer"`
	Follows        *CardQuote       `json:"follows,omitempty"`
}

// CardDetail is a Detail as the page shows it: its body also parsed as
// markdown. The parsed body is kept in memory and never written to the log.
type CardDetail struct {
	Title   string           `json:"title"`
	Body    string           `json:"body"`
	BodyDoc []richtext.Block `json:"bodyDoc"`
	Option  string           `json:"option,omitempty"`
}

// SessionView is one session's cards. FirstPrompt is empty unless docket
// started the session; Landing says docket has typed "land the plane" into it,
// and LandNote, when not empty, says in its place how the land has gone.
// Closable says that the session has landed with nothing to hand over or been
// replaced, its tab is still open and each of its cards is sent or withdrawn.
// Ended says that the session has ended or docket has closed its tab, and it has
// posted no ask since. ReplacedBy, empty unless a successor replaced the
// session, is the session that last reported in from the successor's tab, else
// that tab's token. A replaced session is not
// marked Ended and, once it has ended, shows neither Landing nor LandNote; any
// other ended session shows no Landing, and no LandNote of having landed or of
// waiting for its hand-off. IdleSince is 0 unless the session is flagged: it
// last said it is idle, docket has not been turned off in it since, each of its
// cards is sent or withdrawn, it is not replaced, and it shows neither Landing
// nor a LandNote of having landed or of waiting for its hand-off. It is then the
// time, in unix ms, of the state that began the current run of idle states.
// Messages are those not claimed, oldest first. A session the board does not
// hold has only its id, its name, the project it posted, its Messages and,
// while flagged, IdleSince, with Ended if it has ever ended or been closed.
type SessionView struct {
	Session string `json:"session"`
	// Name is empty for a session never named.
	Name    string `json:"name,omitempty"`
	Project string `json:"project"`
	Cards   []Card `json:"cards"`
	// Waiting is nil unless the session is waiting.
	Waiting   *Waiting `json:"waiting,omitempty"`
	IdleSince int64    `json:"idleSince,omitempty"`
	// LastPrompt and LastMessageDoc are the owner's last message and the
	// session's last response, set only with IdleSince.
	LastPrompt     string           `json:"lastPrompt,omitempty"`
	LastMessageDoc []richtext.Block `json:"lastMessageDoc,omitempty"`
	FirstPrompt    string           `json:"firstPrompt,omitempty"`
	// ScheduledFor is the bead the scheduler opened the session's tab for.
	ScheduledFor string    `json:"scheduledFor,omitempty"`
	Landing      bool      `json:"landing,omitempty"`
	LandNote     string    `json:"landNote,omitempty"`
	Closable     bool      `json:"closable,omitempty"`
	Ended        bool      `json:"ended,omitempty"`
	ReplacedBy   string    `json:"replacedBy,omitempty"`
	Messages     []Message `json:"messages,omitempty"`
	// Removed says that the owner removed the session; it then carries no cards
	// and nothing else but its id, name and project.
	Removed bool `json:"removed,omitempty"`
}

// View is the board, whole or a selection of its cards; Seq is the last log
// seq applied.
type View struct {
	Seq      int           `json:"seq"`
	Sessions []SessionView `json:"sessions"`
}

// Batch is a sent set of answers or a message waiting to be claimed, with the
// prompt text. Kind is "message" for a message and "" for answers.
type Batch struct {
	ID   string
	Text string
	Kind string
}

type entry struct {
	card Card
	// session is the id of the session that posted it.
	session string
	// changed is the seq of the last line that changed the card.
	changed int
	// follows is the card this one quotes as it now stands, nil when it follows
	// none or card.Follows holds the quote its line logged.
	follows *entry
}

// change is a card's status and answer from before a pick or a park, kept so
// the change can be undone.
type change struct {
	card   *entry
	status string
	answer string
}

type session struct {
	ID      string
	Project string
	// Threads are its cards, in the order they were posted.
	Threads []thread
	// FirstAsk is the first card posted since the session last asked to land, or
	// ever when it has not, "" for none.
	FirstAsk string
	// Tab is the token of the tab docket started the session in, Linked the
	// seq of the line that linked them; zero values for any other session.
	Tab         string
	FirstPrompt string
	Linked      int
	Land        land
	// Ended says that the session has ended or its tab is closed, until it posts
	// an ask. ReplacedTab is the token of the successor's tab, "" for a session
	// not replaced.
	Ended       bool
	ReplacedTab string
	// Changed is the seq of the last line that changed what the board shows of
	// the session besides its cards and its state.
	Changed int
	// Removed is the seq of the line that removed the session, 0 when it is on
	// the board; LastStopped is that of the last line that stopped its landing:
	// a remove, or an end with no finished hand-off.
	Removed, LastStopped int
	// MessageClaimed is the seq of the last line by which the session picked up
	// a message, 0 when it never has.
	MessageClaimed int `json:",omitempty"`
}

// sessions is what docket keeps of each session.
type sessions struct {
	// LastCard is the number of the last card id given.
	LastCard int
	Board    []*session
	// States is what each session last said it is doing, whether or not it has
	// asked anything.
	States map[string]*heldState
	Names  map[string]sessionName
	// Stated holds each session that has said what it is doing, in the order of
	// its first state line.
	Stated []*statedSession
	// Off holds each session docket was turned off in that has not asked to land
	// since.
	Off map[string]bool
	// EndedAt holds the seq of each session's last session.ended line, also for a
	// session not on the board.
	EndedAt map[string]int
	// Tabs holds each tab docket opened, by token.
	Tabs map[string]tab
	// Folders are the project folders docket knows.
	Folders []string
	// LeftRemoved holds each session that left while it was removed, until its
	// next ask.
	LeftRemoved map[string]bool
}

// tab is a tab docket opened.
type tab struct {
	Started Started
	// Unused says that no session on the board had used it when the log file
	// started.
	Unused bool
}

// thread is what is kept of a card until its session leaves: a later ask can
// follow it.
type thread struct {
	ID, Question string
	// Settled is "sent" or "withdrawn", "" for a card that is neither.
	Settled string
	// Answer is in the option's words, and Reply as the session was sent it; both
	// are "" for a card not sent.
	Answer, Reply string
}

// State is the board built from log lines, or from the state files and the lines
// they do not cover. It is not safe for concurrent use.
type State struct {
	projections
	current

	// subscribers take each line; see subscribe.
	subscribers []*subscriber
	seq         int
	// texts renders the asks.posted lines planned and keeps the last one's
	// trees, so that Apply of a line Check just planned does not render it
	// again. Apply drops them.
	texts *cardtext.Renderer
	// messageDocs holds the last message of each session a view has shown,
	// rendered.
	messageDocs map[string]messageDoc
	// entryDocs holds each entry of the feed a view has shown, rendered, by id.
	entryDocs map[string]entryDoc
}

// current is what is kept of the lines of the current log file only.
type current struct {
	// cards holds the cards posted in it, by id, and asked holds them in the order
	// they were posted.
	cards   map[string]*entry
	asked   []*entry
	changes []change
	// lineIDs holds the LineID of each line applied, by seq.
	lineIDs map[int]string
	// runMarks holds, by session, the seq of the scheduler.started line that
	// named it, which changed what is shown of it.
	runMarks map[string]int
}

func newCurrent() current {
	return current{cards: map[string]*entry{}, lineIDs: map[int]string{}, runMarks: map[string]int{}}
}

// New returns an empty state.
func New() *State {
	s := &State{projections: newProjections(), current: newCurrent(), texts: cardtext.New(richtext.Markdown), messageDocs: map[string]messageDoc{}, entryDocs: map[string]entryDoc{}}
	s.subscribers = s.subscribe()
	return s
}

// NextCardIDs returns the ids the next n cards get.
func (s *State) NextCardIDs(n int) []string {
	ids := make([]string, n)
	for i := range ids {
		ids[i] = fmt.Sprintf("c%d", s.LastCard+i+1)
	}
	return ids
}

// NextBatchID returns the id the next batch gets.
func (s *State) NextBatchID() string {
	return fmt.Sprintf("b%d", s.answers.Last+1)
}

// NextReportID returns the id the next report gets.
func (s *State) NextReportID() string {
	return fmt.Sprintf("r%d", s.reports.Last+1)
}

// Report returns the data of the line that filed the report, until docket has
// logged that it is reviewed.
func (s *State) Report(id string) (json.RawMessage, bool) {
	l, ok := s.reports.Open[id]
	return l.Data, ok
}

// Marked returns the line logged for the change id, its data cut down to what
// the reply takes, and whether one was: in this log file or the one before it,
// or, for a report, while it is not reviewed.
func (s *State) Marked(id string) (log.Line, bool) {
	for _, lines := range []map[string]log.Line{s.resends.This, s.resends.Last} {
		if l, ok := lines[id]; ok {
			return l, true
		}
	}
	return s.reports.markedLine(id)
}

// LastChange returns the id of the card whose pick or park an undo would take
// back.
func (s *State) LastChange() (string, bool) {
	if len(s.changes) == 0 {
		return "", false
	}
	return s.changes[len(s.changes)-1].card.card.ID, true
}

// Knows reports whether the board holds the session: it has posted an ask or
// was linked to a tab docket started.
func (s *State) Knows(id string) bool {
	return s.session(id) != nil
}

// Project returns the project directory of the session, and whether the board
// holds the session.
func (s *State) Project(id string) (string, bool) {
	sess := s.session(id)
	if sess == nil {
		return "", false
	}
	return sess.Project, true
}

// Seq returns the seq of the last line applied, 0 before any.
func (s *State) Seq() int {
	return s.seq
}

// noLineID is the LineID where the state has applied no line.
const noLineID = "00000000"

// LineID returns 8 hex digits identifying the line applied at seq, the same
// after a replay of the same log unless SetLastLineID replaced it, or
// "00000000" when none was. It tells a seq of this log from the same seq of
// another.
func (s *State) LineID(seq int) string {
	if id, ok := s.lineIDs[seq]; ok {
		return id
	}
	return noLineID
}

// SetLastLineID replaces the LineID of the last line applied with id, 8 hex
// digits, so that what was tagged with the former no longer matches.
func (s *State) SetLastLineID(id string) {
	s.lineIDs[s.seq] = id
}

// lineID derives a line's LineID from the time it was written.
func lineID(l log.Line) string {
	sum := sha256.Sum256([]byte(l.At.UTC().Format(time.RFC3339Nano)))
	return fmt.Sprintf("%x", sum[:4])
}

// Shown returns the board as the page first loads it: every session not removed,
// each with its cards that are neither sent nor withdrawn, then, in the order of
// their first state line, each session the board does not hold that is flagged
// as idle or has a message not claimed. Its Cards and Sessions are never nil.
func (s *State) Shown() View {
	v := View{Seq: s.seq, Sessions: []SessionView{}}
	for _, sess := range s.Board {
		if sess.Removed > 0 {
			continue
		}
		v.Sessions = append(v.Sessions, s.withMarks(sess, s.view(sess, (*entry).outstanding)))
	}
	v.Sessions = append(v.Sessions, s.statedViews(s.shownStated)...)
	return v
}

// ChangedSince returns the cards changed by a line after seq, or quoting a card
// so changed, whatever their status, under their sessions; a session with none
// is left out unless its state changed, it was linked, or what is shown of its
// land, its end or its replacement changed after seq, a message of it was added,
// claimed or dropped after it, or a scheduler.started line after it named it.
// A removed session is listed, marked Removed and with no cards, only when it
// was removed after seq. A session the board does not hold is also listed, after
// the others: flagged as idle when its state changed after seq, without
// IdleSince when its flag went after seq, and with what messages it has when
// one was added, claimed or dropped after seq. Its Cards and Sessions are never
// nil.
func (s *State) ChangedSince(seq int) View {
	v := View{Seq: s.seq, Sessions: []SessionView{}}
	for _, sess := range s.Board {
		if sess.Removed > 0 {
			if sess.Removed > seq {
				v.Sessions = append(v.Sessions, SessionView{Session: sess.ID, Name: s.Name(sess.ID), Project: sess.Project, Cards: []Card{}, Removed: true})
			}
			continue
		}
		if sv := s.view(sess, func(e *entry) bool { return e.changedAfter(seq) }); len(sv.Cards) > 0 || s.stateChangedAfter(sess.ID, seq) || s.nameChangedAfter(sess.ID, seq) || s.answers.messagesChangedAfter(sess.ID, seq) || sess.Changed > seq || s.runMarks[sess.ID] > seq {
			v.Sessions = append(v.Sessions, s.withMarks(sess, sv))
		}
	}
	v.Sessions = append(v.Sessions, s.statedViews(func(st *statedSession) (SessionView, bool) { return s.changedStated(st, seq) })...)
	return v
}

// withMarks is the view of the session with what the state adds to it.
func (s *State) withMarks(sess *session, sv SessionView) SessionView {
	sv.Waiting = s.waiting(sess.ID)
	sv.ReplacedBy = s.replacedBy(sess)
	sv.IdleSince = s.idleSince(sess, sv)
	sv.ScheduledFor = s.scheduler.scheduledFor(sess.Tab)
	return s.withAbout(sv)
}

// Projects returns the project folders docket knows, each once: those of each
// session it ever had on the board, and those of a log.started or a
// project.known line.
func (s *State) Projects() []string { return append([]string{}, s.Folders...) }

// view is the session with copies of the cards that keep picks.
func (s *State) view(sess *session, keep func(*entry) bool) SessionView {
	sv := SessionView{Session: sess.ID, Project: sess.Project, Cards: []Card{}, FirstPrompt: sess.FirstPrompt,
		Landing: sess.Land.Typed > 0 && !sess.Land.Over && sess.Land.Note == "", LandNote: sess.Land.Note,
		Closable: sess.Land.succeeded() && !sess.Land.Closed && len(s.outstanding(sess.ID)) == 0,
		Ended:    sess.Ended && sess.ReplacedTab == ""}
	// An end takes the place of "landing", "landed" and the wait for the
	// hand-off, not of a failure; a replacement takes the place of every note.
	if sess.Ended {
		sv.Landing = false
		if sess.ReplacedTab != "" || sess.Land.landed() || sess.Land.Note == waitingNote {
			sv.LandNote = ""
		}
	}
	for _, e := range s.asked {
		if e.session != sess.ID || !keep(e) {
			continue
		}
		sv.Cards = append(sv.Cards, e.cardCopy())
	}
	return sv
}

// cardCopy is the card with its own lists of options and details.
func (e *entry) cardCopy() Card {
	c := e.card
	c.Options = slices.Clone(c.Options)
	c.Details = append([]CardDetail{}, c.Details...)
	c.Follows = e.quote()
	return c
}

// Card returns a copy of the card with the id, whatever its status, and
// whether the state holds it.
func (s *State) Card(id string) (Card, bool) {
	e, ok := s.cards[id]
	if !ok {
		return Card{}, false
	}
	return e.cardCopy(), true
}

// NextBatch returns the session's oldest unclaimed batch, of answers or a
// message, also for a session the board does not hold.
func (s *State) NextBatch(id string) (Batch, bool) {
	for _, b := range s.answers.Waiting {
		if b.Session == id {
			return Batch{ID: b.ID, Text: b.Text, Kind: b.Kind}, true
		}
	}
	return Batch{}, false
}

// Remember keeps the line for its change id only, so that Marked finds it, and
// changes nothing else. It refuses, with a *RefusalError, a line it cannot read
// the change id of or that has none.
func (s *State) Remember(l log.Line) error {
	mark, err := markOf(l)
	if err != nil {
		return err
	}
	if mark.Change == "" {
		return refuse(Invalid, "data of %s has no change", l.Action)
	}
	reply, err := onlyReply(l)
	if err != nil {
		return err
	}
	s.resends.Last[mark.Change] = reply
	return nil
}

// markOf returns the Mark of the line's data.
func markOf(l log.Line) (Mark, error) {
	// These lines have formats of their own.
	switch l.Action {
	case ActionPosted:
		return readPostedMark(l)
	case ActionSent:
		return readSentMark(l)
	case ActionReportFiled:
		return readFiledMark(l)
	case ActionSessionState:
		return readStateMark(l)
	case ActionSessionLeft:
		return readLeftMark(l)
	case ActionReviewed:
		return readReviewedMark(l)
	case ActionClaimed:
		return readClaimedMark(l)
	case ActionRenameSettled:
		return readRenameSettledMark(l)
	}
	return readMark(l)
}

// readMark returns the Mark of the line's data, refusing a format it does not
// know.
func readMark(l log.Line) (Mark, error) {
	var keys map[string]json.RawMessage
	if err := decode(l, &keys); err != nil {
		return Mark{}, err
	}
	if format, present := keys["format"]; present && string(format) != strconv.Quote(formatChange) {
		return Mark{}, refuse(Invalid, "data of %s has an unknown format %s", l.Action, format)
	}
	var mark Mark
	if err := decode(l, &mark); err != nil {
		return Mark{}, err
	}
	return mark, nil
}

// readClaimedMark is readMark for a batch.claimed line, which has a format of
// its own.
func readClaimedMark(l log.Line) (Mark, error) {
	var keys map[string]json.RawMessage
	if err := decode(l, &keys); err != nil {
		return Mark{}, err
	}
	format, present := keys["format"]
	if !present {
		return Mark{}, nil
	}
	if string(format) != strconv.Quote(formatClaimedKind) {
		return Mark{}, refuse(Invalid, "data of %s has an unknown format %s", l.Action, format)
	}
	var d Claimed
	if err := decode(l, &d); err != nil {
		return Mark{}, err
	}
	if d.Kind != messageKind {
		return Mark{}, refuse(Invalid, "data of %s has the format %q and the kind %q, not %q", l.Action, d.Format, d.Kind, messageKind)
	}
	return Mark{}, nil
}

// planPosted takes an asks.posted line for the cards.
func (s *State) planPosted(l log.Line) (func(), error) {
	d, err := readPosted(l)
	if err != nil {
		return nil, err
	}
	followed, err := s.followedCards(l.Session, d.Asks)
	if err != nil {
		return nil, err
	}
	docs := s.texts.Render(cardtext.Line{Session: l.Session, Action: l.Action, Data: string(l.Data)}, postedTexts(d))
	return func() { s.post(l, d, docs, followed) }, nil
}

func (s *State) planAnswered(l log.Line) (func(), error) {
	var d Answered
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	if d.Answer == "" {
		return nil, refuse(Invalid, "answer is empty")
	}
	e, err := s.unsentCard(d.Card)
	if err != nil {
		return nil, err
	}
	return func() { s.change(e, "answered", d.Answer) }, nil
}

func (s *State) planLater(l log.Line) (func(), error) {
	var d Later
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	e, err := s.unsentCard(d.Card)
	if err != nil {
		return nil, err
	}
	return func() { s.change(e, "later", "") }, nil
}

func (s *State) planUndone(l log.Line) (func(), error) {
	var d Undone
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	last, ok := s.LastChange()
	if !ok {
		return nil, refuse(Conflict, "nothing to undo")
	}
	if last != d.Card {
		return nil, refuse(Conflict, "thread %s is not the last change; %s is", d.Card, last)
	}
	return s.undo, nil
}

// planSent takes a session.sent line for the cards.
func (s *State) planSent(l log.Line) (func(), error) {
	d, err := readSent(l)
	if err != nil {
		return nil, err
	}
	if s.session(d.Session) == nil {
		return nil, refuse(NotFound, "unknown session %s", d.Session)
	}
	if len(d.Answers) == 0 {
		return nil, refuse(Conflict, "nothing to send")
	}
	return func() { s.settle(s.answered(d.Session), "sent") }, nil
}

// planWithdrawn takes a cards.withdrawn line for the cards.
func (s *State) planWithdrawn(l log.Line) (func(), error) {
	var d Withdrawn
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	withdrawing, err := s.withdrawable(l.Session, d.Cards)
	if err != nil {
		return nil, err
	}
	return func() { s.settle(withdrawing, "withdrawn") }, nil
}

// planCardsRemoved takes a session.removed line for the cards: it withdraws those
// named that are neither sent nor withdrawn, every such card when none is named.
func (s *State) planCardsRemoved(l log.Line) (func(), error) {
	var d Removed
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	withdrawing := s.outstandingCards(d.Session)
	if d.Cards != nil {
		withdrawing = slices.DeleteFunc(withdrawing, func(e *entry) bool { return !slices.Contains(d.Cards, e.card.ID) })
	}
	return func() { s.settle(withdrawing, "withdrawn") }, nil
}

// planRunMarked takes a scheduler.started line, which changes what is shown of
// the session it names.
func (s *State) planRunMarked(l log.Line) (func(), error) {
	var d SchedulerStarted
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	if d.Session == "" {
		return nil, nil
	}
	return func() { s.runMarks[d.Session] = l.Seq }, nil
}

// planOpened takes a log.opened line, which starts a log file, for the cards.
// Those of the file before it are all settled, so none is held.
func (s *State) planOpened(l log.Line) (func(), error) {
	if !s.IsEmpty() {
		return nil, refuse(Conflict, "%s with a thread neither sent nor withdrawn", l.Action)
	}
	return func() { s.current = newCurrent() }, nil
}

// readPostedMark returns the Mark of an asks.posted line, refusing what
// readPosted refuses.
func readPostedMark(l log.Line) (Mark, error) {
	d, err := readPosted(l)
	return d.Mark, err
}

// readPosted returns the data of an asks.posted line, refusing a format it does
// not know, a line of a known format that has no kind, one of a kind-change
// format that has no change and one of a follows format with no ask that
// follows.
func readPosted(l log.Line) (Posted, error) {
	var keys map[string]json.RawMessage
	if err := decode(l, &keys); err != nil {
		return Posted{}, err
	}
	known := []string{strconv.Quote(formatKind), strconv.Quote(formatKindChange), strconv.Quote(formatKindFollows), strconv.Quote(formatKindChangeFollows)}
	if format, present := keys["format"]; present && !slices.Contains(known, string(format)) {
		return Posted{}, refuse(Invalid, "unknown %s format %s", l.Action, format)
	}
	var d Posted
	if err := decode(l, &d); err != nil {
		return Posted{}, err
	}
	if d.Format != "" && d.Kind == "" {
		return Posted{}, refuse(Invalid, "data of %s has the format %q and no kind", l.Action, d.Format)
	}
	if (d.Format == formatKindChange || d.Format == formatKindChangeFollows) && d.Change == "" {
		return Posted{}, refuse(Invalid, "data of %s has the format %q and no change", l.Action, d.Format)
	}
	if (d.Format == formatKindFollows || d.Format == formatKindChangeFollows) && !anyFollows(d.Asks) {
		return Posted{}, refuse(Invalid, "data of %s has the format %q and no follows", l.Action, d.Format)
	}
	return d, nil
}

// readFiledMark returns the Mark of a report.filed line, refusing a format it
// does not know, a line of the page-commit or page-commit-change format that has
// no page commit and a line of the page-commit-change format that has no change.
func readFiledMark(l log.Line) (Mark, error) {
	var keys map[string]json.RawMessage
	if err := decode(l, &keys); err != nil {
		return Mark{}, err
	}
	known := []string{strconv.Quote(formatChange), strconv.Quote(formatPageCommit), strconv.Quote(formatPageCommitChange)}
	if format, present := keys["format"]; present && !slices.Contains(known, string(format)) {
		return Mark{}, refuse(Invalid, "data of %s has an unknown format %s", l.Action, format)
	}
	var d Filed
	if err := decode(l, &d); err != nil {
		return Mark{}, err
	}
	if (d.Format == formatPageCommit || d.Format == formatPageCommitChange) && d.PageCommit == "" {
		return Mark{}, refuse(Invalid, "data of %s has the format %q and no page commit", l.Action, d.Format)
	}
	if d.Format == formatPageCommitChange && d.Change == "" {
		return Mark{}, refuse(Invalid, "data of %s has the format %q and no change", l.Action, d.Format)
	}
	return d.Mark, nil
}

// withdrawable returns the cards named, or the refusal for the first one that
// is unknown, named twice, another session's, sent or withdrawn. The refusal
// of a sent card gives its answer as the session was sent it.
func (s *State) withdrawable(session string, ids []string) ([]*entry, error) {
	if len(ids) == 0 {
		return nil, refuse(Invalid, "withdraw needs at least one thread")
	}
	var cards []*entry
	for _, id := range ids {
		if c := s.settled(session, id); c != nil {
			return nil, refuseSettled(*c)
		}
		e, err := s.ownCard(session, id)
		if err != nil {
			return nil, err
		}
		switch {
		case slices.Contains(cards, e):
			return nil, refuse(Invalid, "thread %s is named twice", id)
		case !e.outstanding():
			return nil, refuseSettled(thread{ID: id, Reply: sentAnswer(e.card), Settled: e.card.Status})
		}
		cards = append(cards, e)
	}
	return cards, nil
}

// refuseSettled is the refusal to withdraw a card already sent or withdrawn.
func refuseSettled(c thread) error {
	if c.Settled == "withdrawn" {
		return refuse(Conflict, "thread %s was already withdrawn", c.ID)
	}
	return refuse(Conflict, "thread %s was already answered: %s", c.ID, c.Reply)
}

// ownCard returns the card, or the refusal for one that is unknown or another
// session's.
func (s *State) ownCard(session, id string) (*entry, error) {
	e, ok := s.cards[id]
	switch {
	case !ok:
		return nil, s.notHeld(id)
	case e.session != session:
		return nil, refuse(Conflict, "thread %s was posted by another session", id)
	}
	return e, nil
}

// unsentCard returns the card, or the refusal for one that is unknown, sent or
// withdrawn.
func (s *State) unsentCard(id string) (*entry, error) {
	e, ok := s.cards[id]
	switch {
	case !ok:
		return nil, s.notHeld(id)
	case e.card.Status == "sent":
		return nil, refuse(Conflict, "thread %s already sent", id)
	case e.card.Status == "withdrawn":
		return nil, refuse(Conflict, "thread %s was withdrawn", id)
	}
	return e, nil
}

func decode(l log.Line, into any) error {
	if err := json.Unmarshal(l.Data, into); err != nil {
		return refuse(Invalid, "data of %s is not valid: %v", l.Action, err)
	}
	return nil
}

// postedTexts returns the texts of the call that are shown as trees.
func postedTexts(d Posted) cardtext.Texts {
	texts := cardtext.Texts{Briefing: postedBriefing(d)}
	for _, a := range d.Asks {
		at := cardtext.AskTexts{Why: a.Why}
		for _, det := range a.Details {
			at.Details = append(at.Details, det.Body)
		}
		texts.Asks = append(texts.Asks, at)
	}
	return texts
}

// postedBriefing returns the briefing of the call, from the older field when
// the line was written before the rename.
func postedBriefing(d Posted) string {
	if d.Briefing == "" {
		return d.Blocks
	}
	return d.Briefing
}

// post adds the cards of the call, with the trees rendered and the cards they
// follow found beforehand.
func (s *State) post(l log.Line, d Posted, docs cardtext.Docs, followed []*entry) {
	for i, a := range d.Asks {
		card := postedCard(d, a, docs.Briefing, docs.Asks[i])
		card.Status = "open"
		e := &entry{session: l.Session, changed: s.seq, follows: followed[i], card: card}
		s.asked = append(s.asked, e)
		s.cards[a.ID] = e
	}
}

// postedCard is the card of an ask of the call, with its trees rendered and no
// status or answer.
func postedCard(d Posted, a Ask, briefing []richtext.Block, docs cardtext.AskDocs) Card {
	details := []CardDetail{}
	for i, det := range a.Details {
		details = append(details, CardDetail{Title: det.Title, Body: det.Body, BodyDoc: docs.Details[i], Option: det.Option})
	}
	return Card{ID: a.ID, Source: d.Source, Briefing: postedBriefing(d), BriefingDoc: briefing,
		Kind: d.Kind, Question: a.Question, Options: a.Options, Recommendation: a.Recommendation, Why: a.Why, WhyDoc: docs.Why,
		Details: details, Follows: loggedQuote(a)}
}

// change sets the card's status and answer, remembering what they were.
func (s *State) change(e *entry, status, answer string) {
	s.changes = append(s.changes, change{card: e, status: e.card.Status, answer: e.card.Answer})
	e.card.Status, e.card.Answer = status, answer
	e.changed = s.seq
}

// undo restores the card of the last change to what it was before.
func (s *State) undo() {
	last := s.changes[len(s.changes)-1]
	s.changes = s.changes[:len(s.changes)-1]
	last.card.card.Status, last.card.card.Answer = last.status, last.answer
	last.card.changed = s.seq
}

// settle marks the cards sent or withdrawn and forgets their undo entries.
func (s *State) settle(cards []*entry, status string) {
	s.changes = slices.DeleteFunc(s.changes, func(p change) bool { return slices.Contains(cards, p.card) })
	for _, e := range cards {
		e.card.Status = status
		e.changed = s.seq
	}
}

// sentAnswer is the card's answer as the session receives it: the letter of
// the option the answer equals, a for the first; else the typed words, in
// double quotes when they are one of the options' letters.
func sentAnswer(c Card) string {
	if i := slices.Index(c.Options, c.Answer); i >= 0 {
		return optionLetter(i)
	}
	for i := range c.Options {
		if c.Answer == optionLetter(i) {
			return strconv.Quote(c.Answer)
		}
	}
	return indentContinuations(c.Answer)
}

// optionLetter is the letter of the option at index i: a for 0, b for 1.
func optionLetter(i int) string {
	return string(rune('a' + i))
}

// lineBreaks turns every line-break character into "\n".
var lineBreaks = strings.NewReplacer(
	"\r\n", "\n", "\r", "\n", "\v", "\n", "\f", "\n",
	"\u0085", "\n", "\u2028", "\n", "\u2029", "\n",
)

// indentContinuations turns every line break of answer into "\n", then indents
// every line after the first by two spaces, so no answer line can open like a
// "<id>: " line of the batch.
func indentContinuations(answer string) string {
	return strings.ReplaceAll(lineBreaks.Replace(answer), "\n", "\n  ")
}

// IsEmpty reports whether every card is sent or withdrawn. A parked card and an
// answered one not sent are neither.
func (s *State) IsEmpty() bool {
	for _, e := range s.cards {
		if e.outstanding() {
			return false
		}
	}
	return true
}
