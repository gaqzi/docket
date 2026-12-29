package thread

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"docket/internal/log"
	"docket/internal/logline"
	"docket/internal/thread/internal/cardtext"
)

type entry struct {
	view View
	// session is the id of the session that posted it.
	session string
	// changed is the seq of the last line that changed the thread.
	changed int
	// follows is the thread this one quotes as it now stands, nil when it follows
	// none or view.Follows holds the quote its line logged.
	follows *entry
}

// undoStep is a thread's status and answer from before a pick or a park, kept so
// the change can be undone.
type undoStep struct {
	entry  *entry
	status string
	answer string
}

// current is the threads of the current log file, with what their rules ask of
// sessions.json, the state file that keeps each session and, as a part of it,
// its threads.
//
// After a start the two are not equally far: these are read from the first line of
// the log file, while sessions.json may stand at its last. So no plan of a part of
// sessions.json asks these threads. The other way there are the three questions
// below, and their answers cannot change what a line does when it is told again:
// nothing leaves sessions.json but by lines at the start of a log file, before its
// threads, and a thread of the current file is never looked for among the kept ones.
type current struct {
	currentEntries

	// texts renders the asks.posted lines planned and keeps the last one's
	// trees, so that Apply of a line Check just planned does not render it
	// again. Whoever holds the Threads calls ForgetRendered once the line is
	// applied.
	texts *cardtext.Renderer
	// onBoard reports whether the board holds the session, settledEarlier returns
	// the session's thread settled in an earlier log file, nil for none, and given
	// reports whether the thread id has been given.
	onBoard        func(session string) bool
	settledEarlier func(session, id string) *Kept
	given          func(id string) bool
}

// currentEntries is what current knows. No state file holds it: its projection
// Holds it, for CheckSame to compare.
type currentEntries struct {
	// entries holds the entries posted in it, by id, and asked holds them in the order
	// they were posted.
	entries map[string]*entry
	asked   []*entry
	changes []undoStep
}

func newCurrent() current {
	return current{currentEntries: newCurrentEntries(), texts: newRenderer()}
}

func newCurrentEntries() currentEntries { return currentEntries{entries: map[string]*entry{}} }

// LastChange returns the id of the thread whose pick or park an undo would take
// back.
func (c *current) LastChange() (string, bool) {
	if len(c.changes) == 0 {
		return "", false
	}
	return c.changes[len(c.changes)-1].entry.view.ID, true
}

// ToUndo returns the id of the thread an undo takes back: named, or the thread of
// the last change when named is empty. With nothing to undo it returns a Conflict
// refusal, also when a thread is named. It does not check that a named thread is
// the last change; the card.undone line is refused then. It is not safe for
// concurrent use: the caller holds the lock.
func (c *current) ToUndo(named string) (string, error) {
	last, ok := c.LastChange()
	if !ok {
		return "", log.Refuse(log.Conflict, "nothing to undo")
	}
	return cmp.Or(named, last), nil
}

// Stack returns copies of the session's threads that are neither sent nor
// withdrawn, in the order they were posted, never nil.
func (c *current) Stack(session string) []View {
	return c.viewsOf(session, (*entry).outstanding)
}

// ChangedSince returns copies of the session's threads that a line after seq
// changed, or that quote a thread so changed, whatever their status, in the order
// they were posted, never nil.
func (c *current) ChangedSince(session string, seq int) []View {
	return c.viewsOf(session, func(e *entry) bool { return e.changedAfter(seq) })
}

// ForgetRendered drops the trees kept of the last asks.posted line planned. The
// holder of the Threads calls it once a line has been applied.
func (c *current) ForgetRendered() { c.texts.Forget() }

// viewsOf returns copies of the threads of the session that keep picks, never nil.
func (c *current) viewsOf(session string, keep func(*entry) bool) []View {
	views := []View{}
	for _, e := range c.asked {
		if e.session == session && keep(e) {
			views = append(views, e.viewCopy())
		}
	}
	return views
}

// viewCopy is the thread with its own lists of options and details.
func (e *entry) viewCopy() View {
	v := e.view
	v.Options = slices.Clone(v.Options)
	v.Details = append([]Detail{}, v.Details...)
	v.Follows = e.quote()
	return v
}

// View returns a copy of the thread with the id, whatever its status, and
// whether the state holds it.
func (c *current) View(id string) (View, bool) {
	e, ok := c.entries[id]
	if !ok {
		return View{}, false
	}
	return e.viewCopy(), true
}

// planPosted takes an asks.posted line for the threads.
func (c *current) planPosted(l log.Line) (func(), error) {
	d, err := logline.ReadPosted(l)
	if err != nil {
		return nil, err
	}
	followed, err := c.followedEntries(l.Session, d.Asks)
	if err != nil {
		return nil, err
	}
	docs := c.texts.Render(cardtext.Line{Session: l.Session, Action: l.Action, Data: string(l.Data)}, postedTexts(d))
	return func() { c.post(l, d, docs, followed) }, nil
}

func (c *current) planAnswered(l log.Line) (func(), error) {
	var d logline.Answered
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	if d.Answer == "" {
		return nil, log.Refuse(log.Invalid, "answer is empty")
	}
	e, err := c.unsentEntry(d.Thread)
	if err != nil {
		return nil, err
	}
	return func() { c.change(e, "answered", d.Answer, l.Seq) }, nil
}

func (c *current) planParked(l log.Line) (func(), error) {
	var d logline.Parked
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	e, err := c.unsentEntry(d.Thread)
	if err != nil {
		return nil, err
	}
	return func() { c.change(e, "later", "", l.Seq) }, nil
}

func (c *current) planUndone(l log.Line) (func(), error) {
	var d logline.Undone
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	last, err := c.ToUndo("")
	if err != nil {
		return nil, err
	}
	if last != d.Thread {
		return nil, log.Refuse(log.Conflict, "thread %s is not the last change; %s is", d.Thread, last)
	}
	return func() { c.undo(l.Seq) }, nil
}

// planSent takes a session.sent line for the threads.
func (c *current) planSent(l log.Line) (func(), error) {
	d, err := logline.ReadSent(l)
	if err != nil {
		return nil, err
	}
	if !c.onBoard(d.Session) {
		return nil, log.Refuse(log.NotFound, "unknown session %s", d.Session)
	}
	if len(d.Answers) == 0 {
		return nil, log.Refuse(log.Conflict, "nothing to send")
	}
	return func() { c.settle(c.answered(d.Session), "sent", l.Seq) }, nil
}

// planWithdrawn takes a cards.withdrawn line for the threads.
func (c *current) planWithdrawn(l log.Line) (func(), error) {
	var d logline.Withdrawn
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	withdrawing, err := c.withdrawable(l.Session, d.Threads)
	if err != nil {
		return nil, err
	}
	return func() { c.settle(withdrawing, "withdrawn", l.Seq) }, nil
}

// planRemoved takes a session.removed line for the threads: it withdraws those
// named that are neither sent nor withdrawn, every such thread when none is named.
func (c *current) planRemoved(l log.Line) (func(), error) {
	var d logline.Removed
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	withdrawing := c.outstandingEntries(d.Session)
	if d.Threads != nil {
		withdrawing = slices.DeleteFunc(withdrawing, func(e *entry) bool { return !slices.Contains(d.Threads, e.view.ID) })
	}
	return func() { c.settle(withdrawing, "withdrawn", l.Seq) }, nil
}

// planOpened takes a log.opened line, which starts a log file, for the threads.
// Those of the file before it are all settled, so none is held.
func (c *current) planOpened(l log.Line) (func(), error) {
	if !c.IsEmpty() {
		return nil, log.Refuse(log.Conflict, "%s with a thread neither sent nor withdrawn", l.Action)
	}
	return func() { c.currentEntries = newCurrentEntries() }, nil
}

// withdrawable returns the threads named, or the refusal for the first one that
// is unknown, named twice, another session's, sent or withdrawn. The refusal
// of a sent thread gives its answer as the session was sent it.
func (c *current) withdrawable(session string, ids []string) ([]*entry, error) {
	if len(ids) == 0 {
		return nil, log.Refuse(log.Invalid, "withdraw needs at least one thread")
	}
	var entries []*entry
	for _, id := range ids {
		if t := c.settled(session, id); t != nil {
			return nil, refuseSettled(*t)
		}
		e, err := c.ownEntry(session, id)
		if err != nil {
			return nil, err
		}
		switch {
		case slices.Contains(entries, e):
			return nil, log.Refuse(log.Invalid, "thread %s is named twice", id)
		case !e.outstanding():
			return nil, refuseSettled(Kept{ID: id, Reply: Reply(e.view), Settled: e.view.Status})
		}
		entries = append(entries, e)
	}
	return entries, nil
}

// refuseSettled is the refusal to withdraw a thread already sent or withdrawn.
func refuseSettled(c Kept) error {
	if c.Settled == "withdrawn" {
		return log.Refuse(log.Conflict, "thread %s was already withdrawn", c.ID)
	}
	return log.Refuse(log.Conflict, "thread %s was already answered: %s", c.ID, c.Reply)
}

// settled returns the session's thread settled in an earlier log file, nil for any
// other. One of the current file is not looked for: after a start sessions.json may
// hold it settled by a line not told here yet.
func (c *current) settled(session, id string) *Kept {
	if c.entries[id] != nil {
		return nil
	}
	return c.settledEarlier(session, id)
}

// notHeld is the refusal for a thread the board does not hold: one whose number
// was given before is gone, any other is unknown.
func (c *current) notHeld(id string) error {
	if c.given(id) {
		return log.Refuse(log.Conflict, "thread %s was already sent or withdrawn", id)
	}
	return log.Refuse(log.NotFound, "unknown thread %s", id)
}

// ownEntry returns the thread, or the refusal for one that is unknown or another
// session's.
func (c *current) ownEntry(session, id string) (*entry, error) {
	e, ok := c.entries[id]
	switch {
	case !ok:
		return nil, c.notHeld(id)
	case e.session != session:
		return nil, log.Refuse(log.Conflict, "thread %s was posted by another session", id)
	}
	return e, nil
}

// unsentEntry returns the thread, or the refusal for one that is unknown, sent or
// withdrawn.
func (c *current) unsentEntry(id string) (*entry, error) {
	e, ok := c.entries[id]
	switch {
	case !ok:
		return nil, c.notHeld(id)
	case e.view.Status == "sent":
		return nil, log.Refuse(log.Conflict, "thread %s already sent", id)
	case e.view.Status == "withdrawn":
		return nil, log.Refuse(log.Conflict, "thread %s was withdrawn", id)
	}
	return e, nil
}

// post adds the threads of the call, with the trees rendered and the threads they
// follow found beforehand.
func (c *current) post(l log.Line, d logline.Posted, docs cardtext.Docs, followed []*entry) {
	for i, a := range d.Asks {
		view := postedView(d, a, docs.Briefing, docs.Asks[i])
		view.Status = "open"
		e := &entry{session: l.Session, changed: l.Seq, follows: followed[i], view: view}
		c.asked = append(c.asked, e)
		c.entries[a.ID] = e
	}
}

// change sets the thread's status and answer, as of the line at seq, remembering what
// they were.
func (c *current) change(e *entry, status, answer string, seq int) {
	c.changes = append(c.changes, undoStep{entry: e, status: e.view.Status, answer: e.view.Answer})
	e.view.Status, e.view.Answer = status, answer
	e.changed = seq
}

// undo restores the thread of the last change to what it was before, as of the line at
// seq.
func (c *current) undo(seq int) {
	last := c.changes[len(c.changes)-1]
	c.changes = c.changes[:len(c.changes)-1]
	last.entry.view.Status, last.entry.view.Answer = last.status, last.answer
	last.entry.changed = seq
}

// settle marks the threads sent or withdrawn, as of the line at seq, and forgets their
// undo entries.
func (c *current) settle(entries []*entry, status string, seq int) {
	c.changes = slices.DeleteFunc(c.changes, func(p undoStep) bool { return slices.Contains(entries, p.entry) })
	for _, e := range entries {
		e.view.Status = status
		e.changed = seq
	}
}

// IsEmpty reports whether every thread is sent or withdrawn. A parked thread and an
// answered one not sent are neither.
func (c *current) IsEmpty() bool {
	for _, e := range c.entries {
		if e.outstanding() {
			return false
		}
	}
	return true
}

// outstanding reports whether the thread is neither sent nor withdrawn.
func (e *entry) outstanding() bool {
	return e.view.Status != "sent" && e.view.Status != "withdrawn"
}

// outstandingEntries returns, in posting order, the outstanding threads of the
// session.
func (c *current) outstandingEntries(id string) []*entry {
	var entries []*entry
	for _, e := range c.asked {
		if e.session == id && e.outstanding() {
			entries = append(entries, e)
		}
	}
	return entries
}

// HasOutstanding reports whether the session has an outstanding thread.
func (c *current) HasOutstanding(id string) bool { return len(c.outstandingEntries(id)) > 0 }

// OutstandingNames names each outstanding thread of the session, as in "c1 (open),
// c2 (later)", for a refusal to give; "" when it has none.
func (c *current) OutstandingNames(id string) string {
	var names []string
	for _, e := range c.outstandingEntries(id) {
		names = append(names, fmt.Sprintf("%s (%s)", e.view.ID, e.view.Status))
	}
	return strings.Join(names, ", ")
}
