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

// Sent is the data of a session.sent line.
type Sent struct {
	Mark

	Session string `json:"session"`
	Batch   string `json:"batch"`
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

// Claimed is the data of a batch.claimed line.
type Claimed struct {
	Batch string `json:"batch"`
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
// Closable says that the session has landed, its tab is still open and each of
// its cards is sent or withdrawn. Ended says that the session has ended or
// docket has closed its tab, and it has posted no ask since. ReplacedBy, empty
// unless a successor replaced the session, is the session that last reported in
// from the successor's tab, else that tab's token. A replaced session is not
// marked Ended and, once it has ended, shows neither Landing nor LandNote; any
// other ended session shows no Landing, and no LandNote of having landed or of
// waiting for its hand-off. IdleSince is 0 unless the session is flagged: it
// last said it is idle, docket has not been turned off in it since, each of its
// cards is sent or withdrawn, it is not replaced, and it shows neither Landing
// nor a LandNote of having landed or of waiting for its hand-off. It is then the
// time, in unix ms, of the state that began the current run of idle states. A
// session the board does not hold has only its id, the project it posted and,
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
	Landing        bool             `json:"landing,omitempty"`
	LandNote       string           `json:"landNote,omitempty"`
	Closable       bool             `json:"closable,omitempty"`
	Ended          bool             `json:"ended,omitempty"`
	ReplacedBy     string           `json:"replacedBy,omitempty"`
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

// Batch is a sent set of answers waiting to be claimed, with the prompt text.
type Batch struct {
	ID   string
	Text string
}

type entry struct {
	card    Card
	session *session
	// changed is the seq of the last line that changed the card, posted that of
	// the line that added it.
	changed, posted int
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

type batch struct {
	id      string
	text    string
	claimed bool
}

type session struct {
	ID      string
	Project string
	cards   []*entry
	batches []*batch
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
}

// sessions is what docket keeps of each session besides its cards and batches.
type sessions struct {
	Board []*session
	// States is what each session last said it is doing, whether or not it has
	// asked anything.
	States map[string]*heldState
	// Names holds the last name logged for each session.
	Names map[string]sessionName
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
	Tabs map[string]Started
}

func newSessions() sessions {
	return sessions{States: map[string]*heldState{}, Names: map[string]sessionName{}, Off: map[string]bool{},
		EndedAt: map[string]int{}, Tabs: map[string]Started{}}
}

// State is the board built from log lines. It is not safe for concurrent use.
type State struct {
	sessions

	notifications notifications
	seq           int
	cards         map[string]*entry
	batches       map[string]*batch
	reports       map[string]json.RawMessage
	// lastCard, lastBatch and lastReport are the numbers of the last ids given.
	lastCard, lastBatch, lastReport int
	changes                         []change
	// marked holds the line of each change id applied.
	marked map[string]log.Line
	// lineIDs holds the LineID of each applied line, by seq.
	lineIDs map[int]string
	// texts renders the asks.posted lines planned and keeps the last one's
	// trees, so that Apply of a line Check just planned does not render it
	// again. Apply drops them.
	texts *cardtext.Renderer
	// listedProjects are the project folders a log.started line lists.
	listedProjects []string
}

// New returns an empty state.
func New() *State {
	return &State{sessions: newSessions(), cards: map[string]*entry{}, batches: map[string]*batch{}, reports: map[string]json.RawMessage{}, lineIDs: map[int]string{}, marked: map[string]log.Line{}, texts: cardtext.New(richtext.Markdown)}
}

// NextCardIDs returns the ids the next n cards get.
func (s *State) NextCardIDs(n int) []string {
	ids := make([]string, n)
	for i := range ids {
		ids[i] = fmt.Sprintf("c%d", s.lastCard+i+1)
	}
	return ids
}

// NextBatchID returns the id the next batch gets.
func (s *State) NextBatchID() string {
	return fmt.Sprintf("b%d", s.lastBatch+1)
}

// NextReportID returns the id the next report gets.
func (s *State) NextReportID() string {
	return fmt.Sprintf("r%d", s.lastReport+1)
}

// Report returns the data of the line that filed the report.
func (s *State) Report(id string) (json.RawMessage, bool) {
	data, ok := s.reports[id]
	return data, ok
}

// Marked returns the line logged for the change id, and whether one was.
func (s *State) Marked(id string) (log.Line, bool) {
	l, ok := s.marked[id]
	return l, ok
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

// Check reports the RefusalError Apply would give the line, changing nothing.
func (s *State) Check(l log.Line) error {
	_, err := s.plan(l)
	return err
}

// Apply changes the state by the line, or returns an error and changes
// nothing. A refusal is a *RefusalError.
func (s *State) Apply(l log.Line) error {
	change, err := s.plan(l)
	if err != nil {
		return err
	}
	// Set first: change marks the cards it touches with this seq.
	s.seq = l.Seq
	change()
	s.texts.Forget()
	s.lineIDs[l.Seq] = lineID(l)
	return nil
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
// as idle. Its lists are never nil.
func (s *State) Shown() View {
	v := View{Seq: s.seq, Sessions: []SessionView{}}
	for _, sess := range s.Board {
		if sess.Removed > 0 {
			continue
		}
		v.Sessions = append(v.Sessions, s.withMarks(sess, sess.view((*entry).outstanding)))
	}
	v.Sessions = append(v.Sessions, s.statedViews(s.shownStated)...)
	return v
}

// ChangedSince returns the cards changed by a line after seq, or quoting a card
// so changed, whatever their status, under their sessions; a session with none
// is left out unless its state changed, it was linked, or what is shown of its
// land, its end or its replacement changed after seq.
// A removed session is listed, marked Removed and with no cards, only when it
// was removed after seq. A session the board does not hold is also listed, after
// the others: flagged as idle when its state changed after seq, and without
// IdleSince when its flag went after seq. Its lists are never nil.
func (s *State) ChangedSince(seq int) View {
	v := View{Seq: s.seq, Sessions: []SessionView{}}
	for _, sess := range s.Board {
		if sess.Removed > 0 {
			if sess.Removed > seq {
				v.Sessions = append(v.Sessions, SessionView{Session: sess.ID, Name: s.Name(sess.ID), Project: sess.Project, Cards: []Card{}, Removed: true})
			}
			continue
		}
		if sv := sess.view(func(e *entry) bool { return e.changedAfter(seq) }); len(sv.Cards) > 0 || s.stateChangedAfter(sess.ID, seq) || s.nameChangedAfter(sess.ID, seq) || sess.Changed > seq {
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
	return s.withAbout(sv)
}

// Projects returns the project folders a log.started line lists, each once, then
// the project directory of each session, in board order.
func (s *State) Projects() []string {
	projects := []string{}
	for _, project := range s.listedProjects {
		if !slices.Contains(projects, project) {
			projects = append(projects, project)
		}
	}
	for _, sess := range s.Board {
		projects = append(projects, sess.Project)
	}
	return projects
}

// view is the session with copies of the cards that keep picks.
func (s *session) view(keep func(*entry) bool) SessionView {
	sv := SessionView{Session: s.ID, Project: s.Project, Cards: []Card{}, FirstPrompt: s.FirstPrompt,
		Landing: s.Land.Typed > 0 && !s.Land.Over && s.Land.Note == "", LandNote: s.Land.Note,
		Closable: s.Land.landed() && !s.Land.Closed && len(s.outstanding()) == 0,
		Ended:    s.Ended && s.ReplacedTab == ""}
	// An end takes the place of "landing", "landed" and the wait for the
	// hand-off, not of a failure; a replacement takes the place of every note.
	if s.Ended {
		sv.Landing = false
		if s.ReplacedTab != "" || s.Land.landed() || s.Land.Note == waitingNote {
			sv.LandNote = ""
		}
	}
	for _, e := range s.cards {
		if !keep(e) {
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

// NextBatch returns the session's oldest unclaimed batch.
func (s *State) NextBatch(id string) (Batch, bool) {
	sess := s.session(id)
	if sess == nil {
		return Batch{}, false
	}
	for _, b := range sess.batches {
		if !b.claimed {
			return Batch{ID: b.id, Text: b.text}, true
		}
	}
	return Batch{}, false
}

func (s *sessions) session(id string) *session {
	for _, sess := range s.Board {
		if sess.ID == id {
			return sess
		}
	}
	return nil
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
	l.Data = slices.Clone(l.Data)
	s.marked[mark.Change] = l
	return nil
}

// markOf returns the Mark of the line's data.
func markOf(l log.Line) (Mark, error) {
	// An asks.posted, a report.filed and a session.state line have formats of
	// their own.
	switch l.Action {
	case ActionPosted:
		return readPostedMark(l)
	case ActionReportFiled:
		return readFiledMark(l)
	case ActionSessionState:
		return readStateMark(l)
	}
	return readMark(l)
}

// plan checks the line against the state and returns the change it makes,
// which also remembers the line's change id.
func (s *State) plan(l log.Line) (func(), error) {
	mark, err := markOf(l)
	if err != nil {
		return nil, err
	}
	apply, err := s.planAction(l)
	if err != nil || mark.Change == "" {
		return apply, err
	}
	l.Data = slices.Clone(l.Data)
	return func() {
		apply()
		s.marked[mark.Change] = l
	}, nil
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

// planAction is plan for the line's action.
func (s *State) planAction(l log.Line) (func(), error) {
	switch l.Action {
	case ActionPosted:
		return s.planPosted(l)
	case ActionAnswered:
		return s.planAnswered(l)
	case ActionLater:
		return s.planLater(l)
	case ActionUndone:
		return s.planUndone(l)
	case ActionSent:
		return s.planSent(l)
	case ActionWithdrawn:
		return s.planWithdrawn(l)
	case ActionClaimed:
		return s.planClaimed(l)
	case ActionReportFiled:
		return s.planFiled(l)
	case ActionPrioritized:
		// The priority is bd's; the board keeps only the line's change id.
		var d Prioritized
		if err := decode(l, &d); err != nil {
			return nil, err
		}
		return func() {}, nil
	case ActionStatus, ActionFileOpened:
		var d map[string]any
		if err := decode(l, &d); err != nil {
			return nil, err
		}
		return func() {}, nil
	case ActionKeys:
		return s.notifications.planKeys(l)
	case ActionNotifyOn:
		return s.notifications.planOn(l)
	case ActionNotifyOff, ActionForgotten:
		return s.notifications.planOff(l)
	case ActionSessionState:
		return s.planSessionState(l)
	case ActionDocketOff:
		return s.planDocketOff(l)
	case ActionSessionNamed:
		return s.planNamed(l)
	case ActionStarted:
		return s.planStarted(l)
	case ActionLinked:
		return s.planLinked(l)
	case log.ActionStarted:
		return s.planLogStarted(l)
	case ActionLandRequested, ActionLandTyped, ActionLandFailed, ActionLandCalledOff,
		ActionHandOffComplete, ActionHandOffPasted, ActionHandOffAskedAgain, ActionHandOffAskFailed,
		ActionRestartOpening, ActionRestartFailed, ActionReplaced:
		return s.planLand(l)
	case ActionClosed:
		return s.planClosed(l)
	case ActionEnded:
		return s.planEnded(l)
	case ActionRemoved:
		return s.planRemoved(l)
	}
	return nil, refuse(Invalid, "unknown action %q", l.Action)
}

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
	return func() { s.post(l.Session, d, docs, followed) }, nil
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

func (s *State) planSent(l log.Line) (func(), error) {
	var d Sent
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	sess := s.session(d.Session)
	if sess == nil {
		return nil, refuse(NotFound, "unknown session %s", d.Session)
	}
	var answered []*entry
	for _, e := range sess.cards {
		if e.card.Status == "answered" {
			answered = append(answered, e)
		}
	}
	if len(answered) == 0 {
		return nil, refuse(Conflict, "nothing to send")
	}
	return func() { s.send(sess, d.Batch, answered) }, nil
}

func (s *State) planWithdrawn(l log.Line) (func(), error) {
	var d Withdrawn
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	withdrawing, err := s.withdrawable(l.Session, d.Cards)
	if err != nil {
		return nil, err
	}
	return func() { s.withdraw(withdrawing) }, nil
}

func (s *State) planClaimed(l log.Line) (func(), error) {
	var d Claimed
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	b, ok := s.batches[d.Batch]
	if !ok {
		return nil, refuse(NotFound, "unknown batch %s", d.Batch)
	}
	return func() { b.claimed = true }, nil
}

func (s *State) planFiled(l log.Line) (func(), error) {
	var d Filed
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	if d.ID == "" {
		return nil, refuse(Invalid, "report id is empty")
	}
	var keys map[string]json.RawMessage
	if err := decode(l, &keys); err != nil {
		return nil, err
	}
	if page, present := keys["page"]; present && d.Page != PageFolder {
		return nil, refuse(Invalid, "report %s has an unknown page format %s", d.ID, page)
	}
	if _, held := s.reports[d.ID]; held {
		return nil, refuse(Conflict, "report %s already filed", d.ID)
	}
	data := slices.Clone(l.Data)
	return func() {
		s.reports[d.ID] = data
		s.lastReport++
	}, nil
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
		e, err := s.ownCard(session, id)
		if err != nil {
			return nil, err
		}
		switch {
		case slices.Contains(cards, e):
			return nil, refuse(Invalid, "thread %s is named twice", id)
		case e.card.Status == "sent":
			return nil, refuse(Conflict, "thread %s was already answered: %s", id, sentAnswer(e.card))
		case e.card.Status == "withdrawn":
			return nil, refuse(Conflict, "thread %s was already withdrawn", id)
		}
		cards = append(cards, e)
	}
	return cards, nil
}

// ownCard returns the card, or the refusal for one that is unknown or another
// session's.
func (s *State) ownCard(session, id string) (*entry, error) {
	e, ok := s.cards[id]
	switch {
	case !ok:
		return nil, s.notHeld(id)
	case e.session.ID != session:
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
func (s *State) post(sessionID string, d Posted, docs cardtext.Docs, followed []*entry) {
	sess := s.session(sessionID)
	if sess == nil {
		sess = &session{ID: sessionID, Project: d.Project}
		s.Board = append(s.Board, sess)
	}
	sess.Removed = 0
	sess.Ended = false
	briefing := postedBriefing(d)
	for i, a := range d.Asks {
		details := []CardDetail{}
		for j, det := range a.Details {
			details = append(details, CardDetail{Title: det.Title, Body: det.Body, BodyDoc: docs.Asks[i].Details[j], Option: det.Option})
		}
		e := &entry{session: sess, changed: s.seq, posted: s.seq, follows: followed[i], card: Card{ID: a.ID, Source: d.Source, Briefing: briefing, BriefingDoc: docs.Briefing,
			Kind: d.Kind, Question: a.Question, Options: a.Options, Recommendation: a.Recommendation, Why: a.Why, WhyDoc: docs.Asks[i].Why,
			Details: details, Status: "open", Follows: loggedQuote(a)}}
		sess.cards = append(sess.cards, e)
		s.cards[a.ID] = e
		s.lastCard++
	}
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

func (s *State) send(sess *session, id string, cards []*entry) {
	b := &batch{id: id, text: batchText(sess.cards, cards)}
	sess.batches = append(sess.batches, b)
	s.batches[id] = b
	s.lastBatch++
	s.changes = slices.DeleteFunc(s.changes, func(p change) bool { return slices.Contains(cards, p.card) })
	for _, e := range cards {
		e.card.Status = "sent"
		e.changed = s.seq
	}
}

// withdraw marks the cards withdrawn and forgets their undo entries.
func (s *State) withdraw(cards []*entry) {
	s.changes = slices.DeleteFunc(s.changes, func(p change) bool { return slices.Contains(cards, p.card) })
	for _, e := range cards {
		e.card.Status = "withdrawn"
		e.changed = s.seq
	}
}

// batchText is the prompt for a batch: one "<id>: <answer>" line per answered
// card, in the order the session's cards arrived. An answer equal to one of the
// card's options is sent as that option's letter, a for the first; a typed answer
// that is one of those letters is sent in double quotes.
func batchText(all, answered []*entry) string {
	var text strings.Builder
	for _, e := range all {
		if slices.Contains(answered, e) {
			fmt.Fprintf(&text, "%s: %s\n", e.card.ID, sentAnswer(e.card))
		}
	}
	return text.String()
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
