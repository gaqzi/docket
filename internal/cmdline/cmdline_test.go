package cmdline_test

import (
	"testing"

	"docket/internal/cmdline"

	"github.com/stretchr/testify/require"
)

// parsed requires no error and the settings of an empty command line with change
// made to them.
func parsed(change func(*cmdline.Settings)) func(*testing.T, cmdline.Settings, error) {
	return func(t *testing.T, got cmdline.Settings, err error) {
		t.Helper()
		want := cmdline.Settings{
			Port:          4747,
			LogPath:       "/state/docket/log.jsonl",
			SessionsDir:   "/home/nobody/.claude/sessions",
			RexProgram:    "rex",
			DirenvProgram: "direnv",
			Workspace:     "/home/nobody/workspace",
		}
		change(&want)
		require.NoError(t, err, "expected the command line to be accepted")
		require.Equal(t, want, got, "expected these settings")
	}
}

// failsWith requires an error whose message, which docket prints, holds message.
func failsWith(message string) func(*testing.T, cmdline.Settings, error) {
	return func(t *testing.T, _ cmdline.Settings, err error) {
		t.Helper()
		require.ErrorContains(t, err, message, "expected this mistake in the command line")
	}
}

func TestParse(t *testing.T) {
	usage := "Usage of docket:\n" +
		"  -direnv string\n" +
		"    \tdirenv program that loads the environment of a started session's project (default \"direnv\")\n" +
		"  -host value\n" +
		"    \textra host name to accept as Host and to notify at, without a port; -tailnet covers docket's own .ts.net name; may be repeated\n" +
		"  -listen value\n" +
		"    \thost to listen on instead of the default 127.0.0.1, without a port; may be repeated\n" +
		"  -log string\n" +
		"    \tsession log file (default \"/state/docket/log.jsonl\")\n" +
		"  -no-merge\n" +
		"    \tland and push none of the branches that wait\n" +
		"  -port int\n" +
		"    \tport to listen on (default 4747)\n" +
		"  -rex string\n" +
		"    \trex program that opens the tab of a started session (default \"rex\")\n" +
		"  -sessions string\n" +
		"    \tfolder of Claude Code session files (default \"/home/nobody/.claude/sessions\")\n" +
		"  -tailnet\n" +
		"    \talso listen on the Tailscale addresses\n" +
		"  -workspace string\n" +
		"    \tfolder of the projects a session can be started in (default \"/home/nobody/workspace\")\n"
	tests := []struct {
		name   string
		args   []string
		assert func(*testing.T, cmdline.Settings, error)
	}{
		{
			name:   "no flag gives the defaults",
			args:   nil,
			assert: parsed(func(*cmdline.Settings) {}),
		},
		{
			name:   "-port sets the port",
			args:   []string{"-port", "5000"},
			assert: parsed(func(s *cmdline.Settings) { s.Port = 5000 }),
		},
		{
			name:   "-tailnet asks for the Tailscale addresses",
			args:   []string{"-tailnet"},
			assert: parsed(func(s *cmdline.Settings) { s.Tailnet = true }),
		},
		{
			name:   "-log sets the log file",
			args:   []string{"-log", "/tmp/other.jsonl"},
			assert: parsed(func(s *cmdline.Settings) { s.LogPath = "/tmp/other.jsonl" }),
		},
		{
			name:   "-sessions sets the folder of session files",
			args:   []string{"-sessions", "/tmp/sessions"},
			assert: parsed(func(s *cmdline.Settings) { s.SessionsDir = "/tmp/sessions" }),
		},
		{
			name:   "-rex sets the rex program",
			args:   []string{"-rex", "/opt/rex"},
			assert: parsed(func(s *cmdline.Settings) { s.RexProgram = "/opt/rex" }),
		},
		{
			name:   "-no-merge asks for nothing to be landed",
			args:   []string{"-no-merge"},
			assert: parsed(func(s *cmdline.Settings) { s.NoMerge = true }),
		},
		{
			name:   "-workspace sets the folder of the projects",
			args:   []string{"-workspace", "/srv/projects"},
			assert: parsed(func(s *cmdline.Settings) { s.Workspace = "/srv/projects" }),
		},
		{
			name:   "repeated -listen keeps every host in the order given",
			args:   []string{"-listen", "127.0.0.2", "-listen", "127.0.0.1"},
			assert: parsed(func(s *cmdline.Settings) { s.Hosts = []string{"127.0.0.2", "127.0.0.1"} }),
		},
		{
			name:   "repeated -host keeps every name in the order given",
			args:   []string{"-host", "mybox.example", "-host", "docket.example"},
			assert: parsed(func(s *cmdline.Settings) { s.Names = []string{"mybox.example", "docket.example"} }),
		},
		{
			name: "-h gives the usage text and nothing else",
			args: []string{"-h"},
			assert: func(t *testing.T, got cmdline.Settings, err error) {
				t.Helper()
				require.NoError(t, err, "expected -h not to be a mistake")
				require.Equal(t, cmdline.Settings{Usage: usage}, got, "expected only the usage text")
			},
		},
		{
			name:   "an unknown flag is a mistake",
			args:   []string{"-nope"},
			assert: failsWith("flag provided but not defined: -nope"),
		},
		{
			name:   "a port that is not a number is a mistake",
			args:   []string{"-port", "abc"},
			assert: failsWith(`invalid value "abc" for flag -port: parse error`),
		},
		{
			name:   "-listen with a port is a mistake",
			args:   []string{"-listen", "127.0.0.1:5000"},
			assert: failsWith("-listen takes a host without a port: 127.0.0.1:5000"),
		},
		{
			name: "-host with a port is a mistake",
			args: []string{"-host", "mybox.example:443"},
			assert: func(t *testing.T, _ cmdline.Settings, err error) {
				t.Helper()
				require.ErrorContains(t, err, "-host takes a host without a port: mybox.example:443", "expected -host to refuse a port")
				require.NotContains(t, err.Error(), "invalid value", "expected -host's message without the flag package's wrapping")
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defaults := cmdline.Defaults{
				LogPath:     "/state/docket/log.jsonl",
				SessionsDir: "/home/nobody/.claude/sessions",
				Workspace:   "/home/nobody/workspace",
			}

			got, err := cmdline.Parse(tt.args, defaults)

			tt.assert(t, got, err)
		})
	}
}
