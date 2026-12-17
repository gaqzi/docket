// Command docket serves the docket: the page, the API and the session log.
package main

import (
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"

	"docket/internal/log"
	"docket/internal/server"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	flags := flag.NewFlagSet("docket", flag.ContinueOnError)
	port := flags.Int("port", 4747, "port to listen on, on 127.0.0.1")
	logPath := flags.String("log", defaultLogPath(), "session log file")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(*logPath), 0o700); err != nil {
		return fmt.Errorf("cannot create the log directory: %w", err)
	}
	l, err := log.Open(*logPath)
	if err != nil {
		return err
	}
	handler, err := server.New(server.Options{Log: l})
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", *port))
	if err != nil {
		return fmt.Errorf("cannot listen on 127.0.0.1:%d: %w", *port, err)
	}
	fmt.Fprintf(os.Stderr, "docket listening on http://%s/ with log %s\n", listener.Addr(), *logPath)
	return http.Serve(listener, handler)
}

func defaultLogPath() string {
	state := os.Getenv("XDG_STATE_HOME")
	if state == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "log.jsonl"
		}
		state = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(state, "docket", "log.jsonl")
}
