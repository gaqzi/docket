package testsetup_test

import (
	"os"
	"path/filepath"
	"testing"

	"docket/internal/testsetup"

	"github.com/stretchr/testify/require"
)

func TestDocketArgs_puts_temp_folders_and_the_stand_in_rex_before_the_callers_flags(t *testing.T) {
	script, err := filepath.Abs("../server/testdata/rex")
	require.NoError(t, err, "expected the path of the stand-in rex")

	got := testsetup.DocketArgs(t, "-rex", "/own/rex")

	require.Len(t, got, 8, "expected three defaults and the caller's flag, got %q", got)
	sessions, workspace, rex := got[1], got[3], got[5]
	// docket takes the last -rex, so the caller's wins only when it comes last.
	require.Equal(t, []string{"-sessions", sessions, "-workspace", workspace, "-rex", rex, "-rex", "/own/rex"}, got, "expected the defaults, then the caller's flags")
	require.DirExists(t, sessions, "expected -sessions to be a folder")
	require.DirExists(t, workspace, "expected -workspace to be a folder")
	require.NotEqual(t, sessions, workspace, "expected a folder for each")
	linked, err := os.Readlink(rex)
	require.NoError(t, err, "expected -rex to be a link")
	require.Equal(t, script, linked, "expected -rex to run the stand-in rex")
}
