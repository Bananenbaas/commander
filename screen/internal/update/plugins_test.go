// SPDX-License-Identifier: GPL-2.0-or-later

package update

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

type pluginRedirect func(*http.Request) (*http.Response, error)

func (f pluginRedirect) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestPluginSourceOnlyFollowsAllowedRedirects(t *testing.T) {
	for _, host := range []string{"https://github.com/x", "https://objects.githubusercontent.com/asset", "http://github.com/x", "https://github.com:9090/x", "https://github.com.example.com/x", "https://github.com@example.com/x", "https://unrelated.invalid/x"} {
		requests := 0
		get := pluginRedirect(func(req *http.Request) (*http.Response, error) {
			requests++
			resp := &http.Response{Request: req, Header: make(http.Header), StatusCode: 200, Body: io.NopCloser(strings.NewReader(""))}
			if requests == 1 {
				resp.StatusCode = 302
				resp.Header.Set("Location", host)
			}
			return resp, nil
		})
		c := Client{HTTP: &http.Client{Transport: get}}
		body, err := c.PluginSource(t.Context(), "https://github.com/org/repo/releases/download/v1.0.0/game.zip")
		if err == nil {
			body.Close()
		}
		good := host == "https://github.com/x" || host == "https://objects.githubusercontent.com/asset"
		if (err == nil) != good || !good && requests != 1 {
			t.Errorf("%s: %d calls, error %v", host, requests, err)
		}
	}
	c := Client{HTTP: &http.Client{Transport: pluginRedirect(func(*http.Request) (*http.Response, error) {
		t.Fatal("invalid address reached the transport")
		return nil, nil
	})}}
	for _, bad := range []string{"http://github.com/org/x", "https://example.com/asset"} {
		if _, err := c.PluginSource(t.Context(), bad); err == nil {
			t.Fatal(bad)
		}
	}
}

func TestPluginSourceStopsAfterTooManyRedirects(t *testing.T) {
	for _, hops := range []int{maxRedirects, maxRedirects + 1} {
		requests := 0
		get := pluginRedirect(func(req *http.Request) (*http.Response, error) {
			requests++
			resp := &http.Response{Request: req, Header: make(http.Header), StatusCode: 200, Body: io.NopCloser(strings.NewReader("zip"))}
			if requests <= hops {
				resp.StatusCode = 302
				resp.Header.Set("Location", "https://objects.githubusercontent.com/asset")
			}
			return resp, nil
		})
		c := Client{HTTP: &http.Client{Transport: get}}
		body, err := c.PluginSource(t.Context(), "https://github.com/org/repo/releases/download/v1.0.0/game.zip")
		if err == nil {
			body.Close()
		}
		if (err == nil) != (hops == maxRedirects) || requests != maxRedirects+1 {
			t.Errorf("%d redirects: %d calls, error %v", hops, requests, err)
		}
	}
}
