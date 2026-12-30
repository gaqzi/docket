package things_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/logline"
	"docket/internal/things"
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

func (o outside) board() things.Outside {
	return things.Outside{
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
	stack    things.SessionPart
	state    logline.SessionState
	hasState bool
	newAsk   string
	off      bool
	stateOff bool
	// removedSeq is the seq of the removal of a removed session.
	removedSeq int
}

func shownOf(s *things.Things, sessions []string) map[string]shown {
	of := map[string]shown{}
	for _, id := range sessions {
		h := shown{name: s.Session.Name(id), namedAt: s.Session.NamedAt(id), newAsk: s.Landing.NewAsk(id), off: s.Session.OffSinceLand(id), stateOff: s.Session.StateOff(id)}
		h.removedSeq, _ = s.Session.RemovedAt(id)
		h.state, h.hasState = s.Session.SessionState(id)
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
	if l.Action == logline.ActionPosted {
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

// opened is a tab docket opened under tabLabel, logged under the id by.
func opened(seq int, by, tabLabel string) log.Line {
	return line(seq, by, logline.ActionStarted, `{"token":"`+tabLabel+`","window":"window:w1","project":"shop","dir":"/work/shop","mode":"auto","prompt":"Build it"}`)
}

func linked(seq int, session, tabLabel string) log.Line {
	return line(seq, session, logline.ActionLinked, `{"tab":"`+tabLabel+`"}`)
}

// leftRemoved is the line of a session that left while it was removed.
func leftRemoved(seq int, session string) log.Line {
	return line(seq, session, logline.ActionSessionLeft, `{"format":"removed","removed":true}`)
}

func requested(seq int, session string) log.Line {
	return plain(seq, session, logline.ActionLandRequested)
}

func typed(seq int, session string) log.Line { return plain(seq, session, logline.ActionLandTyped) }

func ended(seq int, session string) log.Line { return plain(seq, session, logline.ActionEnded) }

func turnedOff(seq int, session string) log.Line { return plain(seq, session, logline.ActionDocketOff) }

func complete(seq int, session, handOff string) log.Line {
	return line(seq, session, logline.ActionHandOffComplete, `{"handoff":"`+handOff+`"}`)
}

func calledOff(seq int, session, card string) log.Line {
	return line(seq, session, logline.ActionLandCalledOff, `{"card":"`+card+`"}`)
}

func opening(seq int, session, tabLabel string) log.Line {
	return line(seq, session, logline.ActionRestartOpening, `{"tab":"`+tabLabel+`"}`)
}

// closedByDocket is a close docket made on its own, closedByPage one the owner
// asked for.
func closedByDocket(seq int, session string) log.Line {
	return line(seq, session, logline.ActionClosed, `{"window":"window:w1"}`)
}

func closedByPage(seq int, session string) log.Line {
	return line(seq, "p1", logline.ActionClosed, `{"session":"`+session+`","window":"window:w1"}`)
}

func replacedBy(seq int, session, tabLabel string) log.Line {
	return line(seq, session, logline.ActionReplaced, `{"tab":"`+tabLabel+`"}`)
}

// sentWith is a send of the one answer, as docket now logs it.
func sentWith(seq int, session, batch, card, answer, reply string) log.Line {
	return line(seq, "p1", logline.ActionSent, `{"session":"`+session+`","batch":"`+batch+`","format":"answers","answers":[{"card":"`+card+`","answer":"`+answer+`","reply":"`+reply+`"}]}`)
}

// removed removes the session with all its cards, removedCards with those in
// the JSON list.
func removed(seq int, session string) log.Line {
	return line(seq, "p1", logline.ActionRemoved, `{"session":"`+session+`"}`)
}

func removedCards(seq int, session, cards string) log.Line {
	return line(seq, "p1", logline.ActionRemoved, `{"session":"`+session+`","cards":`+cards+`}`)
}

// called is the line that gives the session its name.
func called(seq int, session, name string) log.Line {
	return line(seq, session, logline.ActionSessionNamed, `{"name":"`+name+`"}`)
}

func renamed(seq int, session, change, name string) log.Line {
	return line(seq, "p1", "session.renamed", `{"change":"`+change+`","format":"change","session":"`+session+`","name":"`+name+`"}`)
}

// renameSettled is the line of the session having run the rename.
func renameSettled(seq int, session, change string) log.Line {
	return line(seq, session, "session.rename-settled", `{"change":"`+change+`"}`)
}

func said(seq int, session, data string) log.Line {
	return line(seq, session, logline.ActionSessionState, data)
}

func status(seq int, unit, standing string) log.Line {
	return line(seq, "docket", logline.ActionStatus, `{"unit":"`+unit+`","project":"/work/shop","standing":"`+standing+`"}`)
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

// at dates the line at minute n.
func at(n int, l log.Line) log.Line {
	l.At = minute(n)
	return l
}

// applyNext applies the lines to s, each with the seq after the one before.
func applyNext(t *testing.T, s *things.Things, lines ...log.Line) {
	t.Helper()
	for _, l := range lines {
		l.Seq = s.Seq() + 1
		require.NoError(t, s.Apply(l), "expected line %d, %s, to apply", l.Seq, l.Action)
	}
}

// restarted is the board a start gives once docket has logged the lines.
func restarted(t *testing.T, lines ...log.Line) *things.Things {
	t.Helper()
	return begun(t, texts(t, apply(t, lines...)), lines)
}

// typedLanding is a tab docket opened for the session, which it has asked to land
// and typed into.
func typedLanding(session string) []log.Line {
	return []log.Line{opened(0, "p1", "dk-1"), linked(0, session, "dk-1"), requested(0, session), typed(0, session)}
}

func failedRestart(seq int, session, cause string) log.Line {
	return line(seq, session, logline.ActionRestartFailed, `{"error":"`+cause+`"}`)
}

// failedAsk is docket having failed to ask for the hand-off.
func failedAsk(seq int, session, cause string) log.Line {
	return line(seq, session, logline.ActionHandOffAskFailed, `{"error":"`+cause+`"}`)
}

// replacedTabOpen is a replacement whose old tab could not be closed.
func replacedTabOpen(seq int, session, tabLabel, cause string) log.Line {
	return line(seq, session, logline.ActionReplaced, `{"tab":"`+tabLabel+`","closeError":"`+cause+`"}`)
}

// idleStack is a shown session's idle time and its cards, as "<id>:<status>".
type idleStack struct {
	session   string
	idleSince int64
	cards     []string
}

func idleStacks(v things.Snapshot) []idleStack {
	stacks := []idleStack{}
	for _, s := range v.Sessions {
		got := idleStack{session: s.Session, idleSince: s.IdleSince, cards: []string{}}
		for _, c := range s.Threads {
			got.cards = append(got.cards, c.ID+":"+c.Status)
		}
		stacks = append(stacks, got)
	}
	return stacks
}

// loadBoard returns the state the texts of the state files hold, to which the
// lines after them are to be applied. It returns nil when one of them cannot be
// used. What is taken for that, and when it fails, is told at projection.Set.Load.
func loadBoard(texts map[string][]byte, from, last int) (state *things.Things, damaged []string, err error) {
	s := things.New()
	usable, damaged, err := s.Set().Load(texts, from, last)
	if !usable {
		return nil, damaged, err
	}
	return s, nil, nil
}

// handingIn is the session handing in the shop's branch to land on main.
func handingIn(seq int, session, branch string) log.Line {
	return line(seq, session, "merge.requested", `{"project":"/work/shop","branch":"`+branch+`","commit":"1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a0b"}`)
}

// landedAt is docket logging that the shop's branch landed.
func landedAt(seq int, session, branch string) log.Line {
	return line(seq, session, "merge.landed", `{"project":"/work/shop","branch":"`+branch+`","commit":"1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a0b","tests":1}`)
}

// returning is the line that gives the shop's branch back, and tells the session
// text under the prompt id batch.
func returning(seq int, session, branch, batch, text string) log.Line {
	return line(seq, session, "merge.returned", `{"project":"/work/shop","branch":"`+branch+`","outcome":"gone","batch":"`+batch+`","text":"`+text+`"}`)
}

// finishing is the line that takes the shop's branch out of the queue and tells
// the session text under the prompt id batch.
func finishing(seq int, session, branch, batch, text string) log.Line {
	return line(seq, session, "merge.finished", `{"project":"/work/shop","branch":"`+branch+`","push":"none","batch":"`+batch+`","text":"`+text+`"}`)
}
