// The compliance suite of rex.Program: what docket uses of rex, run with the
// stand-in rex and with a real one, so that what docket's other tests show with
// the stand-in is true of the real one. It covers only what docket uses, and
// none of the stand-in's switches for a slow, hung or failing rex.

package rex_test

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"docket/internal/rex"
)

// reporting is the command of a tab. It writes its process id to a file named as
// the one it is given as $1 with ".pid" added, then to the file itself the folder
// it is in and its DOCKET_MARK, then each line it reads.
const reporting = `echo $$ >"$1.pid"; printf '%s\n' "$(pwd)" "$DOCKET_MARK" >>"$1"; while IFS= read -r line; do printf '%s\n' "$line" >>"$1"; done`

// noSuchWindow is the id of a window no rex has opened.
const noSuchWindow = "window:01a2941a-0000-7000-8000-000000000000"

// noSuchBlock is the id of a block no rex has opened.
const noSuchBlock = "block:01a2941a-0000-7000-8000-000000000000"

// testProgram is the suite. newRex makes a rex with no session, which no other
// case sees or changes.
func testProgram(t *testing.T, newRex func(*testing.T) rex.Program) {
	t.Helper()
	t.Run("EnsureSession creates the session docket once", func(t *testing.T) {
		t.Parallel()
		program, ctx := newRex(t), limited(t)
		before := sessionLabels(ctx, t, program)

		require.NoError(t, program.EnsureSession(ctx), "expected the first EnsureSession to succeed")
		created := sessionLabels(ctx, t, program)
		require.NoError(t, program.EnsureSession(ctx), "expected the second EnsureSession to succeed")
		again := sessionLabels(ctx, t, program)

		require.Equal(t, []string{}, before, "expected a new rex to have no session")
		require.Equal(t, []string{"docket"}, created, "expected EnsureSession to create the session docket")
		require.Equal(t, []string{"docket"}, again, "expected EnsureSession to make no second session")
	})

	t.Run("OpenWindow runs the command in the folder with the variable", func(t *testing.T) {
		t.Parallel()
		program, ctx := newRex(t), limited(t)
		require.NoError(t, program.EnsureSession(ctx), "setup: the session")
		dir := t.TempDir()

		id, err := program.OpenTab(ctx, reportingTab("alpha", dir, "marked"))

		require.NoError(t, err, "expected OpenWindow to open the tab")
		require.NotEmpty(t, id, "expected the id of the opened tab")
		requireSeen(t, dir, dir, "marked")
	})

	t.Run("Windows, LabelledWindows and WindowLabelled show the opened tabs", func(t *testing.T) {
		t.Parallel()
		program, ctx := newRex(t), limited(t)
		require.NoError(t, program.EnsureSession(ctx), "setup: the session")
		alpha := openTab(ctx, t, program, "alpha")
		beta := openTab(ctx, t, program, "beta")

		windows, err := program.Tabs(ctx)
		require.NoError(t, err, "expected Windows to list the session's windows")
		labelled, err := program.LabelledTabs(ctx)
		require.NoError(t, err, "expected LabelledWindows to list the session's windows")
		found, err := program.TabLabelled(ctx, "beta")
		require.NoError(t, err, "expected WindowLabelled to find the tab")
		unknown, err := program.TabLabelled(ctx, "gamma")
		require.NoError(t, err, "expected WindowLabelled to take a label no tab has")

		byID := labelsByID(windows)
		require.Len(t, byID, 3, "expected the session's own window and the two tabs, got %v", byID)
		require.Equal(t, "alpha", byID[alpha.id], "expected the label of the first tab")
		require.Equal(t, "beta", byID[beta.id], "expected the label of the second tab")
		delete(byID, alpha.id)
		delete(byID, beta.id)
		require.NotContains(t, slices.Collect(maps.Values(byID)), "", "expected the session's own window to have a label")
		require.Len(t, labelled, 3, "expected a label for each window, got %v", labelled)
		require.Equal(t, alpha.id, labelled["alpha"], "expected the first tab by its label")
		require.Equal(t, beta.id, labelled["beta"], "expected the second tab by its label")
		require.Equal(t, beta.id, found, "expected the tab with the label")
		require.Empty(t, unknown, "expected no window for a label no tab has")
	})

	t.Run("FocusedBlock gives the block that types into its own tab", func(t *testing.T) {
		t.Parallel()
		program, ctx := newRex(t), limited(t)
		require.NoError(t, program.EnsureSession(ctx), "setup: the session")
		alpha := openTab(ctx, t, program, "alpha")
		beta := openTab(ctx, t, program, "beta")

		alphaBlock, err := program.FocusedBlock(ctx, alpha.id)
		require.NoError(t, err, "expected the block of the first tab")
		betaBlock, err := program.FocusedBlock(ctx, beta.id)
		require.NoError(t, err, "expected the block of the second tab")
		require.NoError(t, typeLine(ctx, program, alphaBlock, "to alpha"), "expected to type into the first tab")
		require.NoError(t, typeLine(ctx, program, betaBlock, "to beta"), "expected to type into the second tab")

		require.NotEqual(t, alphaBlock, betaBlock, "expected each tab to have a block of its own")
		requireSeen(t, alpha.dir, alpha.dir, "alpha", pasted("to alpha"))
		requireSeen(t, beta.dir, beta.dir, "beta", pasted("to beta"))
	})

	t.Run("TypeUnlessHeld leaves the line unsent when refused before Enter, until PressEnter", func(t *testing.T) {
		t.Parallel()
		program, ctx := newRex(t), limited(t)
		require.NoError(t, program.EnsureSession(ctx), "setup: the session")
		tab := openTab(ctx, t, program, "alpha")
		block, err := program.FocusedBlock(ctx, tab.id)
		require.NoError(t, err, "setup: the block of the tab")
		refused := errors.New("not now")

		_, typed := program.TypeUnlessHeld(ctx, block, "first", refusingAsk(2, refused))
		require.NoError(t, program.PressEnter(ctx, block), "expected PressEnter to send the line left")
		require.NoError(t, typeLine(ctx, program, block, "second"), "expected to type the next line")

		require.ErrorIs(t, typed, refused, "expected TypeUnlessHeld to fail with why it may not press Enter")
		// An Enter from the refused TypeUnlessHeld would leave an empty line between.
		requireSeen(t, tab.dir, tab.dir, "alpha", pasted("first"), pasted("second"))
	})

	t.Run("TypeUnlessHeld asks before the paste and again before Enter", func(t *testing.T) {
		t.Parallel()
		refused := errors.New("not now")
		// The PressEnter after the call sends what it left: a line not sent, or
		// an empty one.
		for _, tc := range []struct {
			name       string
			refusedAsk int
			wantPasted bool
			wantErr    error
			wantRead   []string
		}{
			{name: "a refusal before the paste types nothing", refusedAsk: 1, wantPasted: false, wantErr: refused, wantRead: []string{"", pasted("next")}},
			{name: "a refusal before Enter leaves the line unsent", refusedAsk: 2, wantPasted: true, wantErr: refused, wantRead: []string{pasted("first"), pasted("next")}},
			{name: "with no refusal the line is sent", refusedAsk: 0, wantPasted: true, wantErr: nil, wantRead: []string{pasted("first"), "", pasted("next")}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				program, ctx := newRex(t), limited(t)
				require.NoError(t, program.EnsureSession(ctx), "setup: the session")
				tab := openTab(ctx, t, program, "alpha")
				block, err := program.FocusedBlock(ctx, tab.id)
				require.NoError(t, err, "setup: the block of the tab")

				wasPasted, typed := program.TypeUnlessHeld(ctx, block, "first", refusingAsk(tc.refusedAsk, refused))
				require.NoError(t, program.PressEnter(ctx, block), "expected PressEnter to be no error")
				require.NoError(t, typeLine(ctx, program, block, "next"), "expected to type the next line")

				require.ErrorIs(t, typed, tc.wantErr, "expected TypeUnlessHeld to fail only with the refusal")
				require.Equal(t, tc.wantPasted, wasPasted, "expected TypeUnlessHeld to say whether it pasted the line")
				requireSeen(t, tab.dir, append([]string{tab.dir, "alpha"}, tc.wantRead...)...)
			})
		}
	})

	t.Run("BlockCount is 1 for an opened tab", func(t *testing.T) {
		t.Parallel()
		program, ctx := newRex(t), limited(t)
		require.NoError(t, program.EnsureSession(ctx), "setup: the session")
		tab := openTab(ctx, t, program, "alpha")

		opened, err := program.BlockCount(ctx, tab.id)
		require.NoError(t, err, "expected the blocks of the tab")

		require.Equal(t, 1, opened, "expected one block in an opened tab")
	})

	t.Run("CloseWindow leaves a tab that is gone, which nothing can be typed into", func(t *testing.T) {
		t.Parallel()
		program, ctx := newRex(t), limited(t)
		require.NoError(t, program.EnsureSession(ctx), "setup: the session")
		alpha := openTab(ctx, t, program, "alpha")
		beta := openTab(ctx, t, program, "beta")

		alphaBlock, err := program.FocusedBlock(ctx, alpha.id)
		require.NoError(t, err, "setup: the block of the tab to close")
		betaBlock, err := program.FocusedBlock(ctx, beta.id)
		require.NoError(t, err, "setup: the block of the other tab")

		require.NoError(t, program.CloseTab(ctx, alpha.id), "expected CloseWindow to close the tab")
		windows, err := program.Tabs(ctx)
		require.NoError(t, err, "expected Windows to list what is left")
		found, err := program.TabLabelled(ctx, "alpha")
		require.NoError(t, err, "expected WindowLabelled to take the closed tab's label")
		blocks, err := program.BlockCount(ctx, alpha.id)
		require.NoError(t, err, "expected no error counting the blocks of a closed tab")
		again := program.CloseTab(ctx, alpha.id)
		pastedClosed, typedClosed := program.TypeUnlessHeld(ctx, alphaBlock, "to the closed tab", enter)
		pressedClosed := program.PressEnter(ctx, alphaBlock)
		_, focusedClosed := program.FocusedBlock(ctx, alpha.id)
		require.NoError(t, typeLine(ctx, program, betaBlock, "to beta"), "expected to type into the other tab")

		byID := labelsByID(windows)
		require.NotContains(t, byID, alpha.id, "expected the closed tab to be gone")
		require.Equal(t, "beta", byID[beta.id], "expected the other tab to be listed still")
		require.Empty(t, found, "expected no window with the closed tab's label")
		require.Equal(t, 0, blocks, "expected no block in a closed tab")
		requireEnded(t, alpha.dir)
		require.NoError(t, again, "expected closing a closed tab to be no error")
		require.True(t, rex.NotFound(typedClosed), "expected TypeUnlessHeld into a closed tab to fail as not found, got %v", typedClosed)
		require.False(t, pastedClosed, "expected nothing pasted into a closed tab")
		require.True(t, rex.NotFound(pressedClosed), "expected PressEnter in a closed tab to fail as not found, got %v", pressedClosed)
		require.Error(t, focusedClosed, "expected no block of a closed tab")
		// Nothing typed at a tab that is gone reaches the one left.
		requireSeen(t, beta.dir, beta.dir, "beta", pasted("to beta"))
	})

	t.Run("an id rex never gave is not found, which CloseWindow takes as closed", func(t *testing.T) {
		t.Parallel()
		program, ctx := newRex(t), limited(t)
		require.NoError(t, program.EnsureSession(ctx), "setup: the session")
		tab := openTab(ctx, t, program, "alpha")
		block, err := program.FocusedBlock(ctx, tab.id)
		require.NoError(t, err, "setup: the block of the tab")

		blocks, err := program.BlockCount(ctx, noSuchWindow)
		require.NoError(t, err, "expected no error for a tab that does not exist")
		closed := program.CloseTab(ctx, noSuchWindow)
		wasPasted, typed := program.TypeUnlessHeld(ctx, noSuchBlock, "to no tab", enter)
		pressed := program.PressEnter(ctx, noSuchBlock)
		_, focused := program.FocusedBlock(ctx, noSuchWindow)
		require.NoError(t, typeLine(ctx, program, block, "to alpha"), "expected to type into the open tab")

		require.Equal(t, 0, blocks, "expected no block in a tab that does not exist")
		require.NoError(t, closed, "expected closing a tab that never existed to be no error")
		require.True(t, rex.NotFound(typed), "expected TypeUnlessHeld into no block to fail as not found, got %v", typed)
		require.False(t, wasPasted, "expected nothing pasted into no block")
		require.True(t, rex.NotFound(pressed), "expected PressEnter in no block to fail as not found, got %v", pressed)
		require.Error(t, focused, "expected no block of a tab that never existed")
		// Nothing typed at an id rex never gave reaches the open tab.
		requireSeen(t, tab.dir, tab.dir, "alpha", pasted("to alpha"))
	})

	t.Run("with no session docket nothing is found to open, list, focus, type into or close", func(t *testing.T) {
		t.Parallel()
		program, ctx := newRex(t), limited(t)

		dir := t.TempDir()

		_, err := program.Tabs(ctx)
		labelled, labelledErr := program.LabelledTabs(ctx)
		_, opened := program.OpenTab(ctx, reportingTab("alpha", dir, "marked"))
		wasPasted, typed := program.TypeUnlessHeld(ctx, noSuchBlock, "to no tab", enter)
		pressed := program.PressEnter(ctx, noSuchBlock)
		blocks, blocksErr := program.BlockCount(ctx, noSuchWindow)
		closed := program.CloseTab(ctx, noSuchWindow)
		_, focused := program.FocusedBlock(ctx, noSuchWindow)
		_, found := program.TabLabelled(ctx, "alpha")

		require.True(t, rex.NotFound(err), "expected Windows to fail as not found, got %v", err)
		require.NoError(t, labelledErr, "expected LabelledWindows to take a missing session")
		require.Equal(t, map[string]string{}, labelled, "expected no labelled window")
		require.True(t, rex.NotFound(opened), "expected OpenWindow to fail as not found, got %v", opened)
		require.True(t, rex.NotFound(typed), "expected TypeUnlessHeld to fail as not found, got %v", typed)
		require.False(t, wasPasted, "expected nothing pasted with no session")
		require.True(t, rex.NotFound(pressed), "expected PressEnter to fail as not found, got %v", pressed)
		require.NoError(t, blocksErr, "expected BlockCount to take a missing session")
		require.Equal(t, 0, blocks, "expected no block with no session")
		require.NoError(t, closed, "expected CloseWindow to take a missing session")
		require.True(t, rex.NotFound(focused), "expected FocusedBlock to fail as not found, got %v", focused)
		require.True(t, rex.NotFound(found), "expected WindowLabelled to fail as not found, got %v", found)
	})

	t.Run("a tab goes when its command ends, unless the command failed at once", func(t *testing.T) {
		t.Parallel()
		program, ctx := newRex(t), limited(t)
		require.NoError(t, program.EnsureSession(ctx), "setup: the session")
		succeeded := openExiting(ctx, t, program, "succeeded", "0", "0")
		failedLater := openExiting(ctx, t, program, "failed later", "1", "7")

		requireGone(ctx, t, program, succeeded)
		requireGone(ctx, t, program, failedLater)
		failed := openKept(ctx, t, program)
		blocks, err := program.BlockCount(ctx, failed)
		require.NoError(t, err, "expected the blocks of the failed tab")
		block, err := program.FocusedBlock(ctx, failed)
		require.NoError(t, err, "expected the block of the failed tab")
		typed := typeLine(ctx, program, block, "to the failed tab")
		pressed := program.PressEnter(ctx, block)

		require.Equal(t, 1, blocks, "expected the failed tab to keep its block")
		require.NoError(t, typed, "expected TypeUnlessHeld into a failed tab to be no error")
		require.NoError(t, pressed, "expected PressEnter in a failed tab to be no error")
	})

	t.Run("spaces, quotes and non-ASCII letters come back unchanged", func(t *testing.T) {
		t.Parallel()
		program, ctx := newRex(t), limited(t)
		require.NoError(t, program.EnsureSession(ctx), "setup: the session")
		label := `Björn's "new" tab \ åäö`
		dir := filepath.Join(t.TempDir(), `Björn's "own" folder \ åäö`)
		require.NoError(t, os.Mkdir(dir, 0o755), "setup: the folder")
		mark := `a 'single' and "double" \ åäö`
		line := `say 'hello' to "Zoë" \n $HOME åäö`

		id, err := program.OpenTab(ctx, reportingTab(label, dir, mark))
		require.NoError(t, err, "expected OpenWindow to open the tab")
		requireSeen(t, dir, dir, mark)
		windows, err := program.Tabs(ctx)
		require.NoError(t, err, "expected Windows to list the tab")
		block, err := program.FocusedBlock(ctx, id)
		require.NoError(t, err, "expected the block of the tab")
		require.NoError(t, typeLine(ctx, program, block, line), "expected to type the line")

		require.Equal(t, label, labelsByID(windows)[id], "expected the label unchanged")
		requireSeen(t, dir, dir, mark, pasted(line))
	})
}

// enter lets TypeUnlessHeld type a line and press Enter.
func enter() error { return nil }

// typeLine types line into the block and presses Enter.
func typeLine(ctx context.Context, program rex.Program, block, line string) error {
	_, err := program.TypeUnlessHeld(ctx, block, line, enter)
	return err
}

// refusingAsk is a mayType that fails with refusal when asked for the nth time,
// and never when n is 0.
func refusingAsk(n int, refusal error) func() error {
	asked := 0
	return func() error {
		asked++
		if asked == n {
			return refusal
		}
		return nil
	}
}

// pasted is what a command reads of a line TypeUnlessHeld pasted.
func pasted(line string) string { return "\x1b[200~" + line + "\x1b[201~" }

// limited is the context of one case's calls.
func limited(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// reportingTab is a tab that runs reporting in dir, writing to the file "seen"
// there.
func reportingTab(label, dir, mark string) rex.Tab {
	return rex.Tab{
		Label:   label,
		Dir:     dir,
		Env:     []string{"DOCKET_MARK=" + mark},
		Command: []string{"sh", "-c", reporting, "sh", filepath.Join(dir, "seen")},
	}
}

type openedTab struct{ id, dir string }

// openTab opens a tab with a folder of its own, marked with its label, and
// returns once its command runs.
func openTab(ctx context.Context, t *testing.T, program rex.Program, label string) openedTab {
	t.Helper()
	dir := t.TempDir()
	id, err := program.OpenTab(ctx, reportingTab(label, dir, label))
	require.NoError(t, err, "setup: open the tab %s", label)
	requireSeen(t, dir, dir, label)
	return openedTab{id: id, dir: dir}
}

// openExiting opens a tab whose command runs for seconds and ends with status,
// and returns once the command has done all it does but exit.
func openExiting(ctx context.Context, t *testing.T, program rex.Program, label, seconds, status string) string {
	t.Helper()
	dir := t.TempDir()
	const exiting = `[ "$2" = 0 ] || sleep "$2"; echo ended >>"$1"; exit "$3"`
	id, err := program.OpenTab(ctx, rex.Tab{
		Label:   label,
		Dir:     dir,
		Command: []string{"sh", "-c", exiting, "sh", filepath.Join(dir, "seen"), seconds, status},
	})
	require.NoError(t, err, "setup: open the tab %s", label)
	requireSeen(t, dir, "ended")
	return id
}

// openKept opens a tab whose command fails at once, and returns it if rex still
// lists it once rex has seen to the end of a command ended after it. What rex
// takes for at once is a fraction of a second, which a loaded machine can
// overrun, so a tab that goes is tried again.
func openKept(ctx context.Context, t *testing.T, program rex.Program) string {
	t.Helper()
	for range 5 {
		failed := openExiting(ctx, t, program, "failed", "0", "7")
		requireGone(ctx, t, program, openExiting(ctx, t, program, "after", "0", "0"))
		windows, err := program.Tabs(ctx)
		require.NoError(t, err, "expected Windows to list what is left")
		if labelsByID(windows)[failed] == "failed" {
			return failed
		}
	}
	require.FailNow(t, "expected the tab of a command that failed at once to stay")
	return ""
}

// requireGone waits until the window is listed no more and holds no block.
func requireGone(ctx context.Context, t *testing.T, program rex.Program, id string) {
	t.Helper()
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		windows, err := program.Tabs(ctx)
		require.NoError(c, err, "expected Windows to list the session's windows")
		require.NotContains(c, labelsByID(windows), id, "expected the tab to be gone")
		blocks, err := program.BlockCount(ctx, id)
		require.NoError(c, err, "expected no error counting the blocks of an ended tab")
		require.Equal(c, 0, blocks, "expected no block in an ended tab")
	}, 5*time.Second, 10*time.Millisecond)
}

// requireEnded waits until the reporting command of the tab in dir runs no more.
func requireEnded(t *testing.T, dir string) {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(dir, "seen.pid"))
	require.NoError(t, err, "expected the tab's command to have written its process id")
	requireProcessEnded(t, string(text))
}

// requireProcessEnded waits until no process has the id written in text.
func requireProcessEnded(t *testing.T, text string) {
	t.Helper()
	pid, err := strconv.Atoi(strings.TrimSpace(text))
	require.NoError(t, err, "expected a process id, got %q", text)
	require.Positive(t, pid, "expected a process id")
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		require.ErrorIs(c, syscall.Kill(pid, 0), syscall.ESRCH, "expected the process %d to have ended", pid)
	}, 5*time.Second, 10*time.Millisecond)
}

// requireSeen waits until the command of the tab in dir has written exactly
// lines.
func requireSeen(t *testing.T, dir string, lines ...string) {
	t.Helper()
	want := strings.Join(lines, "\n") + "\n"
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		got, err := os.ReadFile(filepath.Join(dir, "seen"))
		require.NoError(c, err, "expected the tab's command to have run")
		require.Equal(c, want, string(got), "expected what the tab's command saw and read")
	}, 5*time.Second, 10*time.Millisecond)
}

func labelsByID(windows []rex.Window) map[string]string {
	labels := map[string]string{}
	for _, w := range windows {
		labels[w.ID] = w.Label
	}
	return labels
}

// sessionLabels are the labels of the sessions rex lists, which rex.Program does
// not give.
func sessionLabels(ctx context.Context, t *testing.T, program rex.Program) []string {
	t.Helper()
	out, err := exec.CommandContext(ctx, program.Path, "ls", "--json").Output()
	require.NoError(t, err, "expected rex to list its sessions")
	var list struct {
		Sessions []struct {
			Label string `json:"label"`
		} `json:"sessions"`
	}
	require.NoError(t, json.Unmarshal(out, &list), "expected a session list, got %q", out)
	labels := []string{}
	for _, s := range list.Sessions {
		labels = append(labels, s.Label)
	}
	return labels
}
