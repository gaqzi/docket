// Package cmdline parses docket's command line.
package cmdline

import (
	"errors"
	"flag"
	"io"
	"net"
	"strings"
)

// Defaults are the values of the flags whose default depends on the machine.
type Defaults struct {
	LogPath     string
	SessionsDir string
	Workspace   string
}

// Settings are what a command line asks of docket.
type Settings struct {
	Port        int
	Tailnet     bool
	LogPath     string
	SessionsDir string
	RexProgram  string
	// DirenvProgram is the direnv a session is started through.
	DirenvProgram string
	Workspace     string
	// NoMerge is that no branch that waits is to be landed or pushed.
	NoMerge bool
	// Hosts are the -listen values and Names the -host values, each in the
	// order given.
	Hosts []string
	Names []string
	// Usage is the usage text when -h asks for it, else empty. With it the
	// other fields are not set.
	Usage string
}

// Parse returns what args, the command line without the program's name, asks
// for. Its error is a mistake in the command line.
func Parse(args []string, defaults Defaults) (Settings, error) {
	var s Settings
	flags := flag.NewFlagSet("docket", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.IntVar(&s.Port, "port", 4747, "port to listen on")
	flags.BoolVar(&s.Tailnet, "tailnet", false, "also listen on the Tailscale addresses")
	flags.StringVar(&s.LogPath, "log", defaults.LogPath, "session log file")
	flags.BoolVar(&s.NoMerge, "no-merge", false, "land and push none of the branches that wait")
	flags.StringVar(&s.SessionsDir, "sessions", defaults.SessionsDir, "folder of Claude Code session files")
	flags.StringVar(&s.RexProgram, "rex", "rex", "rex program that opens the tab of a started session")
	flags.StringVar(&s.DirenvProgram, "direnv", "direnv", "direnv program that loads the environment of a started session's project")
	flags.StringVar(&s.Workspace, "workspace", defaults.Workspace, "folder of the projects a session can be started in")
	// The flag package wraps the error of a Func flag, so it is kept here.
	var bad error
	hostFlag := func(name string, into *[]string, usage string) {
		flags.Func(name, usage, func(host string) error {
			if _, _, err := net.SplitHostPort(host); err == nil {
				bad = errors.New("-" + name + " takes a host without a port: " + host)
				return bad
			}
			*into = append(*into, host)
			return nil
		})
	}
	hostFlag("listen", &s.Hosts, "host to listen on instead of the default 127.0.0.1, without a port; may be repeated")
	hostFlag("host", &s.Names, "extra host name to accept as Host and to notify at, without a port; -tailnet covers docket's own .ts.net name; may be repeated")
	if err := flags.Parse(args); err != nil {
		if bad != nil {
			return Settings{}, bad
		}
		if errors.Is(err, flag.ErrHelp) {
			var usage strings.Builder
			flags.SetOutput(&usage)
			flags.Usage()
			return Settings{Usage: usage.String()}, nil
		}
		return Settings{}, err
	}
	return s, nil
}
