package server

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"docket/internal/board"
)

const (
	// pollInterval is how often the hand-off files are looked at.
	pollInterval = 2 * time.Second
	// askAgainAfter is how long after a land docket asks for a missing hand-off.
	askAgainAfter = 10 * time.Minute
	// maxPromptBytes is the longest first prompt that holds a hand-off: rex is
	// given it as one argument, and Linux takes at most 128 KiB in one.
	maxPromptBytes = 102_400
)

// The lines a hand-off file is read by.
const (
	handOffEnd    = "END OF HANDOVER"
	nothingToHand = "NOTHING TO HAND OVER"
)

// handOffRules ends each request for a hand-off, after the file's path.
const handOffRules = " with the Write tool: what the next session should do, or the single line " + nothingToHand +
	" when nothing is left; make its last line exactly: " + handOffEnd

// handOffPath is the file a session is told to write its hand-off in.
func handOffPath(logDir, session string) string {
	return filepath.Join(logDir, "handovers", session+".md")
}

// removeHandOff removes the hand-off file, if there is one.
func removeHandOff(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("cannot remove the old hand-off %s: %w", path, err)
	}
	return nil
}

// readHandOff returns the content of the hand-off file, "" when there is none.
func readHandOff(path string) (string, error) {
	content, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("cannot read the hand-off %s: %w", path, err)
	}
	return string(content), nil
}

// parseHandOff returns the hand-off of a file's content, "" when it says there
// is nothing to hand over. complete is false unless the last line that is not
// blank is handOffEnd and something comes before it.
func parseHandOff(content string) (handOff string, complete bool) {
	lines := trimBlankEnd(strings.Split(content, "\n"))
	if len(lines) == 0 || lines[len(lines)-1] != handOffEnd {
		return "", false
	}
	lines = trimBlankEnd(lines[:len(lines)-1])
	if len(lines) == 0 {
		return "", false
	}
	if text := strings.Join(lines, "\n"); strings.TrimSpace(text) != nothingToHand {
		return text, true
	}
	return "", true
}

// trimBlankEnd returns lines without the blank ones at its end.
func trimBlankEnd(lines []string) []string {
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// landStep names a step rex takes for the land whose land.typed line is at
// land.
type landStep struct {
	session string
	land    int
	step    string
}

// Watch follows the lands docket has typed, at once and then every 2 seconds,
// until ctx ends.
func (s *Server) Watch(ctx context.Context) {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		s.server.poll(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Poll takes the steps that are now due for each land docket has typed, and
// returns when they are taken. A failure is written to the server's stderr.
func (s *Server) Poll() {
	s.server.poll(context.Background())
}

func (s *server) poll(ctx context.Context) {
	s.pollMu.Lock()
	defer s.pollMu.Unlock()
	for _, l := range s.openLandings() {
		if err := s.follow(ctx, l); err != nil {
			fmt.Fprintf(s.stderr, "cannot go on with the landing of session %s: %v\n", l.Session, err)
		}
	}
}

// openLandings is board.State.Landings. It takes mu.
func (s *server) openLandings() []board.Landing {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.board.Landings()
}

// follow takes the next steps of the landing.
func (s *server) follow(ctx context.Context, l board.Landing) error {
	// Removed since the poll listed it.
	if s.removedSince(l.Session, l.Seq) {
		return nil
	}
	// Once the tab is closed, a card no longer calls the landing off. A tab
	// asked for before a docket restart is looked for first, so that an open
	// one is logged; opening or closing then checks for the card.
	if !l.Closed && !s.mayHaveUnloggedTab(l) {
		if off, err := s.callOffIfAsked(l.Session); off || err != nil {
			return err
		}
	}
	if l.HandOff != "" {
		return s.restart(ctx, l)
	}
	content, err := readHandOff(handOffPath(s.logDir, l.Session))
	if err != nil {
		return err
	}
	handOff, complete := parseHandOff(content)
	switch {
	case complete:
		return s.takeHandOff(ctx, l, handOff)
	case !l.Asked && !s.clock.Now().Before(l.TypedAt.Add(askAgainAfter)):
		return s.askAgain(ctx, l)
	}
	return nil
}

// mayHaveUnloggedTab says that rex was asked for the successor's tab by a
// process that logged no start of it, and this one has not looked yet.
func (s *server) mayHaveUnloggedTab(l board.Landing) bool {
	return l.Opening != "" && l.Next == "" && !s.tried[openStep(l)]
}

// openStep is the step of opening the successor's tab.
func openStep(l board.Landing) landStep {
	return landStep{session: l.Session, land: l.Seq, step: "open"}
}

// callOffIfAsked calls the landing of the session off when it has posted a card
// since its land, after which it can land again. off says that it had, even if
// the line could not be logged. It takes mu.
func (s *server) callOffIfAsked(session string) (off bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.callOffLocked(session)
}

// callOffLocked is callOffIfAsked with mu held.
func (s *server) callOffLocked(session string) (off bool, err error) {
	card := s.board.NewAsk(session)
	if card == "" {
		return false, nil
	}
	if _, err := s.record(session, board.ActionLandCalledOff, board.CalledOff{Card: card}); err != nil {
		return true, err
	}
	delete(s.landings, session)
	return true, nil
}

// takeHandOff records the complete hand-off and, when there is something to
// hand over, restarts the session from it.
func (s *server) takeHandOff(ctx context.Context, l board.Landing, handOff string) error {
	if err := s.recordSession(l.Session, board.ActionHandOffComplete, board.HandOffComplete{HandOff: handOff}); err != nil {
		return err
	}
	if handOff == "" {
		return nil
	}
	l.HandOff = handOff
	return s.restart(ctx, l)
}

// askAgain asks the session's tab for the hand-off, once, and records how that
// went. It does nothing while the session waits.
func (s *server) askAgain(ctx context.Context, l board.Landing) error {
	step := landStep{session: l.Session, land: l.Seq, step: "ask"}
	if s.tried[step] || s.isWaiting(l.Session) {
		return nil
	}
	ctx, cancel := s.rex.limited(ctx, "a request for the hand-off")
	defer cancel()
	err := s.typeRequest(ctx, l, step)
	if errors.Is(err, errWaiting) || s.removedSince(l.Session, l.Seq) {
		return nil
	}
	s.tried[step] = true
	if err != nil {
		fmt.Fprintf(s.stderr, "cannot ask session %s for its hand-off: %v\n", l.Session, err)
		return s.recordSession(l.Session, board.ActionHandOffAskFailed,
			board.AskFailed{Error: "rex could not ask for the hand-off: " + rexReason(err)})
	}
	return s.recordSession(l.Session, board.ActionHandOffAskedAgain, struct{}{})
}

// typeRequest types the request for the hand-off into the session's tab. A
// request already pasted, whose Enter was held back, gets Enter alone.
func (s *server) typeRequest(ctx context.Context, l board.Landing, step landStep) error {
	if block, held := s.heldEnter[step]; held {
		return s.rex.pressEnter(ctx, block)
	}
	block, err := s.rex.focusedBlock(ctx, l.Started.Window)
	if err != nil {
		return err
	}
	pasted, err := s.typeIntoSession(ctx, l.Session, l.Seq, block, "Write your hand-off to "+handOffPath(s.logDir, l.Session)+handOffRules)
	if pasted && errors.Is(err, errWaiting) {
		s.heldEnter[step] = block
	}
	return err
}

// restart opens the successor's tab, unless it is open, and then replaces the
// session with it.
func (s *server) restart(ctx context.Context, l board.Landing) error {
	if l.Next == "" {
		next, err := s.openSuccessor(ctx, l)
		if err != nil || next == "" {
			return err
		}
		l.Next = next
	}
	return s.replace(ctx, l)
}

// openSuccessor has the tab of a new session that starts from the hand-off
// opened and logged, once, and returns its token, "" when there is no tab. A
// token logged before a docket restart is used again, for the tab rex has under
// it if there is one.
func (s *server) openSuccessor(ctx context.Context, l board.Landing) (string, error) {
	step := openStep(l)
	if s.tried[step] {
		return "", nil
	}
	// Before the time limit starts, so that a start ahead does not use it up.
	s.startMu.Lock()
	defer s.startMu.Unlock()
	ctx, cancel := s.rex.limited(ctx, "a restart")
	defer cancel()
	token := cmp.Or(l.Opening, newToken())
	defer s.markOpening(token)()
	window, err := s.findSuccessor(ctx, l.Opening)
	// Not knowing whether the tab is open, look again at the next poll.
	if err != nil && l.Opening != "" {
		return "", err
	}
	s.tried[step] = true
	if err != nil {
		return "", s.failRestart(l, err)
	}
	old := l.Started
	start := board.Started{Token: token, Window: window, Project: old.Project, Dir: old.Dir, Mode: old.Mode, Prompt: successorPrompt(old.Prompt, l.HandOff, handOffPath(s.logDir, l.Session))}
	if start.Window == "" {
		if off, err := s.announceOpening(l, token); off || err != nil {
			// Rex was not asked: a line that failed is tried at the next poll.
			if err != nil {
				delete(s.tried, step)
			}
			return "", err
		}
		if start, err = s.openTab(ctx, start); err != nil {
			return "", s.failRestart(l, err)
		}
	}
	if err := s.recordSession(l.Session, board.ActionStarted, start); err != nil {
		return "", err
	}
	return token, nil
}

// successorPrompt is the first prompt of the session that replaces one started
// with first: the hand-off, after the slash command first begins with, if any.
// When that is over maxPromptBytes, a request to read file, which holds the
// hand-off, stands in the hand-off's place.
func successorPrompt(first, handOff, file string) string {
	command := ""
	words := strings.Fields(first)
	if len(words) > 0 && strings.HasPrefix(words[0], "/") && words[0] != "/" {
		command = words[0] + " "
	}
	if len(command)+len(handOff) > maxPromptBytes {
		return command + "Your hand-off is in " + file + ". Read it and carry on from it."
	}
	return command + handOff
}

// findSuccessor makes sure the docket session exists and returns the window of
// the tab rex has under the token, "" when it has none or the token is "".
func (s *server) findSuccessor(ctx context.Context, token string) (string, error) {
	if err := s.rex.ensureSession(ctx); err != nil {
		return "", err
	}
	if token == "" {
		return "", nil
	}
	return s.rex.windowLabelled(ctx, token)
}

// announceOpening records that rex is about to be asked for the tab of the
// token, unless the session was removed or a card calls the landing off. It
// takes mu, so that neither happens between check and line.
func (s *server) announceOpening(l board.Landing, token string) (off bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.board.RemovedSince(l.Session, l.Seq) {
		return true, nil
	}
	if off, err := s.callOffLocked(l.Session); off || err != nil {
		return off, err
	}
	_, err = s.record(l.Session, board.ActionRestartOpening, board.RestartOpening{Tab: token})
	return false, err
}

// failRestart records why no tab was opened, unless the session was removed. It
// takes mu.
func (s *server) failRestart(l board.Landing, cause error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.board.RemovedSince(l.Session, l.Seq) {
		return nil
	}
	_, err := s.record(l.Session, board.ActionRestartFailed, board.RestartFailed{Error: cause.Error()})
	return err
}

// replace closes the session's tab, once and unless it is closed, and records
// that the successor has replaced it. A card posted while the successor opened
// calls the landing off instead, and a removed session keeps its tab.
func (s *server) replace(ctx context.Context, l board.Landing) error {
	if s.removedSince(l.Session, l.Seq) {
		return nil
	}
	replaced := board.Replaced{Tab: l.Next}
	if !l.Closed {
		step := landStep{session: l.Session, land: l.Seq, step: "close"}
		if s.tried[step] {
			return nil
		}
		if off, err := s.callOffIfAsked(l.Session); off || err != nil {
			return err
		}
		s.tried[step] = true
		ctx, cancel := s.rex.limited(ctx, "a close")
		defer cancel()
		if err := s.rex.closeWindow(ctx, l.Started.Window); err != nil {
			replaced.CloseError = err.Error()
		} else if err := s.recordSession(l.Session, board.ActionClosed, board.Closed{Window: l.Started.Window}); err != nil {
			return err
		}
	}
	return s.recordSession(l.Session, board.ActionReplaced, replaced)
}
