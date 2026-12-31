package rex_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/rex"
	"docket/internal/testsetup"
)

// rexAnswering is a rex that prints the answer, a printf format, to any call.
func rexAnswering(t *testing.T, answer string) rex.Program {
	t.Helper()
	path := filepath.Join(t.TempDir(), "rex")
	testsetup.WriteScript(t, path, "#!/bin/sh\nprintf '"+answer+"'\n")
	return rex.Program{Path: path, Limit: 5 * time.Second}
}

func TestTabs_reads_a_label_that_is_not_UTF_8(t *testing.T) {
	program := rexAnswering(t, `{"windows":[{"window_id":"window:w1","label":"cart\377","pid":7}]}`)

	got, err := program.Tabs(limited(t))

	require.NoError(t, err, "expected Tabs to read the list")
	require.Equal(t, []rex.Window{{ID: "window:w1", Label: "cart\uFFFD"}}, got, "expected the tab with U+FFFD for the byte")
}

func TestTabs_refuses_a_list_with_a_name_twice(t *testing.T) {
	program := rexAnswering(t, `{"windows":[],"windows":[{"window_id":"window:w1"}]}`)

	_, err := program.Tabs(limited(t))

	require.ErrorContains(t, err, "cannot read the window list ", "expected Tabs to refuse the list")
}
