// SPDX-License-Identifier: GPL-2.0-or-later

package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReleasesSendsHeaders(t *testing.T) {
	var gotUA, gotAccept string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		gotAccept = r.Header.Get("Accept")
		fmt.Fprint(w, `[{"tag_name":"v0.2.0","assets":[{"name":"a","browser_download_url":"u","size":1}]},{"tag_name":"v0.1.0","prerelease":true}]`)
	}))
	defer srv.Close()

	c := &Client{ListURL: srv.URL, UserAgent: "Commander/v0.1.0-beta.1"}
	rels, err := c.Releases(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if gotUA != "Commander/v0.1.0-beta.1" {
		t.Errorf("User-Agent = %q", gotUA)
	}
	if gotAccept != "application/vnd.github+json" {
		t.Errorf("Accept = %q", gotAccept)
	}
	if len(rels) != 2 || rels[0].Tag != "v0.2.0" || !rels[1].Prerelease || len(rels[0].Assets) != 1 {
		t.Errorf("releases = %+v", rels)
	}
}

func TestReleasesErrors(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
	}{
		{"rate limit", 403, `{"message":"API rate limit exceeded"}`},
		{"bad gateway", 502, ``},
		{"html", 200, `<html><body>maintenance</body></html>`},
		{"truncated", 200, `[{"tag_name":"v0.2.0","assets":[{"na`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.body)
			}))
			defer srv.Close()
			c := &Client{ListURL: srv.URL, UserAgent: "Commander/test"}
			rels, err := c.Releases(context.Background())
			if err == nil {
				t.Fatalf("no error, got %+v", rels)
			}
		})
	}
}

func useTestRules(t *testing.T, prefix string) {
	t.Helper()
	p, s, a, r, ap := assetPrefix, redirectScheme, assetRedirectHost, apiRedirectHost, anyPort
	assetPrefix, redirectScheme, anyPort = prefix, "http", true
	assetRedirectHost = func(h string) bool { return h == "127.0.0.1" }
	apiRedirectHost = assetRedirectHost
	t.Cleanup(func() { assetPrefix, redirectScheme, assetRedirectHost, apiRedirectHost, anyPort = p, s, a, r, ap })
}

func downloadServer(t *testing.T, exe func(w http.ResponseWriter), sums string) Release {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/exe", func(w http.ResponseWriter, r *http.Request) { exe(w) })
	mux.HandleFunc("/sums", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, sums) })
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	useTestRules(t, srv.URL+"/")
	return Release{Tag: "v0.2.0", Assets: []Asset{
		{Name: ExeAsset, URL: srv.URL + "/exe"},
		{Name: SumsAsset, URL: srv.URL + "/sums"},
	}}
}

func sumLine(b []byte, name string) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:]) + "  " + name + "\n"
}

func TestDownloadGood(t *testing.T) {
	data := []byte("MZ pretend executable")
	rel := downloadServer(t, func(w http.ResponseWriter) { w.Write(data) }, sumLine(data, ExeAsset))
	dst := filepath.Join(t.TempDir(), "commander.exe.new")
	c := &Client{UserAgent: "Commander/test"}
	if err := c.Download(context.Background(), rel, dst); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dst)
	if err != nil || string(got) != string(data) {
		t.Errorf("dst = %q, %v", got, err)
	}
}

func TestDownloadMismatch(t *testing.T) {
	rel := downloadServer(t, func(w http.ResponseWriter) { w.Write([]byte("real")) }, sumLine([]byte("other"), ExeAsset))
	dst := filepath.Join(t.TempDir(), "x.new")
	err := (&Client{}).Download(context.Background(), rel, dst)
	if err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("err = %v", err)
	}
	if _, serr := os.Stat(dst); !os.IsNotExist(serr) {
		t.Errorf("dst still there: %v", serr)
	}
}

func TestDownloadNoSumLine(t *testing.T) {
	rel := downloadServer(t, func(w http.ResponseWriter) { w.Write([]byte("real")) }, sumLine([]byte("real"), "other.exe"))
	dst := filepath.Join(t.TempDir(), "x.new")
	if err := (&Client{}).Download(context.Background(), rel, dst); err == nil {
		t.Fatal("no error")
	}
	if _, serr := os.Stat(dst); !os.IsNotExist(serr) {
		t.Errorf("dst created: %v", serr)
	}
}

func TestDownloadTooLarge(t *testing.T) {
	rel := downloadServer(t, func(w http.ResponseWriter) {
		chunk := make([]byte, 1<<20)
		for n := int64(0); n < MaxSize+1; n += int64(len(chunk)) {
			k := int64(len(chunk))
			if rem := MaxSize + 1 - n; rem < k {
				k = rem
			}
			if _, err := w.Write(chunk[:k]); err != nil {
				return
			}
		}
	}, sumLine([]byte("irrelevant"), ExeAsset))
	dst := filepath.Join(t.TempDir(), "x.new")
	err := (&Client{}).Download(context.Background(), rel, dst)
	if err == nil || !strings.Contains(err.Error(), "larger than") {
		t.Fatalf("err = %v, want the size-limit error", err)
	}
	if _, serr := os.Stat(dst); !os.IsNotExist(serr) {
		t.Errorf("dst still there: %v", serr)
	}
}

func TestDownloadDstExists(t *testing.T) {
	data := []byte("new")
	rel := downloadServer(t, func(w http.ResponseWriter) { w.Write(data) }, sumLine(data, ExeAsset))
	dst := filepath.Join(t.TempDir(), "x.new")
	if err := os.WriteFile(dst, []byte("precious"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := (&Client{}).Download(context.Background(), rel, dst); err == nil {
		t.Fatal("no error")
	}
	got, _ := os.ReadFile(dst)
	if string(got) != "precious" {
		t.Errorf("existing file changed: %q", got)
	}
}

func TestDefaultRulesBuildTheProjectPrefix(t *testing.T) {
	want := "https://github.com/Bananenbaas/commander/releases/download/"
	if assetPrefix != want {
		t.Errorf("assetPrefix = %q", assetPrefix)
	}
}

const refusedText = "Commander didn't download this update, because its download link doesn't lead to Commander's releases on GitHub. Your current version keeps working. You can download the new version yourself from Commander's releases page on GitHub."

func TestDownloadRefusesAddress(t *testing.T) {
	good := assetPrefix
	for _, addr := range []string{
		"https://evil.example/Bananenbaas/commander/releases/download/v1/x",
		"http://github.com/Bananenbaas/commander/releases/download/v1/x",
		"https://github.com/Other/commander/releases/download/v1/x",
		good + "../../../../Other/repo/x",
		"",
	} {
		var logged []string
		c := &Client{Logf: func(f string, a ...any) { logged = append(logged, fmt.Sprintf(f, a...)) }}
		rel := Release{Tag: "v0.2.0", Assets: []Asset{{Name: ExeAsset, URL: addr}, {Name: SumsAsset, URL: good + "v1/s"}}}
		dst := filepath.Join(t.TempDir(), "x.new")
		err := c.Download(context.Background(), rel, dst)
		if !errors.Is(err, ErrAssetAddress) || err.Error() != refusedText {
			t.Errorf("%q: err = %v", addr, err)
		}
		if len(logged) != 1 || strings.Contains(logged[0], "?") {
			t.Errorf("%q: log = %q", addr, logged)
		}
		if _, serr := os.Stat(dst); !os.IsNotExist(serr) {
			t.Errorf("%q: dst created", addr)
		}
	}
}

func TestDownloadMissingAssetKeepsText(t *testing.T) {
	c := &Client{}
	for name, rel := range map[string]Release{
		"exe":  {Tag: "v0.2.0", Assets: []Asset{{Name: SumsAsset}}},
		"sums": {Tag: "v0.2.0", Assets: []Asset{{Name: ExeAsset}}},
	} {
		err := c.Download(context.Background(), rel, filepath.Join(t.TempDir(), "x.new"))
		want := "release v0.2.0 has no " + ExeAsset
		if name == "sums" {
			want = "release v0.2.0 has no " + SumsAsset
		}
		if err == nil || errors.Is(err, ErrAssetAddress) || err.Error() != want {
			t.Errorf("%s: err = %v, want %q", name, err, want)
		}
	}
}

func redirectServer(t *testing.T, hops int, target string, data, sumData []byte) (*httptest.Server, Release) {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/hop/", func(w http.ResponseWriter, r *http.Request) {
		var n int
		var file string
		fmt.Sscanf(strings.TrimPrefix(r.URL.Path, "/hop/"), "%d/%s", &n, &file)
		if n >= hops {
			if target != "" {
				http.Redirect(w, r, target+"/"+file, http.StatusFound)
				return
			}
			http.Redirect(w, r, "/final/"+file, http.StatusFound)
			return
		}
		http.Redirect(w, r, fmt.Sprintf("/hop/%d/%s", n+1, file), http.StatusFound)
	})
	mux.HandleFunc("/final/exe", func(w http.ResponseWriter, r *http.Request) { w.Write(data) })
	mux.HandleFunc("/final/sums", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, sumLine(sumData, ExeAsset))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	useTestRules(t, srv.URL+"/")
	return srv, Release{Tag: "v0.2.0", Assets: []Asset{
		{Name: ExeAsset, URL: srv.URL + "/hop/0/exe"},
		{Name: SumsAsset, URL: srv.URL + "/hop/0/sums"},
	}}
}

func TestDownloadFollowsAllowedRedirect(t *testing.T) {
	data := []byte("good")
	_, rel := redirectServer(t, 1, "", data, []byte("other"))
	dst := filepath.Join(t.TempDir(), "x.new")
	err := (&Client{}).Download(context.Background(), rel, dst)
	if err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("err = %v, want a checksum error", err)
	}
	if _, serr := os.Stat(dst); !os.IsNotExist(serr) {
		t.Errorf("dst still there")
	}
}

func TestDownloadInstallsAfterRedirect(t *testing.T) {
	data := []byte("MZ redirected")
	mux := http.NewServeMux()
	mux.HandleFunc("/files/exe", func(w http.ResponseWriter, r *http.Request) { w.Write(data) })
	mux.HandleFunc("/files/sums", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, sumLine(data, ExeAsset)) })
	mux.HandleFunc("/dl/", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/files/"+strings.TrimPrefix(r.URL.Path, "/dl/"), http.StatusFound)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	useTestRules(t, srv.URL+"/dl/")
	rel := Release{Tag: "v0.2.0", Assets: []Asset{
		{Name: ExeAsset, URL: srv.URL + "/dl/exe"},
		{Name: SumsAsset, URL: srv.URL + "/dl/sums"},
	}}
	dst := filepath.Join(t.TempDir(), "x.new")
	if err := (&Client{}).Download(context.Background(), rel, dst); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(dst); string(got) != string(data) {
		t.Errorf("dst = %q", got)
	}
}

func TestDownloadRefusesRedirectToOtherHost(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "x") }))
	defer other.Close()
	ou, _ := url.Parse(other.URL)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/x", http.StatusFound)
	}))
	defer srv.Close()
	useTestRules(t, srv.URL+"/")
	assetRedirectHost = func(h string) bool { return h == "localhost" }
	var logged []string
	c := &Client{Logf: func(f string, a ...any) { logged = append(logged, fmt.Sprintf(f, a...)) }}
	rel := Release{Tag: "v0.2.0", Assets: []Asset{
		{Name: ExeAsset, URL: srv.URL + "/exe"}, {Name: SumsAsset, URL: srv.URL + "/sums"}}}
	err := c.Download(context.Background(), rel, filepath.Join(t.TempDir(), "x.new"))
	if err == nil {
		t.Fatal("no error")
	}
	if len(logged) != 1 || !strings.Contains(logged[0], ou.Hostname()) || strings.Contains(logged[0], "/x") {
		t.Errorf("log = %q", logged)
	}
}

func TestDownloadAllowsExactlyMaxRedirects(t *testing.T) {
	data := []byte("three hops")
	_, rel := redirectServer(t, maxRedirects-1, "", data, data)
	dst := filepath.Join(t.TempDir(), "x.new")
	if err := (&Client{}).Download(context.Background(), rel, dst); err != nil {
		t.Fatal(err)
	}
}

func TestDownloadRefusesRedirectWithPortOrUserinfo(t *testing.T) {
	for _, loc := range []string{"http://u@127.0.0.1/x", "http://127.0.0.1:8443/x"} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, loc, http.StatusFound)
		}))
		useTestRules(t, srv.URL+"/")
		anyPort = false
		rel := Release{Tag: "v0.2.0", Assets: []Asset{
			{Name: ExeAsset, URL: srv.URL + "/exe"}, {Name: SumsAsset, URL: srv.URL + "/sums"}}}
		err := (&Client{}).Download(context.Background(), rel, filepath.Join(t.TempDir(), "x.new"))
		srv.Close()
		if err == nil || !strings.Contains(err.Error(), "not allowed") {
			t.Errorf("%s: err = %v", loc, err)
		}
	}
}

func TestAssetAddressParsed(t *testing.T) {
	good := "https://github.com/Bananenbaas/commander/releases/download/"
	for _, raw := range []string{
		good + "%2e%2e/%2e%2e/x",
		good + "v1/%2e%2e/x",
		"https://u@github.com/Bananenbaas/commander/releases/download/v1/x",
		"https://github.com:8443/Bananenbaas/commander/releases/download/v1/x",
		good + "..",
	} {
		if assetAddressOK(raw) {
			t.Errorf("accepted %q", raw)
		}
	}
	if !assetAddressOK(good + "v1/commander-windows-amd64.exe?x=1") {
		t.Error("refused a normal address")
	}
}

func TestErrorsCarryNoQueryString(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://evil.example/x?token=SECRET", http.StatusFound)
	}))
	useTestRules(t, srv.URL+"/")
	rel := Release{Tag: "v0.2.0", Assets: []Asset{
		{Name: ExeAsset, URL: srv.URL + "/exe?sig=SECRET"}, {Name: SumsAsset, URL: srv.URL + "/sums?sig=SECRET"}}}
	errs := []error{(&Client{}).Download(context.Background(), rel, filepath.Join(t.TempDir(), "a.new"))}
	_, err := (&Client{ListURL: srv.URL + "/l?sig=SECRET"}).Releases(context.Background())
	errs = append(errs, err)
	srv.Close()
	errs = append(errs, (&Client{}).Download(context.Background(), rel, filepath.Join(t.TempDir(), "b.new")))
	_, err = (&Client{ListURL: srv.URL + "/l?sig=SECRET"}).Releases(context.Background())
	errs = append(errs, err)
	for i, err := range errs {
		if err == nil || strings.Contains(err.Error(), "SECRET") || strings.Contains(err.Error(), "?") {
			t.Errorf("error %d = %v", i, err)
		}
	}
}

func TestDownloadRefusesRedirectToHttp(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/x", http.StatusFound)
	}))
	defer srv.Close()
	useTestRules(t, srv.URL+"/")
	redirectScheme = "https"
	rel := Release{Tag: "v0.2.0", Assets: []Asset{
		{Name: ExeAsset, URL: srv.URL + "/exe"}, {Name: SumsAsset, URL: srv.URL + "/sums"}}}
	if err := (&Client{}).Download(context.Background(), rel, filepath.Join(t.TempDir(), "x.new")); err == nil {
		t.Fatal("no error")
	}
}

func TestDownloadRefusesLongRedirectChain(t *testing.T) {
	_, rel := redirectServer(t, maxRedirects+1, "", []byte("d"), []byte("d"))
	err := (&Client{}).Download(context.Background(), rel, filepath.Join(t.TempDir(), "x.new"))
	if err == nil || !strings.Contains(err.Error(), "redirects") {
		t.Fatalf("err = %v", err)
	}
}

func TestReleasesRefusesRedirectToOtherHost(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://evil.example/releases", http.StatusFound)
	}))
	defer srv.Close()
	useTestRules(t, srv.URL+"/")
	redirectScheme = "https"
	c := &Client{ListURL: srv.URL}
	if _, err := c.Releases(context.Background()); err == nil {
		t.Fatal("no error")
	}
}

func TestDefaultRulesForRedirects(t *testing.T) {
	if redirectScheme != "https" || anyPort {
		t.Errorf("scheme %q, any port %v", redirectScheme, anyPort)
	}
	for host, want := range map[string]struct{ asset, api bool }{
		"github.com":                           {asset: true},
		"githubusercontent.com":                {asset: true},
		"release-assets.githubusercontent.com": {asset: true},
		"api.github.com":                       {api: true},
		"gist.github.com":                      {},
		"evilgithubusercontent.com":            {},
		"githubusercontent.com.evil.example":   {},
		"github.com.evil.example":              {},
		"api.github.com.evil.example":          {},
		"":                                     {},
	} {
		if got := assetRedirectHost(host); got != want.asset {
			t.Errorf("a download redirected to %q: allowed %v", host, got)
		}
		if got := apiRedirectHost(host); got != want.api {
			t.Errorf("the release list redirected to %q: allowed %v", host, got)
		}
	}
}
