// The sessions and their landings in a projection.Set as the board puts them
// there, and the lines the tests give them.

package landing_test

import (
	"encoding/json/jsontext"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/log/projection"
	"docket/internal/logline"
	"docket/internal/session"
	"docket/internal/session/landing"
)

// state is the Landings with the Set that tells them and their sessions the
// lines.
type state struct {
	*landing.Landings

	sessions *session.Sessions
	set      *projection.Set
}

// newState returns a state with no session. The file of what the Sessions and the
// Landings keep is made up, as that of things is not of this package. It can
// answer none of the questions that ask about threads or prompts.
func newState() *state { return newStateAsking(nil) }

// newStateAsking is newState with the names of a session's outstanding threads,
// which MayLand asks for.
func newStateAsking(outstandingNames func(session string) string) *state {
	return newStateWaiting(outstandingNames, nil)
}

// newStateWaiting is newStateAsking with whether an answer or a message waits
// for a session, which Due asks.
func newStateWaiting(outstandingNames func(session string) string, promptWaits func(session string) bool) *state {
	return newStateOf(outstandingNames, noneWaits, promptWaits)
}

// newStateNotLanded is newStateAsking with what says that branches of a session
// wait, which MayLand asks for.
func newStateNotLanded(outstandingNames, notLanded func(session string) string) *state {
	return newStateOf(outstandingNames, notLanded, nil)
}

// noneWaits is the notLanded of sessions with no branch that waits.
func noneWaits(string) string { return "" }

func newStateOf(outstandingNames, notLanded func(session string) string, promptWaits func(session string) bool) *state {
	var landings *landing.Landings
	sessions := session.New(func() []string { return landings.TabLabels() }, nil)
	landings = landing.New(sessions, outstandingNames, nil, notLanded, promptWaits)
	file := &projection.File{Name: "sessions", Format: 4}
	fillIn := func(l log.Line) (log.Line, error) {
		_, err := logline.ReadMark(l)
		return l, err
	}
	return &state{Landings: landings, sessions: sessions,
		set: projection.New(fillIn, sessions.Projection(file), landings.Projection(file))}
}

func (s *state) Apply(l log.Line) error { return s.set.Apply(l) }

func line(seq int, session, action, data string) log.Line {
	return log.Line{Seq: seq, Session: session, Action: action, Data: jsontext.Value(data)}
}

func apply(t *testing.T, lines ...log.Line) *state {
	t.Helper()
	s := newState()
	for _, l := range lines {
		require.NoError(t, s.Apply(l), "expected line %d to apply", l.Seq)
	}
	return s
}

// numbered gives each line its place as its seq.
func numbered(lines ...log.Line) []log.Line {
	for i := range lines {
		lines[i].Seq = i + 1
	}
	return lines
}

const briefing = "the server story; the docs carry on"

func posted(seq int, session, source, asks string) log.Line {
	return line(seq, session, "asks.posted", `{"project":"/work/shop","source":"`+source+`","briefing":"`+briefing+`","asks":`+asks+`}`)
}

func ask(id, question string) string {
	return `{"id":"` + id + `","question":"` + question + `","options":["8080","9090"],` +
		`"recommendation":"Use 8080","why":"It is free on every machine.",` +
		`"details":[{"title":"Today","body":"We log everything at info."}]}`
}

// asked is a call of session posting the cards.
func asked(seq int, session string, cards ...string) log.Line {
	asks := make([]string, len(cards))
	for i, id := range cards {
		asks[i] = ask(id, "Which port?")
	}
	return posted(seq, session, "story-1", "["+strings.Join(asks, ",")+"]")
}

// plain is a line of the session whose data says nothing.
func plain(seq int, session, action string) log.Line {
	return line(seq, session, action, `{}`)
}

// opened is a tab docket opened under tabLabel, logged under the id by.
func opened(seq int, by, tabLabel string) log.Line {
	return line(seq, by, logline.ActionStarted, `{"token":"`+tabLabel+`","window":"window:w1","project":"shop","dir":"/work/shop","mode":"auto","prompt":"Build it"}`)
}

func linked(seq int, session, tabLabel string) log.Line {
	return line(seq, session, logline.ActionLinked, `{"tab":"`+tabLabel+`"}`)
}

func requested(seq int, session string) log.Line {
	return plain(seq, session, logline.ActionLandRequested)
}

func typed(seq int, session string) log.Line { return plain(seq, session, logline.ActionLandTyped) }

func complete(seq int, session, handOff string) log.Line {
	return line(seq, session, logline.ActionHandOffComplete, `{"handoff":"`+handOff+`"}`)
}

func opening(seq int, session, tabLabel string) log.Line {
	return line(seq, session, logline.ActionRestartOpening, `{"tab":"`+tabLabel+`"}`)
}

// typedLanding is a tab docket opened for the session, which it has asked to
// land and typed into.
func typedLanding(session string) []log.Line {
	return []log.Line{opened(0, "p1", "dk-1"), linked(0, session, "dk-1"), requested(0, session), typed(0, session)}
}

// handingIn is the session handing in the branch of the shop.
func handingIn(seq int, session, branch string) log.Line {
	return line(seq, session, logline.ActionMergeRequested, `{"project":"/work/shop","branch":"`+branch+`","commit":"1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a0b"}`)
}
