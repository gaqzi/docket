// The sessions and the prompts in a projection.Set as the board puts them there,
// and the lines the tests give them.

package session_test

import (
	"encoding/json/jsontext"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/log/projection"
	"docket/internal/logline"
	"docket/internal/session"
)

// state is the Sessions and the Prompts with the Set that tells them the lines.
type state struct {
	*session.Sessions

	Prompts *session.Prompts

	set *projection.Set
}

// newState returns a state with no session, whose landings name no tab. The file
// of what the Sessions keep is made up, as that of things is not of this package.
func newState() *state {
	sessions := session.New(func() []string { return nil }, nil)
	prompts := session.NewPrompts(nil)
	file := &projection.File{Name: "sessions", Format: 4}
	fillIn := func(l log.Line) (log.Line, error) {
		_, err := logline.ReadMark(l)
		return l, err
	}
	return &state{Sessions: sessions, Prompts: prompts,
		set: projection.New(fillIn, prompts.Projection(), sessions.Projection(file))}
}

func (s *state) Check(l log.Line) error { return s.set.Check(l) }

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

// applyNext applies the lines to s, each with the seq after the one before.
func applyNext(t *testing.T, s *state, lines ...log.Line) {
	t.Helper()
	for _, l := range lines {
		l.Seq = s.set.Seq() + 1
		require.NoError(t, s.Apply(l), "expected line %d, %s, to apply", l.Seq, l.Action)
	}
}

func said(seq int, session, data string) log.Line {
	return line(seq, session, logline.ActionSessionState, data)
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
