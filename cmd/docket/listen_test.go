package main

import (
	"net"
	"net/netip"
	"slices"
	"sync"
)

// listenCall is what one call of a listenFunc asked for.
type listenCall struct{ network, address string }

// standInListen stands in for net.Listen, so that docket can be asked for a
// numbered port, or an address the machine does not have, with neither opened:
// it listens on a loopback port the system picks and reports the address asked
// for. A host in names is listened on as its address there, as net.Listen does
// with the address a name resolves to. It opens nothing for the address
// failing, which gets failure.
type standInListen struct {
	names   map[string]netip.Addr
	failing string
	failure error

	mu     sync.Mutex
	calls  []listenCall
	real   map[string]string
	closed []string
}

func (s *standInListen) listen(network, address string) (net.Listener, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, listenCall{network, address})
	if address == s.failing {
		return nil, s.failure
	}
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	if addr, ok := s.names[host]; ok {
		host = addr.String()
	}
	asked, err := netip.ParseAddrPort(net.JoinHostPort(host, port))
	if err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	if s.real == nil {
		s.real = map[string]string{}
	}
	s.real[address] = ln.Addr().String()
	return &standInListener{Listener: ln, stand: s, asked: net.TCPAddrFromAddrPort(asked)}, nil
}

// asked is the calls so far, in order.
func (s *standInListen) asked() []listenCall {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.calls)
}

// realAddress is where the listener asked for on address really listens.
func (s *standInListen) realAddress(address string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.real[address]
}

// closedAddresses is what Addr gives for each listener closed so far.
func (s *standInListen) closedAddresses() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.closed)
}

type standInListener struct {
	net.Listener

	stand *standInListen
	asked *net.TCPAddr
}

func (l *standInListener) Addr() net.Addr { return l.asked }

func (l *standInListener) Close() error {
	l.stand.mu.Lock()
	if address := l.asked.String(); !slices.Contains(l.stand.closed, address) {
		l.stand.closed = append(l.stand.closed, address)
	}
	l.stand.mu.Unlock()
	return l.Listener.Close()
}
