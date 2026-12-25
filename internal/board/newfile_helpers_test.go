package board_test

import (
	"cmp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/board"
	"docket/internal/log"
)

// closingName is the name the file under test is closed under, earlierName and
// olderName those of files before it.
const (
	olderName   = "log-2026-03-09.jsonl"
	earlierName = "log-2026-03-10.jsonl"
	closingName = "log-2026-03-11.jsonl"
)

// outside lists what is true outside the log; all else is false.
type outside struct {
	runs, landing, reviewed []string
	shown                   [][2]string
	projects                []string
}

func (o outside) board() board.Outside {
	return board.Outside{
		Runs:     func(session string) bool { return slices.Contains(o.runs, session) },
		Landing:  func(session string) bool { return slices.Contains(o.landing, session) },
		Shown:    func(project, unit string) bool { return slices.Contains(o.shown, [2]string{project, unit}) },
		Reviewed: func(report string) bool { return slices.Contains(o.reviewed, report) },
		Projects: o.projects,
	}
}

// nextFile returns the first line's data for the file that follows c, the state
// a replay of the whole of c builds, and the state the named rows build: those
// to apply applied in seq order to an empty one, those of repeats remembered.
func nextFile(t *testing.T, c board.Closing, o outside) (got log.Started, whole, replayed *board.State) {
	t.Helper()
	got, err := board.NextFile(c, o.board())
	require.NoError(t, err, "expected NextFile to name the rows")

	rows := slices.Clone(c.Applied)
	for _, l := range c.Lines {
		rows = append(rows, log.Row{File: c.Name, Line: l})
	}
	whole = board.New()
	for _, row := range rows {
		require.NoError(t, whole.Apply(row.Line), "expected seq %d of the closing file to apply", row.Seq)
	}
	replayed = board.New()
	for _, row := range namedRows(t, rows, got.Apply) {
		require.NoError(t, replayed.Apply(row.Line), "expected the named seq %d to apply", row.Seq)
	}
	for _, row := range namedRows(t, rows, got.Repeats) {
		require.NoError(t, replayed.Remember(row.Line), "expected the named seq %d to be remembered", row.Seq)
	}
	return got, whole, replayed
}

// namedRows returns the rows named, in seq order.
func namedRows(t *testing.T, rows []log.Row, named []log.Rows) []log.Row {
	t.Helper()
	var found []log.Row
	for _, of := range named {
		for _, seq := range of.Seqs {
			i := slices.IndexFunc(rows, func(r log.Row) bool { return r.File == of.File && r.Seq == seq })
			require.GreaterOrEqual(t, i, 0, "expected %s to hold seq %d", of.File, seq)
			found = append(found, rows[i])
		}
	}
	slices.SortFunc(found, func(a, b log.Row) int { return cmp.Compare(a.Seq, b.Seq) })
	return found
}

// held is what a state shows of one session.
type held struct {
	name     string
	namedAt  time.Time
	stack    board.SessionView
	state    board.SessionState
	hasState bool
	newAsk   string
	off      bool
	stateOff bool
	// removedSeq is the seq of the removal of a removed session.
	removedSeq int
}

func heldOf(s *board.State, sessions []string) map[string]held {
	of := map[string]held{}
	for _, id := range sessions {
		h := held{name: s.Name(id), namedAt: s.NamedAt(id), newAsk: s.NewAsk(id), off: s.OffSinceLand(id), stateOff: s.StateOff(id)}
		h.removedSeq, _ = s.RemovedAt(id)
		h.state, h.hasState = s.SessionState(id)
		for _, stack := range s.Shown().Sessions {
			if stack.Session == id {
				h.stack = stack
			}
		}
		of[id] = h
	}
	return of
}

// pageOf is what the page shows of the sessions: their names, stacks, what they last
// said and whether docket was turned off in them or they were removed.
func pageOf(s *board.State, sessions []string) map[string]held {
	of := heldOf(s, sessions)
	for id, h := range of {
		h.newAsk, h.off = "", false
		of[id] = h
	}
	return of
}

// minute is the time n minutes after ten.
func minute(n int) time.Time { return time.Date(2026, time.December, 25, 10, n, 0, 0, time.UTC) }

// timed dates each line at the minute of its seq.
func timed(lines ...log.Line) []log.Line {
	for i := range lines {
		lines[i].At = minute(lines[i].Seq)
	}
	return lines
}

// rowsOf is the list naming the seqs of one file, nil for none.
func rowsOf(file string, seqs []int) []log.Rows {
	if len(seqs) == 0 {
		return nil
	}
	return []log.Rows{{File: file, Seqs: seqs}}
}

type named struct {
	apply, repeats []log.Rows
}

// namedCase is a closing file of its own lines and the seqs named of it. same
// lists the sessions the named rows show as the whole file does, shown those
// they give the same page of, though not all else that is kept of them.
type namedCase struct {
	name    string
	lines   []log.Line
	outside outside
	apply   []int
	repeats []int
	same    []string
	shown   []string
}

func runNamedCases(t *testing.T, cases []namedCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, whole, replayed := nextFile(t, board.Closing{Name: closingName, Lines: c.lines}, c.outside)

			require.Equal(t, named{rowsOf(closingName, c.apply), rowsOf(closingName, c.repeats)}, named{got.Apply, got.Repeats},
				"expected these rows to apply and as repeats")
			require.Equal(t, heldOf(whole, c.same), heldOf(replayed, c.same), "expected the named rows to show the sessions as the file does")
			require.Equal(t, pageOf(whole, c.shown), pageOf(replayed, c.shown), "expected the named rows to give the page of the file")
			require.Equal(t, whole.Landings(), replayed.Landings(), "expected the named rows to give the lands of the file")
		})
	}
}

// changed gives the line the change id the page or a session sent it with.
func changed(l log.Line, id string) log.Line {
	format := `"format":"change"`
	if l.Action == board.ActionPosted {
		format = `"format":"kind-change","kind":"story"`
	}
	l.Data = []byte(strings.TrimSuffix(string(l.Data), "}") + `,"change":"` + id + `",` + format + `}`)
	return l
}

// numbered gives each line its place as its seq.
func numbered(lines ...log.Line) []log.Line {
	for i := range lines {
		lines[i].Seq = i + 1
	}
	return lines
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

// opened is a tab docket opened under token, logged under the id by.
func opened(seq int, by, token string) log.Line {
	return line(seq, by, board.ActionStarted, `{"token":"`+token+`","window":"window:w1","project":"shop","dir":"/work/shop","mode":"auto","prompt":"Build it"}`)
}

func linked(seq int, session, token string) log.Line {
	return line(seq, session, board.ActionLinked, `{"tab":"`+token+`"}`)
}

func requested(seq int, session string) log.Line {
	return plain(seq, session, board.ActionLandRequested)
}

func typed(seq int, session string) log.Line { return plain(seq, session, board.ActionLandTyped) }

func ended(seq int, session string) log.Line { return plain(seq, session, board.ActionEnded) }

func turnedOff(seq int, session string) log.Line { return plain(seq, session, board.ActionDocketOff) }

func complete(seq int, session, handOff string) log.Line {
	return line(seq, session, board.ActionHandOffComplete, `{"handoff":"`+handOff+`"}`)
}

func calledOff(seq int, session, card string) log.Line {
	return line(seq, session, board.ActionLandCalledOff, `{"card":"`+card+`"}`)
}

func opening(seq int, session, token string) log.Line {
	return line(seq, session, board.ActionRestartOpening, `{"tab":"`+token+`"}`)
}

// closedByDocket is a close docket made on its own, closedByPage one the owner
// asked for.
func closedByDocket(seq int, session string) log.Line {
	return line(seq, session, board.ActionClosed, `{"window":"window:w1"}`)
}

func closedByPage(seq int, session string) log.Line {
	return line(seq, "p1", board.ActionClosed, `{"session":"`+session+`","window":"window:w1"}`)
}

func replacedBy(seq int, session, token string) log.Line {
	return line(seq, session, board.ActionReplaced, `{"tab":"`+token+`"}`)
}

// removed removes the session with all its cards, removedCards with those in
// the JSON list.
func removed(seq int, session string) log.Line {
	return line(seq, "p1", board.ActionRemoved, `{"session":"`+session+`"}`)
}

func removedCards(seq int, session, cards string) log.Line {
	return line(seq, "p1", board.ActionRemoved, `{"session":"`+session+`","cards":`+cards+`}`)
}

// called is the line that gives the session its name.
func called(seq int, session, name string) log.Line {
	return line(seq, session, board.ActionSessionNamed, `{"name":"`+name+`"}`)
}

func said(seq int, session, data string) log.Line {
	return line(seq, session, board.ActionSessionState, data)
}

func status(seq int, unit, standing string) log.Line {
	return line(seq, "docket", board.ActionStatus, `{"unit":"`+unit+`","project":"/work/shop","standing":"`+standing+`"}`)
}
