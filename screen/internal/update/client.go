// SPDX-License-Identifier: GPL-2.0-or-later

package update

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"os"
	"path"
	"strings"
	"sync/atomic"
	"time"
)

const (
	ReleasesURL = "https://api.github.com/repos/Bananenbaas/commander/releases?per_page=20"
	MaxSize     = 64 << 20

	listTimeout     = 15 * time.Second
	downloadTimeout = 5 * time.Minute
	maxListBody     = 4 << 20
	maxSumsBody     = 1 << 20
	maxRedirects    = 3
)

var (
	assetPrefix       = releasePrefix(ReleasesURL)
	redirectScheme    = "https"
	anyPort           = false
	assetRedirectHost = func(h string) bool {
		return h == "github.com" || h == "githubusercontent.com" || strings.HasSuffix(h, ".githubusercontent.com")
	}
	apiRedirectHost = func(h string) bool { return h == "api.github.com" }
)

func releasePrefix(apiURL string) string {
	rest := strings.TrimPrefix(apiURL, "https://api.github.com/repos/")
	repo, _, _ := strings.Cut(rest, "/releases")
	return "https://github.com/" + repo + "/releases/download/"
}

type Client struct {
	HTTP      *http.Client
	ListURL   string
	UserAgent string
	Logf      func(string, ...any)
}

func (c *Client) logf(format string, args ...any) {
	if c.Logf != nil {
		c.Logf(format, args...)
	}
}

func (c *Client) checkAsset(raw string) bool {
	if assetAddressOK(raw) {
		return true
	}
	host := "unknown"
	if u, err := url.Parse(raw); err == nil && u.Hostname() != "" {
		host = u.Hostname()
	}
	c.logf("update refused: asset address on host %s is not the project's release download address", host)
	return false
}

func assetAddressOK(raw string) bool {
	if !strings.HasPrefix(raw, assetPrefix) {
		return false
	}
	want, err := url.Parse(assetPrefix)
	if err != nil {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != want.Scheme || u.Host != want.Host || u.User != nil {
		return false
	}
	return path.Clean(u.Path) == u.Path && strings.HasPrefix(u.Path, strings.TrimSuffix(want.Path, "/")+"/")
}

func plain(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}
func (c *Client) redirectPolicy(allowed func(string) bool) func(*http.Request, []*http.Request) error {
	return func(req *http.Request, via []*http.Request) error {
		host := strings.ToLower(req.URL.Hostname())
		switch {
		case len(via) > maxRedirects:
			c.logf("update refused: more than %d redirects", maxRedirects)
			return fmt.Errorf("stopped after %d redirects", maxRedirects)
		case req.URL.Scheme != redirectScheme:
			c.logf("update refused: redirect to host %s does not use %s", host, redirectScheme)
			return fmt.Errorf("redirect to host %s does not use %s", host, redirectScheme)
		case !allowed(host) || req.URL.User != nil || !(anyPort || req.URL.Port() == "" || req.URL.Port() == "443"):
			c.logf("update refused: redirect to host %s is not allowed", host)
			return fmt.Errorf("redirect to host %s is not allowed", host)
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

func (c *Client) getConnected(ctx context.Context, addr, accept string, allowed func(string) bool) (*http.Response, error) {
	ctx, isConnected := watchConnection(ctx)
	resp, err := c.get(ctx, addr, accept, allowed)
	if err != nil && !isConnected() && !errors.Is(err, context.Canceled) {
		return nil, fmt.Errorf("%w: %w", ErrNotConnected, err)
	}
	return resp, err
}

func (c *Client) get(ctx context.Context, addr, accept string, allowed func(string) bool) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, addr, nil)
	if err != nil {
		return nil, plain(err)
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
		return nil, plain(err)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		resp.Body.Close()
		return nil, fmt.Errorf("server answered %s", resp.Status)
	}
	return resp, nil
}

func watchConnection(ctx context.Context) (context.Context, func() bool) {
	var isConnected atomic.Bool
	return httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		GotConn: func(httptrace.GotConnInfo) { isConnected.Store(true) },
		ConnectDone: func(_, _ string, err error) {
			if err == nil {
				isConnected.Store(true)
			}
		},
	}), isConnected.Load
}

func (c *Client) Releases(ctx context.Context) ([]Release, error) {
	addr := c.ListURL
	if addr == "" {
		addr = ReleasesURL
	}
	ctx, cancel := context.WithTimeout(ctx, listTimeout)
	defer cancel()
	resp, err := c.getConnected(ctx, addr, "application/vnd.github+json", apiRedirectHost)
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

var ErrNotConnected = errors.New("no connection")

var ErrAssetAddress = errors.New("Commander didn't download this update, because its download link doesn't lead to Commander's releases on GitHub. Your current version keeps working. You can download the new version yourself from Commander's releases page on GitHub.")

type Downloaded struct {
	Sum  [sha256.Size]byte
	Sums []byte
}

func (c *Client) Download(ctx context.Context, rel Release, dst string) (Downloaded, error) {
	exe, ok := rel.Asset(ExeAsset)
	if !ok {
		return Downloaded{}, fmt.Errorf("release %s has no %s", rel.Tag, ExeAsset)
	}
	sumsAsset, ok := rel.Asset(SumsAsset)
	if !ok {
		return Downloaded{}, fmt.Errorf("release %s has no %s", rel.Tag, SumsAsset)
	}

	if !c.checkAsset(exe.URL) || !c.checkAsset(sumsAsset.URL) {
		return Downloaded{}, ErrAssetAddress
	}

	sums, err := c.fetchSums(ctx, sumsAsset.URL)
	if err != nil {
		return Downloaded{}, fmt.Errorf("fetching %s: %w", SumsAsset, err)
	}
	want, err := SumFor(sums, ExeAsset)
	if err != nil {
		return Downloaded{}, err
	}

	if err := c.save(ctx, wanted{exe.URL, ExeAsset, want, MaxSize}, dst); err != nil {
		return Downloaded{}, err
	}
	return Downloaded{want, sums}, nil
}

type wanted struct {
	addr, name string
	sum        [sha256.Size]byte
	limit      int64
}

var syncFile = (*os.File).Sync

func (c *Client) save(ctx context.Context, w wanted, dst string) error {
	f, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o755)
	if err != nil {
		return fmt.Errorf("creating %s: %w", dst, err)
	}
	err = c.fetch(ctx, w, f)
	if err == nil {
		err = syncFile(f)
	}
	if cerr := f.Close(); err == nil && cerr != nil {
		err = fmt.Errorf("writing %s: %w", dst, cerr)
	}
	if err != nil {
		os.Remove(dst)
	}
	return err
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

func (c *Client) PluginSource(ctx context.Context, addr string) (io.ReadCloser, error) {
	allowed := func(host string) bool {
		return host == "github.com" || strings.HasSuffix(host, ".githubusercontent.com")
	}
	u, err := url.Parse(addr)
	if err != nil || u.Scheme != "https" || u.User != nil || !allowed(u.Hostname()) || u.Port() != "" && u.Port() != "443" {
		return nil, errors.New("invalid plugin download address")
	}
	resp, err := c.get(ctx, addr, "", allowed)
	if err != nil {
		return nil, err
	}
	return resp.Body, nil
}

var ErrInvalidDownload = errors.New("invalid download")

func CopyChecked(src io.Reader, w io.Writer, want [32]byte, size int64) error {
	if size <= 0 || size > MaxSize {
		return errors.New("invalid download size")
	}
	return copyChecked(src, w, want, size, size, "plugin zip")
}

func (c *Client) fetch(ctx context.Context, want wanted, w io.Writer) error {
	ctx, cancel := context.WithTimeout(ctx, downloadTimeout)
	defer cancel()
	resp, err := c.getConnected(ctx, want.addr, "", assetRedirectHost)
	if err != nil {
		return fmt.Errorf("downloading %s: %w", want.name, err)
	}
	defer resp.Body.Close()
	return copyChecked(resp.Body, w, want.sum, -1, want.limit, want.name)
}

func copyChecked(src io.Reader, w io.Writer, want [32]byte, size, limit int64, asset string) error {
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(w, h), io.LimitReader(src, limit+1))
	if err != nil {
		return fmt.Errorf("downloading %s: %w", asset, err)
	}
	if size >= 0 && n != size {
		return fmt.Errorf("downloading %s: got %d bytes, expected %d: %w", asset, n, size, ErrInvalidDownload)
	}
	if n > limit {
		return fmt.Errorf("downloading %s: larger than %d bytes", asset, limit)
	}
	if subtle.ConstantTimeCompare(h.Sum(nil), want[:]) != 1 {
		return fmt.Errorf("checksum of %s does not match %s: %w", asset, SumsAsset, ErrInvalidDownload)
	}
	return nil
}
