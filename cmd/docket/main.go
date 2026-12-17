// Command docket serves the docket: the page, the API and the session log.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"docket/internal/listen"
	"docket/internal/log"
	"docket/internal/server"
)

// usageError is a mistake in the command line, which exits with status 2.
type usageError struct{ msg string }

func (e usageError) Error() string { return e.msg }

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err := run(ctx, os.Args[1:], machineInterfaces, os.Stderr)
	if err == nil {
		return
	}
	fmt.Fprintln(os.Stderr, err)
	var usage usageError
	if errors.As(err, &usage) {
		os.Exit(2)
	}
	os.Exit(1)
}

func machineInterfaces() ([]listen.Interface, error) {
	nets, err := net.Interfaces()
	if err != nil {
		return nil, fmt.Errorf("cannot list the network interfaces: %w", err)
	}
	var out []listen.Interface
	for _, n := range nets {
		addrs, err := n.Addrs()
		if err != nil {
			return nil, fmt.Errorf("cannot list the addresses of %s: %w", n.Name, err)
		}
		iface := listen.Interface{Up: n.Flags&net.FlagUp != 0}
		for _, a := range addrs {
			if ipNet, ok := a.(*net.IPNet); ok {
				if addr, ok := netip.AddrFromSlice(ipNet.IP); ok {
					iface.Addrs = append(iface.Addrs, addr.Unmap())
				}
			}
		}
		out = append(out, iface)
	}
	return out, nil
}

// run serves until ctx is cancelled, which returns nil. With -h it prints the
// usage to stderr and returns nil without serving.
func run(ctx context.Context, args []string, interfaces func() ([]listen.Interface, error), stderr io.Writer) error {
	flags := flag.NewFlagSet("docket", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	port := flags.Int("port", 4747, "port to listen on")
	logPath := flags.String("log", defaultLogPath(), "session log file")
	var hosts []string
	var bad *usageError
	flags.Func("listen", "host to listen on, without a port; may be repeated", func(host string) error {
		if _, _, err := net.SplitHostPort(host); err == nil {
			bad = &usageError{"-listen takes a host without a port: " + host}
			return bad
		}
		hosts = append(hosts, host)
		return nil
	})
	if err := flags.Parse(args); err != nil {
		if bad != nil {
			return *bad
		}
		if errors.Is(err, flag.ErrHelp) {
			flags.SetOutput(stderr)
			flags.Usage()
			return nil
		}
		return usageError{err.Error()}
	}
	if err := os.MkdirAll(filepath.Dir(*logPath), 0o700); err != nil {
		return fmt.Errorf("cannot create the log directory: %w", err)
	}
	ifaces, err := interfaces()
	if err != nil {
		return err
	}
	addrs := listen.Addresses(ifaces, hosts, *port)
	if len(hosts) == 0 && len(addrs) == 1 {
		fmt.Fprintf(stderr, "no Tailscale address found; listening on %s only\n", addrs[0])
	}
	listeners, err := listenOn(addrs)
	if err != nil {
		return err
	}
	l, err := log.Open(*logPath)
	if err != nil {
		closeAll(listeners)
		return err
	}
	handler, err := server.New(server.Options{Log: l, URL: "http://" + listeners[0].Addr().String() + "/"})
	if err != nil {
		closeAll(listeners)
		return err
	}
	for _, ln := range listeners {
		fmt.Fprintf(stderr, "docket on http://%s/\n", ln.Addr())
	}
	return serve(ctx, listeners, handler)
}

func listenOn(addrs []string) ([]net.Listener, error) {
	var listeners []net.Listener
	for _, addr := range addrs {
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			closeAll(listeners)
			return nil, fmt.Errorf("cannot listen on %s: %w", addr, err)
		}
		listeners = append(listeners, ln)
	}
	return listeners, nil
}

func closeAll(listeners []net.Listener) {
	for _, ln := range listeners {
		_ = ln.Close()
	}
}

func serve(ctx context.Context, listeners []net.Listener, handler http.Handler) error {
	srv := &http.Server{Handler: handler}
	failed := make(chan error, len(listeners))
	for _, ln := range listeners {
		go func() { failed <- srv.Serve(ln) }()
	}
	select {
	case err := <-failed:
		_ = srv.Close()
		return err
	case <-ctx.Done():
		_ = srv.Close()
		return nil
	}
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
