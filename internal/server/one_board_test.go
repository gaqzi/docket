// The board the page is shown and the one a line is asked about and told to are
// one: at each point where a start or a new log file puts a board in place, an
// ask is posted, seen, answered and seen answered. What a line logged inside the
// start of a new file leaves on the page is in newfile_sessions_test.go.

package server_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// cardsOf is the cards the page is shown of the session, answered ones included.
func (e *env) cardsOf(session string) []sinceCard {
	e.t.Helper()
	for _, s := range e.shape(e.getBoard("?since=0", "")).Sessions {
		if s.Session == session {
			return s.Cards
		}
	}
	return nil
}

// blockNewFile puts a folder that is not empty where a new log file is written.
func (e *env) blockNewFile() {
	e.t.Helper()
	writeFile(e.t, filepath.Join(e.path+".new", "in the way"), "")
}

// failNewFile writes a line a day on whose new file cannot start.
func (e *env) failNewFile() {
	e.t.Helper()
	e.blockNewFile()
	e.clock.advance(aDayOn)
	e.trigger()
	require.NotContains(e.t, e.fileActions(), "log.opened", "setup: expected no new file")
}

func TestServer_takes_and_shows_a_line_on_one_board(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// reach brings docket to the moment.
		reach func(t *testing.T, e *env) *env
	}{
		{"after a restart on a log with lines", func(_ *testing.T, e *env) *env {
			e.trigger()
			return e.restartDaily()
		}},
		{"after an ordinary line", func(_ *testing.T, e *env) *env {
			e.trigger()
			return e
		}},
		{"after a new log file", func(_ *testing.T, e *env) *env {
			e.trigger()
			e.startNewFile()
			return e
		}},
		{"after a new log file that could not start", func(t *testing.T, e *env) *env {
			t.Helper()
			e.trigger()
			e.failNewFile()
			return e
		}},
		{"after a new log file that started at a later try", func(t *testing.T, e *env) *env {
			t.Helper()
			e.trigger()
			e.failNewFile()
			require.NoError(t, os.RemoveAll(e.path+".new"), "setup: clear the way")
			e.startNewFile()
			return e
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := tt.reach(t, freshDaily(t))

			e.requireOK(e.post("s1", "story-1", "Which port?"))
			posted := e.cardsOf("s1")
			e.requireOK(e.answer("c1", "8080"))
			answered := e.cardsOf("s1")

			require.Equal(t, []sinceCard{{ID: "c1", Status: "open"}}, posted, "expected the ask on the page")
			require.Equal(t, []sinceCard{{ID: "c1", Status: "answered"}}, answered, "expected the answer on the page")
		})
	}
}
