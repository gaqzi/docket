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
	"runtime/debug"
	"slices"
	"sync"
	"syscall"
	"time"

	"docket/internal/clock"
	"docket/internal/listen"
	"docket/internal/log"
	"docket/internal/server"
)

// programLimit ends each run of bd and of git.
const programLimit = 5 * time.Second

// usageError is a mistake in the command line, which exits with status 2.
type usageError struct{ msg string }

func (e usageError) Error() string { return e.msg }

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), stopSignals(signal.Ignored(syscall.SIGHUP))...)
	defer stop()
	// Not cancelled with ctx: a Ctrl-C during the lookup at start is acted on
	// when the lookup ends.
	lookup := magicDNSNames(context.WithoutCancel(ctx))
	err := run(ctx, os.Args[1:], machineInterfaces, lookup, os.Stderr)
	if err == nil {
		return
	}
	fmt.Fprintln(os.Stderr, err)
	if _, ok := errors.AsType[usageError](err); ok {
		os.Exit(2)
	}
	os.Exit(1)
}

// stopSignals are the signals docket stops on. A closed terminal sends SIGHUP,
// which stays ignored where docket was started ignoring it, as under nohup:
// catching it would end that.
func stopSignals(hangupIgnored bool) []os.Signal {
	signals := []os.Signal{os.Interrupt, syscall.SIGTERM}
	if hangupIgnored {
		return signals
	}
	return append(signals, syscall.SIGHUP)
}

// magicDNSNames returns a lookup of the names Tailscale's resolver gives an
// address, which gives none when it fails, takes over two seconds or ctx ends.
func magicDNSNames(ctx context.Context) func(netip.Addr) []string {
	return func(addr netip.Addr) []string {
		ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		names, err := tailscaleResolver((&net.Dialer{}).DialContext).LookupAddr(ctx, addr.String())
		if err != nil {
			return nil
		}
		return names
	}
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
		_, _ = fmt.Fprintln(stderr, warning) //nolint:errcheck // there is nobody left to tell (agreed write-failure-dropped)
	}
	listeners, err := listenOn(addrs)
	if err != nil {
		return err
	}
	l, err := log.Open(*logPath, func(line, size int) {
		_, _ = fmt.Fprintf(stderr, "log line %d was cut off: dropped its %d bytes\n", line, size) //nolint:errcheck // there is nobody left to tell (agreed write-failure-dropped)
	})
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
	handler, err := server.New(l,
		clock.System{},
		listen.URL(ifaces, listeners[0].Addr().String()),
		filepath.Join(filepath.Dir(*logPath), "reports"),
		server.Bd{Path: "bd", Limit: programLimit},
		server.Git{Path: "git", Limit: programLimit},
		http.DefaultClient,
		server.WithBuild(server.BuildLabel(debug.ReadBuildInfo())),
		server.WithAddresses(addresses),
		server.WithHosts(notifyAt),
		server.WithHTTPSHosts(httpsHosts),
		server.WithSessionsDir(*sessionsDir),
		server.WithStderr(stderr),
		server.WithHome(os.Getenv("HOME")),
	)
	if err != nil {
		closeAll(listeners)
		return err
	}
	// Only now, so that a log docket refuses is left as it was.
	if err := l.Mend(); err != nil {
		handler.Close()
		closeAll(listeners)
		return fmt.Errorf("cannot mend the log %s: %w", *logPath, err)
	}
	for _, ln := range listeners {
		_, _ = fmt.Fprintf(stderr, "docket on http://%s/\n", ln.Addr()) //nolint:errcheck // there is nobody left to tell (agreed write-failure-dropped)
	}
	err = serve(ctx, listeners, handler, handler.Stopping)
	// After the listeners have ended, so that no new request asks for more work.
	handler.Close()
	return err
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

// serve serves handler on each listener until one fails, which returns its
// error, or ctx is cancelled, which returns nil. Either way it calls stopping,
// then closes the server and returns once no listener is served any more. What
// handler still does in the background is left to the caller to end.
func serve(ctx context.Context, listeners []net.Listener, handler http.Handler, stopping func()) error {
	srv := &http.Server{Handler: handler}
	// One place per listener, each of which sends once, so no send blocks
	// although only the first error is received.
	failed := make(chan error, len(listeners))
	var serving sync.WaitGroup
	for _, ln := range listeners {
		serving.Go(func() { failed <- srv.Serve(ln) })
	}
	var err error
	select {
	case err = <-failed:
	case <-ctx.Done():
	}
	// Told first, as closing the connections wakes the requests still running.
	stopping()
	_ = srv.Close()
	serving.Wait()
	return err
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
