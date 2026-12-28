package thread

import (
	"fmt"
	"slices"
	"strings"

	"docket/internal/log"
	"docket/internal/logline"
	"docket/internal/thread/internal/cardtext"
)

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

// undoStep is a card's status and answer from before a pick or a park, kept so
// the change can be undone.
type undoStep struct {
	card   *entry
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
	currentCards

	// texts renders the asks.posted lines planned and keeps the last one's
	// trees, so that Apply of a line Check just planned does not render it
	// again. Whoever holds the Threads calls ForgetRendered once the line is
	// applied.
	texts *cardtext.Renderer
	// onBoard reports whether the board holds the session, settledEarlier returns
	// the session's card settled in an earlier log file, nil for none, and given
	// reports whether the card id has been given.
	onBoard        func(session string) bool
	settledEarlier func(session, id string) *Kept
	given          func(id string) bool
}

// currentCards is what current knows. No state file holds it: its projection
// Holds it, for CheckSame to compare.
type currentCards struct {
	// cards holds the cards posted in it, by id, and asked holds them in the order
	// they were posted.
	cards   map[string]*entry
	asked   []*entry
	changes []undoStep
}

func newCurrent() current {
	return current{currentCards: newCurrentCards(), texts: newRenderer()}
}

func newCurrentCards() currentCards { return currentCards{cards: map[string]*entry{}} }

// LastChange returns the id of the card whose pick or park an undo would take
// back.
func (c *current) LastChange() (string, bool) {
	if len(c.changes) == 0 {
		return "", false
	}
	return c.changes[len(c.changes)-1].card.card.ID, true
}

// Open returns copies of the session's cards that are neither sent nor
// withdrawn, in the order they were posted, never nil.
func (c *current) Open(session string) []Card {
	return c.cardsOf(session, (*entry).outstanding)
}

// ChangedSince returns copies of the session's cards that a line after seq
// changed, or that quote a card so changed, whatever their status, in the order
// they were posted, never nil.
func (c *current) ChangedSince(session string, seq int) []Card {
	return c.cardsOf(session, func(e *entry) bool { return e.changedAfter(seq) })
}

// ForgetRendered drops the trees kept of the last asks.posted line planned. The
// holder of the Threads calls it once a line has been applied.
func (c *current) ForgetRendered() { c.texts.Forget() }

// cardsOf returns copies of the cards of the session that keep picks, never nil.
func (c *current) cardsOf(session string, keep func(*entry) bool) []Card {
	cards := []Card{}
	for _, e := range c.asked {
		if e.session == session && keep(e) {
			cards = append(cards, e.cardCopy())
		}
	}
	return cards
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
func (c *current) Card(id string) (Card, bool) {
	e, ok := c.cards[id]
	if !ok {
		return Card{}, false
	}
	return e.cardCopy(), true
}

// planPosted takes an asks.posted line for the cards.
func (c *current) planPosted(l log.Line) (func(), error) {
	d, err := logline.ReadPosted(l)
	if err != nil {
		return nil, err
	}
	followed, err := c.followedCards(l.Session, d.Asks)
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
	e, err := c.unsentCard(d.Card)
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
	e, err := c.unsentCard(d.Card)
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
	last, ok := c.LastChange()
	if !ok {
		return nil, log.Refuse(log.Conflict, "nothing to undo")
	}
	if last != d.Card {
		return nil, log.Refuse(log.Conflict, "thread %s is not the last change; %s is", d.Card, last)
	}
	return func() { c.undo(l.Seq) }, nil
}

// planSent takes a session.sent line for the cards.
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

// planWithdrawn takes a cards.withdrawn line for the cards.
func (c *current) planWithdrawn(l log.Line) (func(), error) {
	var d logline.Withdrawn
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	withdrawing, err := c.withdrawable(l.Session, d.Cards)
	if err != nil {
		return nil, err
	}
	return func() { c.settle(withdrawing, "withdrawn", l.Seq) }, nil
}

// planCardsRemoved takes a session.removed line for the cards: it withdraws those
// named that are neither sent nor withdrawn, every such card when none is named.
func (c *current) planCardsRemoved(l log.Line) (func(), error) {
	var d logline.Removed
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	withdrawing := c.outstandingCards(d.Session)
	if d.Cards != nil {
		withdrawing = slices.DeleteFunc(withdrawing, func(e *entry) bool { return !slices.Contains(d.Cards, e.card.ID) })
	}
	return func() { c.settle(withdrawing, "withdrawn", l.Seq) }, nil
}

// planOpened takes a log.opened line, which starts a log file, for the cards.
// Those of the file before it are all settled, so none is held.
func (c *current) planOpened(l log.Line) (func(), error) {
	if !c.IsEmpty() {
		return nil, log.Refuse(log.Conflict, "%s with a thread neither sent nor withdrawn", l.Action)
	}
	return func() { c.currentCards = newCurrentCards() }, nil
}

// withdrawable returns the cards named, or the refusal for the first one that
// is unknown, named twice, another session's, sent or withdrawn. The refusal
// of a sent card gives its answer as the session was sent it.
func (c *current) withdrawable(session string, ids []string) ([]*entry, error) {
	if len(ids) == 0 {
		return nil, log.Refuse(log.Invalid, "withdraw needs at least one thread")
	}
	var cards []*entry
	for _, id := range ids {
		if t := c.settled(session, id); t != nil {
			return nil, refuseSettled(*t)
		}
		e, err := c.ownCard(session, id)
		if err != nil {
			return nil, err
		}
		switch {
		case slices.Contains(cards, e):
			return nil, log.Refuse(log.Invalid, "thread %s is named twice", id)
		case !e.outstanding():
			return nil, refuseSettled(Kept{ID: id, Reply: Reply(e.card), Settled: e.card.Status})
		}
		cards = append(cards, e)
	}
	return cards, nil
}

// refuseSettled is the refusal to withdraw a card already sent or withdrawn.
func refuseSettled(c Kept) error {
	if c.Settled == "withdrawn" {
		return log.Refuse(log.Conflict, "thread %s was already withdrawn", c.ID)
	}
	return log.Refuse(log.Conflict, "thread %s was already answered: %s", c.ID, c.Reply)
}

// settled returns the session's card settled in an earlier log file, nil for any
// other. One of the current file is not looked for: after a start sessions.json may
// hold it settled by a line not told here yet.
func (c *current) settled(session, id string) *Kept {
	if c.cards[id] != nil {
		return nil
	}
	return c.settledEarlier(session, id)
}

// notHeld is the refusal for a card the board does not hold: one whose number
// was given before is gone, any other is unknown.
func (c *current) notHeld(id string) error {
	if c.given(id) {
		return log.Refuse(log.Conflict, "thread %s was already sent or withdrawn", id)
	}
	return log.Refuse(log.NotFound, "unknown thread %s", id)
}

// ownCard returns the card, or the refusal for one that is unknown or another
// session's.
func (c *current) ownCard(session, id string) (*entry, error) {
	e, ok := c.cards[id]
	switch {
	case !ok:
		return nil, c.notHeld(id)
	case e.session != session:
		return nil, log.Refuse(log.Conflict, "thread %s was posted by another session", id)
	}
	return e, nil
}

// unsentCard returns the card, or the refusal for one that is unknown, sent or
// withdrawn.
func (c *current) unsentCard(id string) (*entry, error) {
	e, ok := c.cards[id]
	switch {
	case !ok:
		return nil, c.notHeld(id)
	case e.card.Status == "sent":
		return nil, log.Refuse(log.Conflict, "thread %s already sent", id)
	case e.card.Status == "withdrawn":
		return nil, log.Refuse(log.Conflict, "thread %s was withdrawn", id)
	}
	return e, nil
}

// post adds the cards of the call, with the trees rendered and the cards they
// follow found beforehand.
func (c *current) post(l log.Line, d logline.Posted, docs cardtext.Docs, followed []*entry) {
	for i, a := range d.Asks {
		card := postedCard(d, a, docs.Briefing, docs.Asks[i])
		card.Status = "open"
		e := &entry{session: l.Session, changed: l.Seq, follows: followed[i], card: card}
		c.asked = append(c.asked, e)
		c.cards[a.ID] = e
	}
}

// change sets the card's status and answer, as of the line at seq, remembering what
// they were.
func (c *current) change(e *entry, status, answer string, seq int) {
	c.changes = append(c.changes, undoStep{card: e, status: e.card.Status, answer: e.card.Answer})
	e.card.Status, e.card.Answer = status, answer
	e.changed = seq
}

// undo restores the card of the last change to what it was before, as of the line at
// seq.
func (c *current) undo(seq int) {
	last := c.changes[len(c.changes)-1]
	c.changes = c.changes[:len(c.changes)-1]
	last.card.card.Status, last.card.card.Answer = last.status, last.answer
	last.card.changed = seq
}

// settle marks the cards sent or withdrawn, as of the line at seq, and forgets their
// undo entries.
func (c *current) settle(cards []*entry, status string, seq int) {
	c.changes = slices.DeleteFunc(c.changes, func(p undoStep) bool { return slices.Contains(cards, p.card) })
	for _, e := range cards {
		e.card.Status = status
		e.changed = seq
	}
}

// IsEmpty reports whether every card is sent or withdrawn. A parked card and an
// answered one not sent are neither.
func (c *current) IsEmpty() bool {
	for _, e := range c.cards {
		if e.outstanding() {
			return false
		}
	}
	return true
}

// outstanding reports whether the card is neither sent nor withdrawn.
func (e *entry) outstanding() bool {
	return e.card.Status != "sent" && e.card.Status != "withdrawn"
}

// outstandingCards returns, in posting order, the outstanding cards of the
// session.
func (c *current) outstandingCards(id string) []*entry {
	var cards []*entry
	for _, e := range c.asked {
		if e.session == id && e.outstanding() {
			cards = append(cards, e)
		}
	}
	return cards
}

// HasOutstanding reports whether the session has an outstanding card.
func (c *current) HasOutstanding(id string) bool { return len(c.outstandingCards(id)) > 0 }

// OutstandingNames names each outstanding card of the session, as in "c1 (open),
// c2 (later)", for a refusal to give; "" when it has none.
func (c *current) OutstandingNames(id string) string {
	var names []string
	for _, e := range c.outstandingCards(id) {
		names = append(names, fmt.Sprintf("%s (%s)", e.card.ID, e.card.Status))
	}
	return strings.Join(names, ", ")
}
