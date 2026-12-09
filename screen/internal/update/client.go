// SPDX-License-Identifier: GPL-2.0-or-later

package update

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	// ReleasesURL lists the newest releases of the project.
	ReleasesURL = "https://api.github.com/repos/Bananenbaas/commander/releases?per_page=20"
	// MaxSize is the largest body Commander accepts for a download.
	MaxSize = 64 << 20

	listTimeout     = 15 * time.Second
	downloadTimeout = 5 * time.Minute
	maxListBody     = 4 << 20
	maxSumsBody     = 1 << 20
	maxRedirects    = 3
)

// The rules for where the updater may fetch from. A release asset address
// from the API answer must start with assetPrefix, which is the project's own
// release download address built from ReleasesURL. A redirect must stay on
// https and lead to a host these functions accept. Only tests replace them
// (see useTestRules); nothing in the shipped program reads a setting, an
// environment variable or a file for them.
var (
	assetPrefix    = releasePrefix(ReleasesURL)
	redirectScheme = "https"
	// assetRedirectHost: GitHub's release downloads answer with a redirect to
	// its storage hosts, which are subdomains of githubusercontent.com, and a
	// repository that was renamed redirects within github.com.
	assetRedirectHost = func(h string) bool {
		return h == "github.com" || h == "githubusercontent.com" || strings.HasSuffix(h, ".githubusercontent.com")
	}
	// apiRedirectHost: the API redirects a renamed repository to itself.
	apiRedirectHost = func(h string) bool { return h == "api.github.com" }
)

// releasePrefix turns ReleasesURL into
// https://github.com/<owner>/<repo>/releases/download/.
func releasePrefix(apiURL string) string {
	rest := strings.TrimPrefix(apiURL, "https://api.github.com/repos/")
	repo, _, _ := strings.Cut(rest, "/releases")
	return "https://github.com/" + repo + "/releases/download/"
}

// Client talks to GitHub. The zero value of HTTP is a client without a timeout
// of its own; every call sets its own deadline on the context it is given.
type Client struct {
	HTTP      *http.Client
	ListURL   string
	UserAgent string
	// Logf, when set, receives the line that says which rule refused an address.
	Logf func(string, ...any)
}

func (c *Client) logf(format string, args ...any) {
	if c.Logf != nil {
		c.Logf(format, args...)
	}
}

// checkAsset reports whether an asset address of a release may be fetched.
func (c *Client) checkAsset(raw string) bool {
	if strings.HasPrefix(raw, assetPrefix) && !strings.Contains(raw, "..") {
		return true
	}
	host := "unknown"
	if u, err := url.Parse(raw); err == nil && u.Hostname() != "" {
		host = u.Hostname()
	}
	c.logf("update refused: asset address on host %s is not the project's release download address", host)
	return false
}

// redirectPolicy limits redirects to maxRedirects, to redirectScheme and to
// hosts that allowed accepts.
func (c *Client) redirectPolicy(allowed func(string) bool) func(*http.Request, []*http.Request) error {
	return func(req *http.Request, via []*http.Request) error {
		host := strings.ToLower(req.URL.Hostname())
		switch {
		case len(via) > maxRedirects:
			c.logf("update refused: more than %d redirects", maxRedirects)
			return fmt.Errorf("stopped after %d redirects", maxRedirects)
		case req.URL.Scheme != redirectScheme:
			c.logf("update refused: redirect to host %s does not use %s", host, redirectScheme)
			return fmt.Errorf("redirect does not use %s", redirectScheme)
		case !allowed(host):
			c.logf("update refused: redirect to host %s is not allowed", host)
			return fmt.Errorf("redirect to another host")
		}
		return nil
	}
}

func (c *Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{}
}

// get starts a GET and returns the response, which the caller must close. A
// status outside 2xx is an error.
func (c *Client) get(ctx context.Context, addr, accept string, allowed func(string) bool) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, addr, nil)
	if err != nil {
		return nil, err
	}
	if c.UserAgent != "" {
		req.Header.Set("User-Agent", c.UserAgent)
	}
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	hc := *c.httpClient()
	hc.CheckRedirect = c.redirectPolicy(allowed)
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		resp.Body.Close()
		return nil, fmt.Errorf("server answered %s", resp.Status)
	}
	return resp, nil
}

// Releases fetches the release list.
func (c *Client) Releases(ctx context.Context) ([]Release, error) {
	addr := c.ListURL
	if addr == "" {
		addr = ReleasesURL
	}
	ctx, cancel := context.WithTimeout(ctx, listTimeout)
	defer cancel()
	resp, err := c.get(ctx, addr, "application/vnd.github+json", apiRedirectHost)
	if err != nil {
		return nil, fmt.Errorf("fetching the release list: %w", err)
	}
	defer resp.Body.Close()
	var rels []Release
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxListBody)).Decode(&rels); err != nil {
		return nil, fmt.Errorf("reading the release list: %w", err)
	}
	return rels, nil
}

// Download fetches SumsAsset, then streams ExeAsset of rel into dst and checks
// it against the sum. dst must not exist; on any failure it is removed again.
func (c *Client) Download(ctx context.Context, rel Release, dst string) error {
	exe, ok := rel.Asset(ExeAsset)
	if !ok {
		return fmt.Errorf("release %s has no %s", rel.Tag, ExeAsset)
	}
	sumsAsset, ok := rel.Asset(SumsAsset)
	if !ok {
		return fmt.Errorf("release %s has no %s", rel.Tag, SumsAsset)
	}

	if !c.checkAsset(exe.URL) || !c.checkAsset(sumsAsset.URL) {
		return fmt.Errorf("release %s has no %s", rel.Tag, ExeAsset)
	}

	sums, err := c.fetchSums(ctx, sumsAsset.URL)
	if err != nil {
		return fmt.Errorf("fetching %s: %w", SumsAsset, err)
	}
	want, err := SumFor(sums, ExeAsset)
	if err != nil {
		return err
	}

	f, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o755)
	if err != nil {
		return fmt.Errorf("creating %s: %w", dst, err)
	}
	err = c.fetchExe(ctx, exe.URL, f, want)
	if cerr := f.Close(); err == nil && cerr != nil {
		err = fmt.Errorf("writing %s: %w", dst, cerr)
	}
	if err != nil {
		os.Remove(dst)
		return err
	}
	return nil
}

func (c *Client) fetchSums(ctx context.Context, addr string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, listTimeout)
	defer cancel()
	resp, err := c.get(ctx, addr, "", assetRedirectHost)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxSumsBody))
	if err != nil {
		return nil, err
	}
	return b, nil
}

func (c *Client) fetchExe(ctx context.Context, addr string, w io.Writer, want [32]byte) error {
	ctx, cancel := context.WithTimeout(ctx, downloadTimeout)
	defer cancel()
	resp, err := c.get(ctx, addr, "", assetRedirectHost)
	if err != nil {
		return fmt.Errorf("downloading %s: %w", ExeAsset, err)
	}
	defer resp.Body.Close()
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(w, h), io.LimitReader(resp.Body, MaxSize+1))
	if err != nil {
		return fmt.Errorf("downloading %s: %w", ExeAsset, err)
	}
	if n > MaxSize {
		return fmt.Errorf("downloading %s: larger than %d bytes", ExeAsset, int64(MaxSize))
	}
	if subtle.ConstantTimeCompare(h.Sum(nil), want[:]) != 1 {
		return fmt.Errorf("checksum of %s does not match %s", ExeAsset, SumsAsset)
	}
	return nil
}
