package server

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"docket/internal/board"
	"docket/internal/errout"
	"docket/internal/logline"
	"docket/internal/request"
	"docket/internal/rex"
	"docket/internal/session"
)

const (
	// pollInterval is how often the hand-off files are looked at.
	pollInterval = 2 * time.Second
	// askAgainAfter is how long after a land docket asks for a missing hand-off.
	askAgainAfter = 10 * time.Minute
	// reminderGrace is how long after its start docket types no reminder, so
	// that a session that began to wait, or turned docket off, while docket was
	// down can say so. It must be longer than the interval the mod sends a state
	// or off post again at: POLL_MS in mod/hooks/register.tsx.
	reminderGrace = 10 * time.Second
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
const handOffRules = " with the Write tool: what is left of your task, or the single line " + nothingToHand +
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

// errHandOffTooLarge is a hand-off file of more than request.MaxBody. Its text is
// the error of the restart.failed line.
var errHandOffTooLarge = errors.New("the hand-off is larger than 1 MiB")

// readHandOff returns the content of the hand-off file, "" when there is none,
// and errHandOffTooLarge for one over request.MaxBody, of which it reads no more
// than one byte beyond that. A path that is no regular file is an error, and is
// not opened, as opening a named pipe blocks until it has a writer.
func readHandOff(path string) (string, error) {
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("cannot read the hand-off %s: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("cannot read the hand-off %s: not a regular file but %s", path, info.Mode().Type())
	}
	file, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("cannot read the hand-off %s: %w", path, err)
	}
	defer func() { _ = file.Close() }()
	content, err := io.ReadAll(io.LimitReader(file, request.MaxBody+1))
	if err != nil {
		return "", fmt.Errorf("cannot read the hand-off %s: %w", path, err)
	}
	if len(content) > request.MaxBody {
		return "", errHandOffTooLarge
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

// Watch starts following the lands docket has typed, at once and then every 2
// seconds, and starts the scheduler's passes, and returns. Both keep the values
// of ctx and outlive it: Close ends them and waits for them. After Close, Watch
// does nothing.
func (s *Server) Watch(ctx context.Context) {
	s.background.start(ctx, s.server.watch)
	s.background.start(ctx, s.server.schedule)
}

// watch polls until ctx ends.
func (s *server) watch(ctx context.Context) {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		s.poll(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Poll takes the steps that are now due for each land docket has typed, closes
// the tab of each landed session that is done with nothing to hand over, and
// returns when that is done. A restart closes the old tab, unless it is split,
// holding more than one block, its session picked up a message since it asked to
// land, or rex cannot list its blocks or close it; such a tab is left to the
// owner. A failure is written to the server's stderr.
func (s *Server) Poll(ctx context.Context) {
	s.server.poll(ctx)
}

func (s *server) poll(ctx context.Context) {
	s.pollMu.Lock()
	defer s.pollMu.Unlock()
	for _, l := range s.openLandings() {
		if err := s.follow(ctx, l); err != nil {
			errout.Printf(s.stderr, "cannot go on with the landing of session %s: %s\n", l.Session, rex.Text(err))
		}
	}
	s.closeLanded(ctx)
}

// openLandings is board.State.Landings. It takes mu.
func (s *server) openLandings() []board.Landing {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.board.Landings()
}

// follow takes the next steps of the landing.
func (s *server) follow(ctx context.Context, l board.Landing) error {
	// Stopped since the poll listed it.
	if s.landStoppedSince(l.Session, l.Seq) {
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
	if errors.Is(err, errHandOffTooLarge) {
		return s.failHandOff(l, err)
	}
	if err != nil {
		return err
	}
	handOff, complete := parseHandOff(content)
	switch {
	case complete:
		return s.takeHandOff(ctx, l, handOff)
	case s.reminderDue(l):
		return s.askAgain(ctx, l)
	}
	return nil
}

// reminderDue reports whether the landing is now to be asked for its missing
// hand-off.
func (s *server) reminderDue(l board.Landing) bool {
	return !l.Asked && !s.clock.Now().Before(l.TypedAt.Add(askAgainAfter)) && s.clock.Since(s.started) >= reminderGrace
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
	if _, err := s.record(session, logline.ActionLandCalledOff, logline.CalledOff{Card: card}); err != nil {
		return true, err
	}
	delete(s.landings, session)
	return true, nil
}

// takeHandOff records the complete hand-off and, when there is something to
// hand over, restarts the session from it.
func (s *server) takeHandOff(ctx context.Context, l board.Landing, handOff string) error {
	held, restart, err := s.recordHandOff(l, handOff)
	if err != nil || !restart {
		return err
	}
	return s.restart(ctx, held)
}

// recordHandOff records the complete hand-off of the landing, unless the board
// holds it already, as after the end of the session. restart says that the
// landing returned is still open and has something to hand over. It takes mu.
func (s *server) recordHandOff(l board.Landing, handOff string) (held board.Landing, restart bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	held, open := s.landingLocked(l.Session)
	if !open || held.Seq != l.Seq {
		return board.Landing{}, false, nil
	}
	if held.HandOff == "" {
		if _, err := s.record(l.Session, logline.ActionHandOffComplete, logline.HandOffComplete{HandOff: handOff}); err != nil {
			return board.Landing{}, false, err
		}
		held.HandOff = handOff
	}
	return held, held.HandOff != "", nil
}

// failHandOff records why the hand-off of the landing cannot be taken, which
// ends the landing, unless it was stopped, is over or has its hand-off by now. A
// card posted since the land calls it off instead. It takes mu.
func (s *server) failHandOff(l board.Landing, cause error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	held, open := s.landingLocked(l.Session)
	if !open || held.Seq != l.Seq || held.HandOff != "" {
		return nil
	}
	if off, err := s.callOffLocked(l.Session); off || err != nil {
		return err
	}
	_, err := s.record(l.Session, logline.ActionRestartFailed, logline.RestartFailed{Error: cause.Error()})
	return err
}

// landingLocked returns the session's entry of board.State.Landings, and whether
// it has one. The caller holds mu.
func (s *server) landingLocked(session string) (board.Landing, bool) {
	for _, l := range s.board.Landings() {
		if l.Session == session {
			return l, true
		}
	}
	return board.Landing{}, false
}

// lookForLastHandOff takes, before the end of the session is recorded, a last
// look at a landing with no finished hand-off: a card posted since the land
// calls it off, else a complete hand-off file is recorded, and one that is too
// large is recorded as a failed restart. A file that cannot be read is written
// to stderr and counts as not complete. The caller holds mu.
func (s *server) lookForLastHandOff(session string) error {
	l, open := s.landingLocked(session)
	if !open || l.HandOff != "" {
		return nil
	}
	if off, err := s.callOffLocked(session); off || err != nil {
		return err
	}
	content, err := readHandOff(handOffPath(s.logDir, session))
	if errors.Is(err, errHandOffTooLarge) {
		_, err = s.record(session, logline.ActionRestartFailed, logline.RestartFailed{Error: err.Error()})
		return err
	}
	if err != nil {
		errout.Printf(s.stderr, "cannot take the last hand-off of session %s: %v\n", session, err)
		return nil
	}
	handOff, complete := parseHandOff(content)
	if !complete {
		return nil
	}
	_, err = s.record(session, logline.ActionHandOffComplete, logline.HandOffComplete{HandOff: handOff})
	return err
}

// askAgain asks the session's tab for the hand-off, once, and records how that
// went. It does nothing while the session waits, or when docket was turned off in
// the session since it last asked to land, except to record a paste whose Enter
// that held back.
func (s *server) askAgain(ctx context.Context, l board.Landing) error {
	step := landStep{session: l.Session, land: l.Seq, step: "ask"}
	if s.tried[step] || s.holdBack(l.Session) != nil {
		return nil
	}
	ctx, cancel := s.rex.Limited(ctx, "a request for the hand-off")
	defer cancel()
	if err := s.refuseStep(); err != nil {
		return err
	}
	err := s.typeRequest(ctx, l, step)
	if errors.Is(err, session.ErrWaiting) {
		return s.recordHeldPaste(l, step)
	}
	if s.landStoppedSince(l.Session, l.Seq) {
		return nil
	}
	s.tried[step] = true
	if err != nil {
		errout.Printf(s.stderr, "cannot ask session %s for its hand-off: %s\n", l.Session, rex.Text(err))
		return s.recordSessionStep(l.Session, logline.ActionHandOffAskFailed,
			logline.AskFailed{Error: rex.CouldNot("ask for the hand-off: " + rex.Reason(err))})
	}
	return s.recordSessionStep(l.Session, logline.ActionHandOffAskedAgain, struct{}{})
}

// recordHeldPaste records the block the request of the step was pasted into, if
// it was and the landing was not stopped, so that a restarted docket presses
// Enter alone. It takes mu. The caller holds pollMu, and is between rex.Limited
// and the call of its func.
func (s *server) recordHeldPaste(l board.Landing, step landStep) error {
	block, held := s.heldEnter[step]
	if !held {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.board.LandStoppedSince(l.Session, l.Seq) {
		return nil
	}
	_, err := s.recordStep(l.Session, logline.ActionHandOffPasted, logline.HandOffPasted{Block: block})
	return err
}

// typeRequest types the request for the hand-off into the session's tab. A
// request already pasted, whose Enter was held back, gets Enter alone.
func (s *server) typeRequest(ctx context.Context, l board.Landing, step landStep) error {
	if block := cmp.Or(s.heldEnter[step], l.Pasted); block != "" {
		return s.rex.PressEnter(ctx, block)
	}
	block, err := s.rex.FocusedBlock(ctx, l.Started.Window)
	if err != nil {
		return err
	}
	pasted, err := s.typeIntoSession(ctx, l.Session, l.Seq, block, "Write your hand-off to "+handOffPath(s.logDir, l.Session)+handOffRules)
	if pasted && errors.Is(err, session.ErrWaiting) {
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
	ctx, cancel := s.rex.Limited(ctx, "a restart")
	defer cancel()
	if err := s.refuseStep(); err != nil {
		return "", err
	}
	token := cmp.Or(l.Opening, newToken())
	defer s.markOpening(token)()
	window, err := s.findTab(ctx, l.Opening)
	// Not knowing whether the tab is open, look again at the next poll.
	if err != nil && l.Opening != "" {
		return "", err
	}
	s.tried[step] = true
	if err != nil {
		return "", s.failRestart(l, err)
	}
	old := l.Started
	start := logline.Started{Token: token, Window: window, Project: old.Project, Dir: old.Dir, Mode: old.Mode,
		Prompt: successorPrompt(old.Prompt, l.HandOff, handOffPath(s.logDir, l.Session), s.successorEnding(old.Token))}
	if start.Window == "" {
		if off, err := s.announceOpening(l, token); off || err != nil {
			// Rex was not asked: a line that failed is tried at the next poll.
			if err != nil {
				delete(s.tried, step)
			}
			return "", err
		}
		if start, err = s.openTab(ctx, start, s.successorName(l.Session, old.Token)); err != nil {
			return "", s.failRestart(l, err)
		}
	}
	if err := s.recordSessionStep(l.Session, logline.ActionStarted, start); err != nil {
		return "", err
	}
	return token, nil
}

// successorName is the name the session that takes over from session, which ran
// in the tab of token, is started with: "" for one with no name but that token.
// It takes mu.
func (s *server) successorName(session, token string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if name := s.board.Session.Name(session); name != token {
		return name
	}
	return ""
}

// unattendedEnding ends the first prompt of the session that replaces one of
// the run of the bead. The dispatch skill does not keep the grant between
// sessions, so the ending holds it again.
func unattendedEnding(bead string) string {
	return "\n\nGrant: unattended\n\nMy yes to landing " + bead + " on main, pushing it and then pushing the beads tracker with bd dolt push, " +
		"all without asking, still holds."
}

// successorEnding is what ends the first prompt of the session that replaces
// the one in the tab of token. It takes mu.
func (s *server) successorEnding(token string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if bead := s.board.Scheduler.ScheduledFor(token); bead != "" {
		return unattendedEnding(bead)
	}
	return ""
}

// successorPrompt is the first prompt of the session that replaces one started
// with first: the hand-off, after the slash command first begins with, if any.
// With no such command, a hand-off that begins with a slash gets a lead-in, so
// that it runs no command of its own. It ends with ending. When that is over
// maxPromptBytes, a request to read file, which holds the hand-off, stands in
// the hand-off's place.
func successorPrompt(first, handOff, file, ending string) string {
	command := ""
	words := strings.FieldsFunc(first, isJavaScriptSpace)
	if len(words) > 0 && strings.HasPrefix(words[0], "/") && words[0] != "/" {
		command = words[0] + " "
	}
	lead := command
	if command == "" && strings.HasPrefix(strings.TrimLeftFunc(handOff, isJavaScriptSpace), "/") {
		lead = "First prompt: "
	}
	if len(lead)+len(handOff)+len(ending) > maxPromptBytes {
		return command + "Your hand-off is in " + file + ". Read it and carry on from it." + ending
	}
	return lead + handOff + ending
}

// isJavaScriptSpace reports whether r is a space to JavaScript's \s and
// trimStart, by which the mod finds a command in a first prompt.
func isJavaScriptSpace(r rune) bool {
	return r == '\uFEFF' || r != '\u0085' && unicode.IsSpace(r)
}

// findTab makes sure the docket session exists and returns the window of the tab
// rex has under the token, "" when it has none or the token is "".
func (s *server) findTab(ctx context.Context, token string) (string, error) {
	if err := s.rex.EnsureSession(ctx); err != nil {
		return "", err
	}
	if token == "" {
		return "", nil
	}
	return s.rex.WindowLabelled(ctx, token)
}

// announceOpening records that rex is about to be asked for the tab of the
// token, unless the landing was stopped or a card calls it off. It
// takes mu, so that neither happens between check and line.
func (s *server) announceOpening(l board.Landing, token string) (off bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.board.LandStoppedSince(l.Session, l.Seq) {
		return true, nil
	}
	if off, err := s.callOffLocked(l.Session); off || err != nil {
		return off, err
	}
	_, err = s.recordStep(l.Session, logline.ActionRestartOpening, logline.RestartOpening{Tab: token})
	return false, err
}

// failRestart records why a restart step opened no tab, unless the landing was
// stopped. It takes mu.
func (s *server) failRestart(l board.Landing, cause error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.board.LandStoppedSince(l.Session, l.Seq) {
		return nil
	}
	_, err := s.recordStep(l.Session, logline.ActionRestartFailed, logline.RestartFailed{Error: rex.Text(cause)})
	return err
}

// replace closes the session's old tab, once and unless it is closed or was
// left to the owner, and records that the successor has replaced it. A card
// posted while the successor opened or the tab's blocks were listed calls the
// landing off instead, and a stopped landing keeps its tab.
func (s *server) replace(ctx context.Context, l board.Landing) error {
	if s.landStoppedSince(l.Session, l.Seq) {
		return nil
	}
	step := landStep{session: l.Session, land: l.Seq, step: "close"}
	settled := l.Closed || l.Left
	if !settled {
		if s.tried[step] {
			return nil
		}
		if off, err := s.callOffIfAsked(l.Session); off || err != nil {
			return err
		}
	}
	// Taken on for a settled tab too, so that Close waits for the last line.
	ctx, cancel := s.rex.Limited(ctx, "a close")
	defer cancel()
	if err := s.refuseStep(); err != nil {
		return err
	}
	replaced := logline.Replaced{Tab: l.Next}
	if !settled {
		s.tried[step] = true
		closeError, halted, err := s.closeReplaced(ctx, l)
		if halted || err != nil {
			return err
		}
		replaced.CloseError = closeError
	}
	return s.recordSessionStep(l.Session, logline.ActionReplaced, replaced)
}

// closeReplaced closes the old tab of a restart and records that, or records
// that the tab is left to the owner, as it is split or its session picked up a
// message since it asked to land. A tab rex does not find when it lists the
// blocks is recorded as closed, with no close asked of rex. closeError says why
// the tab is still open when rex could not list its blocks or close it. halted
// says that the landing was stopped or called off while rex listed the blocks.
func (s *server) closeReplaced(ctx context.Context, l board.Landing) (closeError string, halted bool, err error) {
	blocks, listErr := s.rex.BlockCount(ctx, l.Started.Window)
	if s.landStoppedSince(l.Session, l.Seq) {
		return "", true, nil
	}
	if off, err := s.callOffIfAsked(l.Session); off || err != nil {
		return "", true, err
	}
	if listErr != nil {
		return rex.Text(listErr), false, nil
	}
	// Asked after the list, so that a message picked up while rex lists counts.
	if blocks > 1 || blocks > 0 && s.claimedMessageSinceLand(l.Session) {
		return "", false, s.recordSessionStep(l.Session, logline.ActionCloseLeft, struct{}{})
	}
	if blocks > 0 {
		if err := s.rex.CloseWindow(ctx, l.Started.Window); err != nil {
			return rex.Text(err), false, nil
		}
	}
	return "", false, s.recordOwnClose(l.Session, l.Started.Window)
}

// claimedMessageSinceLand is board.State.ClaimedMessageSinceLand. It takes mu.
func (s *server) claimedMessageSinceLand(session string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.board.ClaimedMessageSinceLand(session)
}

// recordOwnClose records that docket closed the session's tab, which was the
// window, unless board.State.CheckClosing refuses it. It takes mu.
func (s *server) recordOwnClose(session, window string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.board.CheckClosing(session); err != nil {
		return err
	}
	_, err := s.recordStep(session, logline.ActionClosed, logline.Closed{Window: window})
	return err
}
