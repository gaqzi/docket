package board

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"

	"docket/internal/board/internal/cardtext"
	"docket/internal/log"
	"docket/internal/richtext"
)

// Closing is the file a new one follows, as its replay reads it.
type Closing struct {
	// Name is the name it is closed under, such as log-2026-03-10.jsonl.
	Name string
	// Applied are the rows its own first line names to apply.
	Applied []log.Row
	Lines   []log.Line
}

// Outside is what NextFile needs to know that the log does not hold. No func of
// it may be nil.
type Outside struct {
	// Runs reports whether a file in the sessions folder names the session.
	Runs func(session string) bool
	// Landing reports whether docket is running a land of the session now.
	Landing func(session string) bool
	// Shown reports whether the Work tab lists the unit.
	Shown func(project, unit string) bool
	// Reviewed reports whether the report is reviewed.
	Reviewed func(report string) bool
	// Projects are folders docket knows that the log may not show.
	Projects []string
}

// NextFile returns the data of the first line of the file that follows c: the
// last ids given, the project folders docket knows and the rows of c that are
// still in use. No card of c may be neither sent nor withdrawn. It fails,
// naming the file and seq, on a row that a replay of c refuses or whose action
// has no rule.
func NextFile(c Closing, o Outside) (log.Started, error) {
	rows := slices.Clone(c.Applied)
	for _, line := range c.Lines {
		rows = append(rows, log.Row{File: c.Name, Line: line})
	}
	n, err := newNaming(c.Name, rows, o)
	if err != nil {
		return log.Started{}, err
	}
	n.nameRows()

	started := log.Started{Closed: c.Name, Seq: n.state.seq, Projects: each(append(n.state.Projects(), o.Projects...))}
	if n.state.lastCard > 0 {
		started.Card = fmt.Sprintf("c%d", n.state.lastCard)
	}
	if n.state.lastBatch > 0 {
		started.Batch = fmt.Sprintf("b%d", n.state.lastBatch)
	}
	if n.state.lastReport > 0 {
		started.Report = fmt.Sprintf("r%d", n.state.lastReport)
	}
	for _, row := range rows {
		if n.applied[row.Seq] {
			started.Apply = addRow(started.Apply, row)
		}
		if row.File == c.Name && n.data[row.Seq].changed {
			started.Repeats = addRow(started.Repeats, row)
		}
	}
	return started, nil
}

// HasRule reports whether NextFile has a rule for the action.
func HasRule(action string) bool {
	_, ok := rules[action]
	return ok
}

// rule reports whether the new file needs the row applied, going by the rows
// named so far.
type rule func(n *naming, r log.Row) bool

// rules holds what a new file does with each action a line can carry.
var rules = map[string]rule{
	ActionPosted:        isNamedCall,
	ActionAnswered:      isOfNamedCall,
	ActionLater:         isOfNamedCall,
	ActionUndone:        isOfNamedCall,
	ActionSent:          settledNamedCall,
	ActionWithdrawn:     settledNamedCall,
	ActionClaimed:       isClaimOfNamedSend,
	ActionReportFiled:   isNotReviewed,
	ActionStatus:        isLastShownStatus,
	ActionSessionState:  isStateOfRunningSession,
	ActionSessionNamed:  isLastNameOfKeptSession,
	ActionStarted:       isStartNeeded,
	ActionLinked:        isOfSessionInUse,
	ActionLandRequested: isOfSessionInUse,
	ActionLandTyped:     isOfSessionInUse,
	ActionLandFailed:    isOfSessionInUse,
	ActionLandCalledOff: isOfSessionInUse,

	ActionHandOffComplete:   isOfSessionInUse,
	ActionHandOffPasted:     isOfSessionInUse,
	ActionHandOffAskedAgain: isOfSessionInUse,
	ActionHandOffAskFailed:  isOfSessionInUse,
	ActionRestartOpening:    isOfSessionInUse,
	ActionRestartFailed:     isOfSessionInUse,
	ActionClosed:            anyOf(isOfSessionInUse, isLastCloseOfShownSession, isEndOfRunningSession),
	ActionReplaced:          isOfSessionInUse,
	ActionDocketOff:         anyOf(isOfSessionInUse, isStateOfRunningSession),
	ActionEnded:             anyOf(isOfSessionInUse, isLastEndOfShownSession, isEndOfRunningSession),
	ActionRemoved:           anyOf(isOfSessionInUse, settledNamedCall, isLastRemovalOfShownSession, isRemovalOfRunningSession),

	// Never applied: each new file writes its own first line and copies of the
	// notification lines still in force, and the others change nothing that is
	// kept.
	log.ActionStarted: never,
	ActionKeys:        never,
	ActionNotifyOn:    never,
	ActionNotifyOff:   never,
	ActionForgotten:   never,
	ActionFileOpened:  never,
	ActionPrioritized: never,
}

func never(*naming, log.Row) bool { return false }

func anyOf(of ...rule) rule {
	return func(n *naming, r log.Row) bool {
		return slices.ContainsFunc(of, func(holds rule) bool { return holds(n, r) })
	}
}

func isNamedCall(n *naming, r log.Row) bool { return n.calls[r.Seq] }

func isOfNamedCall(n *naming, r log.Row) bool {
	e, ok := n.state.cards[n.data[r.Seq].Card]
	return ok && n.calls[e.posted]
}

func settledNamedCall(n *naming, r log.Row) bool {
	return slices.ContainsFunc(n.settled[r.Seq], func(e *entry) bool { return n.calls[e.posted] })
}

func isClaimOfNamedSend(n *naming, r log.Row) bool {
	return n.applied[n.sentAt[n.data[r.Seq].Batch]]
}

func isNotReviewed(n *naming, r log.Row) bool { return !n.outside.Reviewed(n.data[r.Seq].ID) }

func isLastShownStatus(n *naming, r log.Row) bool {
	d := n.data[r.Seq]
	return n.lastStatus[unit{d.Project, d.Unit}] == r.Seq && n.outside.Shown(d.Project, d.Unit)
}

// isStateOfRunningSession holds for each row it takes to hold the state of a
// running session as it is.
func isStateOfRunningSession(n *naming, r log.Row) bool {
	held, ok := n.state.states[r.Session]
	return ok && (held.needs(r.Seq) || n.keptFrom[r.Seq]) && n.outside.Runs(r.Session)
}

// isLastNameOfKeptSession holds for the last name of a session that runs, or
// that another row named is about.
func isLastNameOfKeptSession(n *naming, r log.Row) bool {
	return n.state.names[r.Session].changed == r.Seq && (n.outside.Runs(r.Session) || n.hasNamedRow[r.Session])
}

// isEndOfRunningSession holds for the last end or close of a running session
// that is still shown ended.
func isEndOfRunningSession(n *naming, r log.Row) bool {
	id := n.data[r.Seq].about
	return n.state.showsEnded(id) && r.Seq == max(n.state.endedAt[id], n.closedAt[id]) && n.outside.Runs(id)
}

// isRemovalOfRunningSession holds for the removal of a running session that is
// still removed.
func isRemovalOfRunningSession(n *naming, r log.Row) bool {
	id := n.data[r.Seq].about
	seq, removed := n.state.RemovedAt(id)
	return removed && seq == r.Seq && n.outside.Runs(id)
}

// isStartNeeded goes by the token, as a successor's start is logged under its
// predecessor.
func isStartNeeded(n *naming, r log.Row) bool {
	token := n.data[r.Seq].Token
	// A start nobody has reported in from counts as running only in the file
	// being closed.
	return n.tabsNeeded[token] || !n.linkedTabs[token] && r.File == n.closing
}

func isOfSessionInUse(n *naming, r log.Row) bool { return n.inUse[n.data[r.Seq].about] }

func isLastEndOfShownSession(n *naming, r log.Row) bool {
	sess := n.state.session(r.Session)
	return sess != nil && sess.ended && n.onBoard[sess.id] && n.state.endedAt[sess.id] == r.Seq
}

// isLastCloseOfShownSession holds for the close by which the board still shows
// the session ended.
func isLastCloseOfShownSession(n *naming, r log.Row) bool {
	sess := n.state.session(n.data[r.Seq].about)
	return sess != nil && sess.ended && n.onBoard[sess.id] &&
		n.closedAt[sess.id] == r.Seq && n.state.endedAt[sess.id] < r.Seq
}

func isLastRemovalOfShownSession(n *naming, r log.Row) bool {
	sess := n.state.session(n.data[r.Seq].about)
	return sess != nil && sess.removed == r.Seq && n.onBoard[sess.id]
}

// rowData is what the rules read of a row's data, whatever its action.
type rowData struct {
	Session string   `json:"session"`
	Card    string   `json:"card"`
	Cards   []string `json:"cards"`
	Batch   string   `json:"batch"`
	Tab     string   `json:"tab"`
	Token   string   `json:"token"`
	Unit    string   `json:"unit"`
	Project string   `json:"project"`
	ID      string   `json:"id"`
	// about is the session the row is about, and changed says that it carries a
	// change id.
	about   string
	changed bool
	// keeps holds, for a session.state row, the seqs of the rows that hold its
	// message and its prompt, its own for one it does not take from another.
	keeps []int
}

type unit struct{ project, id string }

// naming is the work of choosing the rows of one closing file: the facts its
// replay gives, and the rows named so far.
type naming struct {
	closing string
	rows    []log.Row
	outside Outside
	state   *State
	// data, settled, sentAt and lastStatus are by seq, or give one: the cards a
	// row sent or withdrew, the session.sent of a batch and the last status of a
	// unit.
	data       map[int]rowData
	settled    map[int][]*entry
	sentAt     map[string]int
	lastStatus map[unit]int
	// linkedTabs holds each tab a session reported in from, tabsNeeded those a
	// session in use did and the successor's of a land under way.
	linkedTabs, tabsNeeded map[string]bool
	inUse                  map[string]bool
	// closedAt and firstLinked are the seqs of each session's last
	// session.closed row and of its first session.linked row.
	closedAt, firstLinked map[string]int
	// followed holds, by the seq of an asks.posted line, the seqs of the lines
	// that posted the cards its asks follow by id alone.
	followed map[int][]int
	// calls holds the seqs of the asks.posted lines needed, applied those of the
	// rows named, and onBoard the sessions a named call puts on the board.
	calls, applied map[int]bool
	onBoard        map[string]bool
	// keptFrom holds the seqs of the rows a named session.state row takes a
	// message or a prompt from, hasNamedRow the sessions a row named is about,
	// their names aside.
	keptFrom    map[int]bool
	hasNamedRow map[string]bool
}

// newNaming replays the rows and gathers what the rules ask of them.
func newNaming(closing string, rows []log.Row, o Outside) (*naming, error) {
	n := &naming{closing: closing, rows: rows, outside: o, state: New(),
		data: map[int]rowData{}, settled: map[int][]*entry{}, sentAt: map[string]int{}, lastStatus: map[unit]int{},
		linkedTabs: map[string]bool{}, tabsNeeded: map[string]bool{}, inUse: map[string]bool{},
		closedAt: map[string]int{}, firstLinked: map[string]int{},
		calls: map[int]bool{}, applied: map[int]bool{}, onBoard: map[string]bool{},
		followed: map[int][]int{}, keptFrom: map[int]bool{}, hasNamedRow: map[string]bool{}}
	// Only the facts matter here, and the server waits while they are read.
	n.state.texts = cardtext.New(func(string) []richtext.Block { return nil })
	linked := map[string][]string{}
	for _, r := range rows {
		d, err := n.replay(r)
		if err != nil {
			return nil, fmt.Errorf("cannot replay seq %d of %q: %w", r.Seq, r.File, err)
		}
		n.data[r.Seq] = d
		switch r.Action {
		case ActionSent:
			n.sentAt[d.Batch] = r.Seq
		case ActionStatus:
			n.lastStatus[unit{d.Project, d.Unit}] = r.Seq
		case ActionLinked:
			n.linkedTabs[d.Tab] = true
			linked[d.about] = append(linked[d.about], d.Tab)
			if _, ok := n.firstLinked[d.about]; !ok {
				n.firstLinked[d.about] = r.Seq
			}
		case ActionClosed:
			n.closedAt[d.about] = r.Seq
		}
	}
	for _, e := range n.state.cards {
		if e.follows != nil {
			n.followed[e.posted] = append(n.followed[e.posted], e.follows.posted)
		}
		if !e.outstanding() {
			n.settled[e.changed] = append(n.settled[e.changed], e)
		}
	}
	n.findSessionsInUse(linked)
	n.seedCalls()
	return n, nil
}

// replay applies the row and returns what the rules read of it.
func (n *naming) replay(r log.Row) (rowData, error) {
	if !HasRule(r.Action) {
		return rowData{}, fmt.Errorf("no rule for action %q", r.Action)
	}
	if err := n.state.Apply(r.Line); err != nil {
		return rowData{}, err
	}
	mark, err := markOf(r.Line)
	if err != nil {
		return rowData{}, err
	}
	var d rowData
	if err := json.Unmarshal(r.Data, &d); err != nil {
		return rowData{}, fmt.Errorf("data of %s is not valid: %w", r.Action, err)
	}
	d.about, d.changed = cmp.Or(d.Session, r.Session), mark.Change != ""
	if r.Action == ActionSessionState {
		held := n.state.states[r.Session]
		d.keeps = []int{held.messageSeq, held.promptSeq}
	}
	return d, nil
}

// findSessionsInUse marks each session docket started that runs and has not
// ended, or that is being landed, and the tabs it takes to show it.
func (n *naming) findSessionsInUse(linked map[string][]string) {
	for _, sess := range n.state.sessions {
		if sess.tab == "" {
			continue
		}
		// A link after an end leaves the board's mark, but the session is back.
		ended := sess.ended && max(n.state.endedAt[sess.id], n.closedAt[sess.id]) > sess.linked
		underWay := n.isLandUnderWay(sess)
		if !underWay && (ended || !n.outside.Runs(sess.id)) {
			continue
		}
		n.inUse[sess.id] = true
		for _, tab := range linked[sess.id] {
			n.tabsNeeded[tab] = true
		}
		if underWay && sess.land.next != "" {
			n.tabsNeeded[sess.land.next] = true
		}
	}
}

// isLandUnderWay holds for a typed land docket still has something to do about,
// and for one it is still typing.
func (n *naming) isLandUnderWay(sess *session) bool {
	if sess.land.typed > 0 {
		return !sess.land.over
	}
	return n.outside.Landing(sess.id)
}

// seedCalls marks the calls needed for their own sake: those of every batch not
// picked up, and that of the first card posted since a land under way, so that
// the land is still called off.
func (n *naming) seedCalls() {
	for batch, seq := range n.sentAt {
		if !n.state.batches[batch].claimed {
			n.needCalls(n.settled[seq])
		}
	}
	for _, sess := range n.state.sessions {
		if !n.inUse[sess.id] || !n.isLandUnderWay(sess) {
			continue
		}
		if i := slices.IndexFunc(sess.cards, func(e *entry) bool { return e.posted > sess.land.requested }); i >= 0 {
			n.needCall(sess.cards[i].posted)
		}
	}
}

// needCall marks the call whose asks.posted line has the seq, and the calls a
// replay of that line looks cards up in: those of the cards its asks follow by
// id alone, through a chain of any length.
func (n *naming) needCall(posted int) {
	if n.calls[posted] {
		return
	}
	n.calls[posted] = true
	for _, earlier := range n.followed[posted] {
		n.needCall(earlier)
	}
}

func (n *naming) needCalls(cards []*entry) {
	for _, e := range cards {
		n.needCall(e.posted)
	}
}

// nameRows names rows until the rules ask for no more, as a row named can make
// others needed.
func (n *naming) nameRows() {
	for more := true; more; {
		more = false
		for _, r := range n.rows {
			if !n.applied[r.Seq] && rules[r.Action](n, r) {
				n.name(r)
				more = true
			}
		}
	}
}

// name names the row and marks the calls and rows it takes to apply it as it
// was.
func (n *naming) name(r log.Row) {
	n.applied[r.Seq] = true
	d := n.data[r.Seq]
	if r.Action != ActionSessionNamed {
		n.hasNamedRow[d.about] = true
	}
	switch r.Action {
	case ActionSessionState:
		for _, seq := range d.keeps {
			n.keptFrom[seq] = true
		}
	case ActionPosted:
		n.onBoard[r.Session] = true
	case ActionWithdrawn:
		for _, id := range d.Cards {
			n.needCall(n.state.cards[id].posted)
		}
	case ActionRemoved:
		n.needCallsOpenAt(d.about, r.Seq)
		if sess := n.state.session(d.about); sess != nil && (sess.removed == 0 || n.isBeforeFirstLink(r)) {
			n.needLastCall(sess)
		}
	case ActionEnded, ActionClosed:
		if sess := n.state.session(d.about); sess != nil && (!sess.ended || n.isBeforeFirstLink(r)) {
			n.needLastCall(sess)
		}
	}
}

// isBeforeFirstLink holds for a row from before its session first reported in,
// when only a call can have put the session on the board.
func (n *naming) isBeforeFirstLink(r log.Row) bool {
	return r.Seq < n.firstLinked[n.data[r.Seq].about]
}

// needCallsOpenAt marks the calls of the cards a removal at seq left unsettled,
// without which its replay would hide the session.
func (n *naming) needCallsOpenAt(id string, seq int) {
	sess := n.state.session(id)
	if sess == nil {
		return
	}
	for _, e := range sess.cards {
		if e.posted < seq && e.changed > seq {
			n.needCall(e.posted)
		}
	}
}

// needLastCall marks the session's last call: it cleared a mark that a named
// row sets, or it puts the session on the board for a row that marks it.
func (n *naming) needLastCall(sess *session) {
	if len(sess.cards) > 0 {
		n.needCall(sess.cards[len(sess.cards)-1].posted)
	}
}

// addRow adds the row to the list of its file, the rows coming in seq order.
func addRow(named []log.Rows, r log.Row) []log.Rows {
	if len(named) == 0 || named[len(named)-1].File != r.File {
		named = append(named, log.Rows{File: r.File})
	}
	last := &named[len(named)-1]
	last.Seqs = append(last.Seqs, r.Seq)
	return named
}

// each returns the folders, each once, in the order they first come; nil for
// none.
func each(folders []string) []string {
	var once []string
	for _, folder := range folders {
		if !slices.Contains(once, folder) {
			once = append(once, folder)
		}
	}
	return once
}
