// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"fmt"
	"net/netip"
	"slices"
	"testing"
	"time"
)

const (
	mdnsPort = 5353
	ssdpPort = 1900
)

type socket struct {
	kind          string
	local, remote netip.AddrPort
}

func (s socket) nearby() string {
	to := s.remote.Addr()
	switch {
	case to.IsPrivate(), to.IsLinkLocalUnicast(), to.IsMulticast():
		return fmt.Sprintf("%s to %s", s.kind, s.remote)
	case s.kind == "udp" && (s.local.Port() == mdnsPort || s.local.Port() == ssdpPort):
		return fmt.Sprintf("%s at port %d", s.kind, s.local.Port())
	}
	return ""
}

type watch struct {
	quit, done chan struct{}
	nearby     []string
	err        error
}

func watchNetwork(p *process) *watch {
	w := &watch{quit: make(chan struct{}), done: make(chan struct{})}
	go func() {
		defer close(w.done)
		for {
			list, err := p.sockets()
			if err != nil {
				w.err = err
				return
			}
			for _, s := range list {
				if at := s.nearby(); at != "" && !slices.Contains(w.nearby, at) {
					w.nearby = append(w.nearby, at)
				}
			}
			select {
			case <-w.quit:
				return
			case <-time.After(50 * time.Millisecond):
			}
		}
	}()
	return w
}

func (w *watch) end() error {
	close(w.quit)
	<-w.done
	if w.err != nil {
		return w.err
	}
	if len(w.nearby) > 0 {
		return fmt.Errorf("the browser used the local network: %q", w.nearby)
	}
	return nil
}

func TestNearby(t *testing.T) {
	for _, c := range []struct {
		kind, local, remote string
		want                bool
	}{
		{"tcp", "192.0.2.1:50000", "10.0.0.7:8009", true},
		{"tcp", "192.0.2.1:50000", "192.168.1.7:80", true},
		{"tcp", "[2001:db8::1]:50000", "[fe80::7]:8009", true},
		{"tcp", "[2001:db8::1]:50000", "[fd00::7]:8009", true},
		{"tcp", "192.0.2.1:50000", "198.51.100.7:443", false},
		{"tcp", "127.0.0.1:50000", "127.0.0.1:50001", false},
		{"udp", "0.0.0.0:5353", "", true},
		{"udp", "[::]:1900", "", true},
		{"udp", "[::]:50000", "", false},
	} {
		s := socket{kind: c.kind, local: netip.MustParseAddrPort(c.local)}
		if c.remote != "" {
			s.remote = netip.MustParseAddrPort(c.remote)
		}
		if got := s.nearby(); (got != "") != c.want {
			t.Errorf("%s from %s to %q: %q", c.kind, c.local, c.remote, got)
		}
	}
}
