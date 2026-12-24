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
	"slices"
	"syscall"
	"time"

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
	err := run(ctx, os.Args[1:], machineInterfaces, magicDNSNames, os.Stderr)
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

// magicDNSNames returns the names Tailscale's resolver gives addr, or none
// when the lookup fails or takes over two seconds.
func magicDNSNames(addr netip.Addr) []string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	names, err := tailscaleResolver((&net.Dialer{}).DialContext).LookupAddr(ctx, addr.String())
	if err != nil {
		return nil
	}
	return names
}

// tailscaleResolver returns a resolver that sends every query to Tailscale's
// resolver at 100.100.100.100:53 through dial, whatever address it is given.
func tailscaleResolver(dial func(ctx context.Context, network, address string) (net.Conn, error)) *net.Resolver {
	return &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return dial(ctx, network, "100.100.100.100:53")
		},
	}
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
func run(ctx context.Context, args []string, interfaces func() ([]listen.Interface, error), lookup func(netip.Addr) []string, stderr io.Writer) error {
	flags := flag.NewFlagSet("docket", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	port := flags.Int("port", 4747, "port to listen on")
	tailnet := flags.Bool("tailnet", false, "also listen on the Tailscale addresses")
	logPath := flags.String("log", defaultLogPath(), "session log file")
	sessionsDir := flags.String("sessions", defaultSessionsDir(), "folder of Claude Code session files")
	var hosts, names []string
	var bad *usageError
	hostFlag := func(name string, into *[]string, usage string) {
		flags.Func(name, usage, func(host string) error {
			if _, _, err := net.SplitHostPort(host); err == nil {
				bad = &usageError{"-" + name + " takes a host without a port: " + host}
				return bad
			}
			*into = append(*into, host)
			return nil
		})
	}
	hostFlag("listen", &hosts, "host to listen on instead of the default 127.0.0.1, without a port; may be repeated")
	hostFlag("host", &names, "extra host name to accept as Host and to notify at, without a port; -tailnet covers docket's own .ts.net name; may be repeated")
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
	addrs, warning := listen.Addresses(ifaces, hosts, *tailnet, *port)
	if warning != "" {
		fmt.Fprintln(stderr, warning)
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
	bound := make([]string, len(listeners))
	for i, ln := range listeners {
		bound[i] = ln.Addr().String()
	}
	// The requested addresses too: a -listen name is what a browser sends as Host.
	own := listen.Hosts(bound, ifaces, lookup, names)
	addresses := slices.Concat(own, listen.Hosts(addrs, ifaces, lookup, names))
	var httpsHosts []string
	notifyAt := names
	if *tailnet {
		httpsHosts = listen.HTTPSHosts(bound, ifaces, lookup)
		notifyAt = append(notifyAt, listen.TSNetNames(own)...)
	}
	handler, err := server.New(server.Options{
		Log:         l,
		URL:         listen.URL(ifaces, listeners[0].Addr().String()),
		ReportsDir:  filepath.Join(filepath.Dir(*logPath), "reports"),
		Addresses:   addresses,
		Hosts:       notifyAt,
		HTTPSHosts:  httpsHosts,
		SessionsDir: *sessionsDir,
		Stderr:      stderr,
		Home:        os.Getenv("HOME"),
	})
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
		ln, err := net.Listen(networkOf(addr), addr)
		if err != nil {
			closeAll(listeners)
			return nil, fmt.Errorf("cannot listen on %s: %w", addr, err)
		}
		listeners = append(listeners, ln)
	}
	return listeners, nil
}

// networkOf is tcp4 for an IPv4 address, so that 0.0.0.0 stays IPv4 only,
// else tcp.
func networkOf(addr string) string {
	if ap, err := netip.ParseAddrPort(addr); err == nil && ap.Addr().Is4() {
		return "tcp4"
	}
	return "tcp"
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

func defaultSessionsDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".claude", "sessions")
}
