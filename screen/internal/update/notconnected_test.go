// SPDX-License-Identifier: GPL-2.0-or-later

package update

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func dialing(dial func(ctx context.Context, network, addr string) (net.Conn, error)) *http.Client {
	return &http.Client{Transport: &http.Transport{DialContext: dial, DisableKeepAlives: true}}
}

func TestReleasesWithoutAConnection(t *testing.T) {
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()
	for name, c := range map[string]struct {
		client *Client
		wait   time.Duration
		cause  string
	}{
		"the server refuses": {&Client{ListURL: closed.URL}, time.Minute, "dial tcp"},
		"the name can't be resolved": {&Client{ListURL: "http://api.invalid", HTTP: dialing(func(context.Context, string, string) (net.Conn, error) {
			return nil, &net.OpError{Op: "dial", Net: "tcp", Err: &net.DNSError{Err: "no such host", Name: "api.invalid"}}
		})}, time.Minute, "no such host"},
		"nothing answers while dialing": {&Client{ListURL: "http://api.invalid", HTTP: dialing(func(ctx context.Context, _, _ string) (net.Conn, error) {
			<-ctx.Done()
			return nil, ctx.Err()
		})}, 50 * time.Millisecond, "deadline exceeded"},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), c.wait)
			defer cancel()
			_, err := c.client.Releases(ctx)
			if !errors.Is(err, ErrNotConnected) || !strings.Contains(err.Error(), c.cause) {
				t.Errorf("err = %v, want ErrNotConnected with %q", err, c.cause)
			}
		})
	}
}

func TestReleasesThatFailWithAConnection(t *testing.T) {
	plain := func(status int, body string) func(*testing.T) *Client {
		return func(t *testing.T) *Client {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(status)
				fmt.Fprint(w, body)
			}))
			t.Cleanup(srv.Close)
			return &Client{ListURL: srv.URL}
		}
	}
	for name, make := range map[string]func(*testing.T) *Client{
		"the rate limit":       plain(403, `{"message":"API rate limit exceeded"}`),
		"too many requests":    plain(429, ""),
		"a server error":       plain(503, ""),
		"an unreadable answer": plain(200, "<html>maintenance</html>"),
		"a certificate nobody trusts": func(t *testing.T) *Client {
			srv := httptest.NewUnstartedServer(http.NotFoundHandler())
			srv.Config.ErrorLog = log.New(io.Discard, "", 0)
			srv.StartTLS()
			t.Cleanup(srv.Close)
			return &Client{ListURL: srv.URL}
		},
		"a server that hangs up": func(t *testing.T) *Client {
			srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }))
			t.Cleanup(srv.Close)
			return &Client{ListURL: srv.URL}
		},
		"a server that never answers": func(t *testing.T) *Client {
			srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
			t.Cleanup(srv.Close)
			return &Client{ListURL: srv.URL}
		},
		"a redirect to another host": func(t *testing.T) *Client {
			srv := httptest.NewServer(http.RedirectHandler("https://example.invalid/", http.StatusFound))
			t.Cleanup(srv.Close)
			return &Client{ListURL: srv.URL}
		},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			if _, err := make(t).Releases(ctx); err == nil || errors.Is(err, ErrNotConnected) {
				t.Errorf("err = %v, want an error other than ErrNotConnected", err)
			}
		})
	}
}

func TestReleasesCanceledWhileDialing(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	c := &Client{ListURL: "http://api.invalid", HTTP: dialing(func(ctx context.Context, _, _ string) (net.Conn, error) {
		cancel()
		<-ctx.Done()
		return nil, ctx.Err()
	})}
	if _, err := c.Releases(ctx); !errors.Is(err, context.Canceled) || errors.Is(err, ErrNotConnected) {
		t.Errorf("err = %v, want context.Canceled alone", err)
	}
}
