// The threads in a projection.Set as the board puts them there, and the lines
// the tests give them.

package thread_test

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/log/projection"
	"docket/internal/logline"
	"docket/internal/thread"
)

// state is the Threads with the Set that tells them the lines.
type state struct {
	*thread.Threads

	set *projection.Set
}

// keptFile is the made-up state file of the kept threads.
type keptFile struct {
	LastCard int
	Threads  map[string][]thread.Kept
}

// newState returns a state with no threads. A session is on the board while it
// has kept threads.
func newState() *state {
	var threads *thread.Threads
	threads = thread.New(func(session string) bool {
		_, bySession := threads.Part()
		return len(bySession[session]) > 0
	})
	joined := func() any {
		last, bySession := threads.Part()
		return &keptFile{LastCard: last, Threads: bySession}
	}
	file := &projection.File{Name: "sessions", Format: 4, Join: joined,
		Empty: func() any { return &keptFile{Threads: map[string][]thread.Kept{}} },
		Deal: func(read any) {
			if f, ok := read.(*keptFile); ok {
				threads.SetPart(f.LastCard, f.Threads)
			}
		}}
	ofLogFile, kept := threads.Projections(file)
	fillIn := func(l log.Line) (log.Line, error) {
		if _, err := logline.ReadMark(l); err != nil {
			return log.Line{}, err
		}
		return threads.FillIn(l)
	}
	return &state{Threads: threads, set: projection.New(fillIn, ofLogFile, kept)}
}

func (s *state) Check(l log.Line) error { return s.set.Check(l) }

func (s *state) Apply(l log.Line) error {
	if err := s.set.Apply(l); err != nil {
		return err
	}
	s.ForgetRendered()
	return nil
}

func (s *state) Set() *projection.Set { return s.set }

// sessions is the id of each session with kept threads, sorted.
func (s *state) sessions() []string {
	_, bySession := s.Part()
	return slices.Sorted(maps.Keys(bySession))
}

// cards is the cards changed after seq, session by session.
func (s *state) cards(seq int) []thread.Card {
	var cards []thread.Card
	for _, id := range s.sessions() {
		cards = append(cards, s.ChangedSince(id, seq)...)
	}
	return cards
}

// view is the seq of the last line applied and every card.
type view struct {
	Seq   int
	Cards []thread.Card
}

func (s *state) view() view { return view{Seq: s.set.Seq(), Cards: s.cards(0)} }

// stack is a session and its cards, as "<id>:<status>".
type stack struct {
	session string
	cards   []string
}

func stacks(s *state) []stack {
	got := []stack{}
	for _, id := range s.sessions() {
		one := stack{session: id, cards: []string{}}
		for _, c := range s.ChangedSince(id, 0) {
			one.cards = append(one.cards, c.ID+":"+c.Status)
		}
		got = append(got, one)
	}
	return got
}

func apply(t *testing.T, lines ...log.Line) *state {
	t.Helper()
	s := newState()
	for _, l := range lines {
		require.NoError(t, s.Apply(l), "expected line %d to apply", l.Seq)
	}
	return s
}

// texts is the text of each state file as the threads are.
func texts(t *testing.T, s *state) map[string][]byte {
	t.Helper()
	got := map[string][]byte{}
	for _, file := range s.Set().Files() {
		text, err := file.Text()
		require.NoError(t, err, "expected %s to encode", file.Name)
		got[file.Name] = text
	}
	return got
}

// begun is the state a start gives on the state files and the lines.
func begun(t *testing.T, files map[string][]byte, lines []log.Line) *state {
	t.Helper()
	s := newState()
	usable, damaged, err := s.Set().Load(files, 0, lines[len(lines)-1].Seq)
	require.NoError(t, err, "expected the state files to be read")
	require.True(t, usable, "expected the state files to be usable")
	require.Empty(t, damaged, "expected no state file to be damaged")
	for _, l := range lines {
		require.NoError(t, s.Apply(l), "expected line %d, %s, to apply on a start", l.Seq, l.Action)
	}
	return s
}

func line(seq int, session, action, data string) log.Line {
	return log.Line{Seq: seq, Session: session, Action: action, Data: json.RawMessage(data)}
}

const briefing = "the server story; the docs carry on"

func posted(seq int, session, source, asks string) log.Line {
	return line(seq, session, "asks.posted", `{"project":"/work/shop","source":"`+source+`","briefing":"`+briefing+`","asks":`+asks+`}`)
}

func answered(seq int, card, answer string) log.Line {
	return line(seq, "p1", "card.answered", `{"card":"`+card+`","answer":"`+answer+`"}`)
}

func later(seq int, card string) log.Line {
	return line(seq, "p1", "card.later", `{"card":"`+card+`"}`)
}

func sent(seq int, session, batch string) log.Line {
	return line(seq, "p1", "session.sent", `{"session":"`+session+`","batch":"`+batch+`"}`)
}

func claimed(seq int, session, batch string) log.Line {
	return line(seq, session, "batch.claimed", `{"batch":"`+batch+`"}`)
}

func ask(id, question string) string {
	return `{"id":"` + id + `","question":"` + question + `","options":["8080","9090"],` +
		`"recommendation":"Use 8080","why":"It is free on every machine.",` +
		`"details":[{"title":"Today","body":"We log everything at info."}]}`
}

func undone(seq int, card string) log.Line {
	return line(seq, "p1", logline.ActionUndone, `{"card":"`+card+`"}`)
}

func withdrawn(seq int, session, cards string) log.Line {
	return line(seq, session, logline.ActionWithdrawn, `{"cards":`+cards+`}`)
}

// askPosted is an asks.posted line of one card: fields are the members of its
// data that say its format and kind, extra more members of its ask.
func askPosted(seq int, card, fields, extra string) log.Line {
	return line(seq, "s1", logline.ActionPosted, `{`+fields+`,"project":"/work/shop","source":"story-1","briefing":"b","asks":[`+
		`{"id":"`+card+`","question":"q","options":["8080","9090"],"recommendation":"r","why":"w","details":[]`+extra+`}]}`)
}

// asked is a call of session posting the cards.
func asked(seq int, session string, cards ...string) log.Line {
	asks := make([]string, len(cards))
	for i, id := range cards {
		asks[i] = ask(id, "Which port?")
	}
	return posted(seq, session, "story-1", "["+strings.Join(asks, ",")+"]")
}
