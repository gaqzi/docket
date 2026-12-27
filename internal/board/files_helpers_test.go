package board_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/board"
	"docket/internal/log"
)

// outside lists what is true outside the log; all else is false.
type outside struct {
	runs, landing []string
	found         [][2]string
	projects      []string
	// now is the time of the new log file.
	now time.Time
	// blind says that the session files cannot tell which sessions run.
	blind bool
}

func (o outside) board() board.Outside {
	return board.Outside{
		Runs:     func(session string) (bool, bool) { return slices.Contains(o.runs, session), !o.blind },
		Landing:  func(session string) bool { return slices.Contains(o.landing, session) },
		Found:    func(project, unit string) bool { return slices.Contains(o.found, [2]string{project, unit}) },
		Projects: o.projects,
		Now:      o.now,
	}
}

// shown is what a state shows of one session.
type shown struct {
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

func shownOf(s *board.State, sessions []string) map[string]shown {
	of := map[string]shown{}
	for _, id := range sessions {
		h := shown{name: s.Name(id), namedAt: s.NamedAt(id), newAsk: s.NewAsk(id), off: s.OffSinceLand(id), stateOff: s.StateOff(id)}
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

// minute is the time n minutes after ten.
func minute(n int) time.Time { return time.Date(2026, time.December, 25, 10, n, 0, 0, time.UTC) }

// timed dates each line at the minute of its seq.
func timed(lines ...log.Line) []log.Line {
	for i := range lines {
		lines[i].At = minute(lines[i].Seq)
	}
	return lines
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

// leftRemoved is the line of a session that left while it was removed.
func leftRemoved(seq int, session string) log.Line {
	return line(seq, session, board.ActionSessionLeft, `{"format":"removed","removed":true}`)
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

// sentWith is a send of the one answer, as docket now logs it.
func sentWith(seq int, session, batch, card, answer, reply string) log.Line {
	return line(seq, "p1", board.ActionSent, `{"session":"`+session+`","batch":"`+batch+`","format":"answers","answers":[{"card":"`+card+`","answer":"`+answer+`","reply":"`+reply+`"}]}`)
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

func renamed(seq int, session, change, name string) log.Line {
	return line(seq, "p1", "session.renamed", `{"change":"`+change+`","format":"change","session":"`+session+`","name":"`+name+`"}`)
}

// renameSettled is the line of the session having run the rename.
func renameSettled(seq int, session, change string) log.Line {
	return line(seq, session, "session.rename-settled", `{"change":"`+change+`"}`)
}

func said(seq int, session, data string) log.Line {
	return line(seq, session, board.ActionSessionState, data)
}

func status(seq int, unit, standing string) log.Line {
	return line(seq, "docket", board.ActionStatus, `{"unit":"`+unit+`","project":"/work/shop","standing":"`+standing+`"}`)
}

// posting is a session putting an entry on the feed.
func posting(seq int, session, id, name, title string) log.Line {
	return line(seq, session, "feed.posted", `{"id":"`+id+`","project":"/work/shop","name":"`+name+`","title":"`+title+`","text":"All green."}`)
}

// reading is the owner marking the entry read.
func reading(seq int, id string) log.Line {
	return line(seq, "p1", "feed.read", `{"id":"`+id+`"}`)
}

// readSample is the text of each state file in the folder.
func readSample(t *testing.T, folder string) map[string][]byte {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(folder, "*.json"))
	require.NoError(t, err, "expected to list %s", folder)
	sample := map[string][]byte{}
	for _, path := range paths {
		text, err := os.ReadFile(path)
		require.NoError(t, err, "expected %s to be read", path)
		sample[strings.TrimSuffix(filepath.Base(path), ".json")] = text
	}
	return sample
}
