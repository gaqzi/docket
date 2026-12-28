package server

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"time"

	"docket/internal/backlog/scheduler"
	"docket/internal/errout"
	"docket/internal/logline"
	"docket/internal/request"
	"docket/internal/rex"
	"docket/internal/session"
	"docket/internal/session/landing"
)

// pollInterval is how often the hand-off files are looked at.
const pollInterval = 2 * time.Second

// removeHandOff removes the hand-off file, if there is one.
func removeHandOff(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("cannot remove the old hand-off %s: %w", path, err)
	}
	return nil
}

// readHandOff returns the content of the hand-off file, "" when there is none,
// and landing.ErrTooLarge for one over request.MaxBody, of which it reads no more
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
		return "", landing.ErrTooLarge
	}
	return string(content), nil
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
		if err := s.steps.Follow(ctx, l); err != nil {
			errout.Printf(s.stderr, "cannot go on with the landing of session %s: %s\n", l.Session, rex.Text(err))
		}
	}
	s.closeLanded(ctx)
}

// openLandings is landing.Landings.Open. It takes mu.
func (s *server) openLandings() []landing.InProgress {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.board.Landing.Open()
}

// mayHaveUnloggedTab says that rex was asked for the successor's tab by a
// process that logged no start of it, and this one has not looked yet.
func (s *server) mayHaveUnloggedTab(l landing.InProgress) bool {
	return l.Opening != "" && l.Next == "" && !s.tried[openStep(l)]
}

// openStep is the step of opening the successor's tab.
func openStep(l landing.InProgress) landStep {
	return landStep{session: l.Session, land: l.Seq, step: "open"}
}

// askAgain asks the session's tab for the hand-off, once, and records how that
// went. It does nothing while the session waits, or when docket was turned off in
// the session since it last asked to land, except to record a paste whose Enter
// that held back.
func (s *server) askAgain(ctx context.Context, l landing.InProgress) error {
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
	if s.steps.LandStoppedSince(l.Session, l.Seq) {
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
func (s *server) recordHeldPaste(l landing.InProgress, step landStep) error {
	block, held := s.heldEnter[step]
	if !held {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.board.Landing.LandStoppedSince(l.Session, l.Seq) {
		return nil
	}
	_, err := s.recordStep(l.Session, logline.ActionHandOffPasted, logline.HandOffPasted{Block: block})
	return err
}

// typeRequest types the request for the hand-off into the session's tab. A
// request already pasted, whose Enter was held back, gets Enter alone.
func (s *server) typeRequest(ctx context.Context, l landing.InProgress, step landStep) error {
	if block := cmp.Or(s.heldEnter[step], l.Pasted); block != "" {
		return s.rex.PressEnter(ctx, block)
	}
	block, err := s.rex.FocusedBlock(ctx, l.Started.Window)
	if err != nil {
		return err
	}
	pasted, err := s.steps.TypeIntoSession(ctx, l.Session, l.Seq, block, landing.HandOffRequest(s.logDir, l.Session))
	if pasted && errors.Is(err, session.ErrWaiting) {
		s.heldEnter[step] = block
	}
	return err
}

// restart opens the successor's tab, unless it is open, and then replaces the
// session with it.
func (s *server) restart(ctx context.Context, l landing.InProgress) error {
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
func (s *server) openSuccessor(ctx context.Context, l landing.InProgress) (string, error) {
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
		Prompt: landing.SuccessorPrompt(old.Prompt, l.HandOff, landing.HandOffPath(s.logDir, l.Session), s.successorEnding(old.Token))}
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

// successorEnding is what ends the first prompt of the session that replaces
// the one in the tab of token. It takes mu.
func (s *server) successorEnding(token string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if bead := s.board.Scheduler.ScheduledFor(token); bead != "" {
		return scheduler.UnattendedEnding(bead)
	}
	return ""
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
func (s *server) announceOpening(l landing.InProgress, token string) (off bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.board.Landing.LandStoppedSince(l.Session, l.Seq) {
		return true, nil
	}
	if off, err := s.held().CallOffIfAsked(l.Session); off || err != nil {
		return off, err
	}
	_, err = s.recordStep(l.Session, logline.ActionRestartOpening, logline.RestartOpening{Tab: token})
	return false, err
}

// failRestart records why a restart step opened no tab, unless the landing was
// stopped. It takes mu.
func (s *server) failRestart(l landing.InProgress, cause error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.board.Landing.LandStoppedSince(l.Session, l.Seq) {
		return nil
	}
	_, err := s.recordStep(l.Session, logline.ActionRestartFailed, logline.RestartFailed{Error: rex.Text(cause)})
	return err
}

// replace closes the session's old tab, once and unless it is closed or was
// left to the owner, and records that the successor has replaced it. A card
// posted while the successor opened or the tab's blocks were listed calls the
// landing off instead, and a stopped landing keeps its tab.
func (s *server) replace(ctx context.Context, l landing.InProgress) error {
	if s.steps.LandStoppedSince(l.Session, l.Seq) {
		return nil
	}
	step := landStep{session: l.Session, land: l.Seq, step: "close"}
	settled := l.Closed || l.Left
	if !settled {
		if s.tried[step] {
			return nil
		}
		if off, err := s.steps.CallOffIfAsked(l.Session); off || err != nil {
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
func (s *server) closeReplaced(ctx context.Context, l landing.InProgress) (closeError string, halted bool, err error) {
	blocks, listErr := s.rex.BlockCount(ctx, l.Started.Window)
	if s.steps.LandStoppedSince(l.Session, l.Seq) {
		return "", true, nil
	}
	if off, err := s.steps.CallOffIfAsked(l.Session); off || err != nil {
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

// claimedMessageSinceLand is landing.Landings.ClaimedMessageSinceLand. It takes mu.
func (s *server) claimedMessageSinceLand(session string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.board.Landing.ClaimedMessageSinceLand(session)
}

// recordOwnClose records that docket closed the session's tab, which was the
// window, unless landing.Landings.CheckClosing refuses it. It takes mu.
func (s *server) recordOwnClose(session, window string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.board.Landing.CheckClosing(session); err != nil {
		return err
	}
	_, err := s.recordStep(session, logline.ActionClosed, logline.Closed{Window: window})
	return err
}
