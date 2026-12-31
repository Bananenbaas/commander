// SPDX-License-Identifier: GPL-2.0-or-later

package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

const secondName = "commander-devices-0.4.0-beta.2.exe"

func TestNamesOfTheSecondFile(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "second-file-names.json"))
	if err != nil {
		t.Fatal(err)
	}
	var names []struct {
		File, Release string
		OK            bool
	}
	if err := json.Unmarshal(raw, &names); err != nil || len(names) < 30 {
		t.Fatalf("%d names, %v", len(names), err)
	}
	digest := strings.Repeat("ab", 32)
	for _, n := range names {
		s, err := PickSecond([]byte(digest+"  "+n.File+"\n"), n.Release)
		if (err == nil) != n.OK || n.OK && (s.Name != n.File || hex.EncodeToString(s.Sum[:]) != digest) {
			t.Errorf("%q in release %q: %q, %v", n.File, n.Release, s.Name, err)
		}
		version := strings.TrimSuffix(strings.TrimPrefix(n.File, "commander-devices-"), ".exe")
		if "commander-devices-"+version+".exe" != n.File {
			continue
		}
		s, err = ParseSecond(version+":"+digest, n.Release)
		if (err == nil) != n.OK || n.OK && (s.Name != n.File || hex.EncodeToString(s.Sum[:]) != digest) {
			t.Errorf("%q built into %q: %q, %v", version, n.Release, s.Name, err)
		}
		if n.OK != IsSecondName(n.File) && n.Release == "v0.5.0" && !strings.Contains(n.File, "0.5.1") {
			t.Errorf("IsSecondName(%q) = %v", n.File, !n.OK)
		}
	}
}

func TestParseSecondRefusesAnotherForm(t *testing.T) {
	digest := strings.Repeat("ab", 32)
	for _, built := range []string{
		"", ":", "0.5.0", "0.5.0:", ":" + digest, "0.5.0:" + digest[1:], "0.5.0:" + digest + "0",
		"0.5.0:" + digest + "\n", "0.5.0: " + digest, "0.5.0:x" + digest[1:], "0.5.0::" + digest, "0.5.0:" + digest + ":1",
	} {
		if s, err := ParseSecond(built, "v0.5.0"); err == nil || s != (Second{}) {
			t.Errorf("%q gave %v, %v", built, s, err)
		}
	}
}

func TestPickSecondWantsOneLine(t *testing.T) {
	good := sumLine([]byte("a"), secondName)
	others := sumLine([]byte("x"), ExeAsset) + sumLine([]byte("y"), "commander-devicetest.exe") + sumLine([]byte("z"), "kb7screen-cli.zip")
	for name, sums := range map[string]string{
		"none":                  others,
		"nothing":               "",
		"two":                   good + others + sumLine([]byte("b"), "commander-devices-0.4.0-beta.1.exe"),
		"the same twice":        good + good,
		"a second, odd one":     good + sumLine([]byte("b"), "Commander-Devices-0.4.0.exe"),
		"no version":            sumLine([]byte("a"), "commander-devices-new.exe"),
		"newer than its own":    sumLine([]byte("a"), "commander-devices-0.4.0.exe"),
		"a sum that is short":   strings.Repeat("a", 63) + "  " + secondName + "\n",
		"a sum that is not hex": strings.Repeat("g", 64) + "  " + secondName + "\n",
	} {
		if s, err := PickSecond([]byte(sums), "v0.4.0-beta.2"); err == nil || s != (Second{}) {
			t.Errorf("%s: %v, %v", name, s, err)
		}
	}
	for name, sums := range map[string]string{
		"plain":            others + good,
		"Windows lines":    strings.ReplaceAll(others+good, "\n", "\r\n"),
		"the form of -b":   strings.Replace(others+good, "  "+secondName, " *"+secondName, 1),
		"without line end": others + strings.TrimSuffix(good, "\n"),
	} {
		if s, err := PickSecond([]byte(sums), "v0.4.0-beta.2"); err != nil || s != (Second{secondName, sha256.Sum256([]byte("a"))}) {
			t.Errorf("%s: %v, %v", name, s, err)
		}
	}
}

type releaseServer struct {
	*httptest.Server
	mu    sync.Mutex
	asked []string
	files map[string]func(w http.ResponseWriter, r *http.Request)
}

func newReleaseServer(t *testing.T) *releaseServer {
	t.Helper()
	s := &releaseServer{files: map[string]func(http.ResponseWriter, *http.Request){}}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.asked = append(s.asked, r.URL.Path)
		answer := s.files[r.URL.Path]
		s.mu.Unlock()
		if answer == nil {
			http.NotFound(w, r)
			return
		}
		answer(w, r)
	}))
	t.Cleanup(s.Close)
	useTestRules(t, s.URL+"/")
	return s
}

func (s *releaseServer) put(path, content string) {
	s.files[path] = func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, content) }
}

func TestDownloadSecond(t *testing.T) {
	s := newReleaseServer(t)
	path := "/v0.4.0-beta.2/" + secondName
	var agent string
	s.files[path] = func(w http.ResponseWriter, r *http.Request) {
		agent = r.UserAgent()
		fmt.Fprint(w, "MZ second")
	}
	dst := filepath.Join(t.TempDir(), "x.new")
	c := &Client{UserAgent: "Commander/v0.4.0-beta.2"}
	err := c.DownloadSecond(context.Background(), "v0.4.0-beta.2", Second{secondName, sha256.Sum256([]byte("MZ second"))}, dst)
	if got, rerr := os.ReadFile(dst); err != nil || string(got) != "MZ second" {
		t.Errorf("%v; the file holds %q, %v", err, got, rerr)
	}
	if !slices.Equal(s.asked, []string{path}) || agent != "Commander/v0.4.0-beta.2" {
		t.Errorf("asked for %q as %q", s.asked, agent)
	}
}

func TestDownloadSecondThatFails(t *testing.T) {
	sum := sha256.Sum256([]byte("good"))
	for name, c := range map[string]struct {
		tag, file string
		answer    func(w http.ResponseWriter, r *http.Request)
		asks      bool
		says      string
	}{
		"not there":    {asks: true, says: "404"},
		"another file": {asks: true, says: "checksum", answer: func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "evil") }},
		"half a file": {asks: true, says: "unexpected EOF", answer: func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", "4")
			fmt.Fprint(w, "go")
		}},
		"too large": {asks: true, says: "larger than 16777216 bytes", answer: func(w http.ResponseWriter, _ *http.Request) {
			w.Write(make([]byte, MaxSecondSize+1))
		}},
		"sent to another host": {asks: true, says: "not allowed", answer: func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "http://example.invalid/x", http.StatusFound)
		}},
		"sent on without end": {asks: true, says: "redirects", answer: func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, r.URL.Path, http.StatusFound)
		}},
		"a release without a version": {tag: "latest", says: "address"},
		"a release that leads away":   {tag: "v1.0.0/../../x", says: "address"},
		"another name":                {file: "commander-devicetest.exe", says: "address"},
	} {
		t.Run(name, func(t *testing.T) {
			s := newReleaseServer(t)
			tag, file := "v0.4.0", secondName
			if c.tag != "" {
				tag = c.tag
			}
			if c.file != "" {
				file = c.file
			}
			if c.answer != nil {
				s.files["/"+tag+"/"+file] = c.answer
			}
			dst := filepath.Join(t.TempDir(), "x.new")
			err := (&Client{}).DownloadSecond(context.Background(), tag, Second{file, sum}, dst)
			if err == nil || !strings.Contains(err.Error(), c.says) || errors.Is(err, ErrNotConnected) {
				t.Errorf("err = %v, want %q", err, c.says)
			}
			if (len(s.asked) > 0) != c.asks {
				t.Errorf("asked for %q", s.asked)
			}
			if _, err := os.Lstat(dst); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("a file stays: %v", err)
			}
		})
	}
}

func TestDownloadSecondTakesTheLargestSize(t *testing.T) {
	s := newReleaseServer(t)
	data := make([]byte, MaxSecondSize)
	s.files["/v0.4.0/"+secondName] = func(w http.ResponseWriter, _ *http.Request) { w.Write(data) }
	if err := (&Client{}).DownloadSecond(context.Background(), "v0.4.0", Second{secondName, sha256.Sum256(data)}, filepath.Join(t.TempDir(), "x.new")); err != nil {
		t.Error(err)
	}
}

func TestDownloadSecondWithoutAConnection(t *testing.T) {
	newReleaseServer(t)
	c := &Client{HTTP: dialing(func(context.Context, string, string) (net.Conn, error) {
		return nil, &net.OpError{Op: "dial", Net: "tcp", Err: &net.DNSError{Err: "no such host", Name: "github.com"}}
	})}
	dst := filepath.Join(t.TempDir(), "x.new")
	if err := c.DownloadSecond(context.Background(), "v0.4.0", Second{Name: secondName}, dst); !errors.Is(err, ErrNotConnected) || !strings.Contains(err.Error(), "no such host") {
		t.Errorf("err = %v, want ErrNotConnected", err)
	}
	if _, err := os.Lstat(dst); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a file stays: %v", err)
	}
}

func TestDownloadSecondCanceled(t *testing.T) {
	s := newReleaseServer(t)
	ctx, cancel := context.WithCancel(context.Background())
	s.files["/v0.4.0/"+secondName] = func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "half")
		w.(http.Flusher).Flush()
		cancel()
		<-r.Context().Done()
	}
	dst := filepath.Join(t.TempDir(), "x.new")
	if err := (&Client{}).DownloadSecond(ctx, "v0.4.0", Second{Name: secondName}, dst); !errors.Is(err, context.Canceled) || errors.Is(err, ErrNotConnected) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
	if _, err := os.Lstat(dst); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a file stays: %v", err)
	}
}

func TestDownloadSecondKeepsAFileThatIsThere(t *testing.T) {
	s := newReleaseServer(t)
	s.put("/v0.4.0/"+secondName, "good")
	dst := filepath.Join(t.TempDir(), "x.new")
	if err := os.WriteFile(dst, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := (&Client{}).DownloadSecond(context.Background(), "v0.4.0", Second{secondName, sha256.Sum256([]byte("good"))}, dst)
	if got, _ := os.ReadFile(dst); !errors.Is(err, fs.ErrExist) || string(got) != "mine" {
		t.Errorf("err = %v; the file holds %q", err, got)
	}
}

func TestDownloadsReachTheDisk(t *testing.T) {
	was := syncFile
	t.Cleanup(func() { syncFile = was })
	var held []string
	syncFile = func(f *os.File) error {
		b, err := os.ReadFile(f.Name())
		held = append(held, string(b))
		return err
	}
	s := newReleaseServer(t)
	s.put("/v0.4.0/"+secondName, "second")
	s.put("/exe", "first")
	s.put("/sums", sumLine([]byte("first"), ExeAsset))
	rel := Release{Tag: "v0.4.0", Assets: []Asset{{Name: ExeAsset, URL: s.URL + "/exe"}, {Name: SumsAsset, URL: s.URL + "/sums"}}}
	one, two := filepath.Join(t.TempDir(), "one.new"), filepath.Join(t.TempDir(), "two.new")
	second := func(dst string) error {
		return (&Client{}).DownloadSecond(context.Background(), "v0.4.0", Second{secondName, sha256.Sum256([]byte("second"))}, dst)
	}
	if err := errors.Join(download(&Client{}, rel, one), second(two)); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(held, []string{"first", "second"}) {
		t.Errorf("flushed with %q", held)
	}
	full := errors.New("the drive is full")
	syncFile = func(*os.File) error { return full }
	for dst, err := range map[string]error{one + "2": download(&Client{}, rel, one+"2"), two + "2": second(two + "2")} {
		if _, serr := os.Lstat(dst); !errors.Is(err, full) || !errors.Is(serr, fs.ErrNotExist) {
			t.Errorf("a download that isn't flushed: %v, the file: %v", err, serr)
		}
	}
}

func TestAReleaseWithTheSecondFileThroughTheUpdate(t *testing.T) {
	s := newReleaseServer(t)
	names := []string{
		"Commander-Setup-0.5.0.exe", "Commander-Portable-0.5.0.zip", ExeAsset, "commander-devicetest.exe",
		"kb7screen-cli.zip", "commander-devices-0.5.0.exe", "LICENSES.zip", SumsAsset,
	}
	rel := Release{Tag: "v0.5.0"}
	sums := ""
	for i, name := range names {
		rel.Assets = append(rel.Assets, Asset{Name: name, URL: s.URL + "/v0.5.0/" + name})
		if i < 6 {
			s.put("/v0.5.0/"+name, name)
			sums += sumLine([]byte(name), name)
		}
	}
	s.put("/v0.5.0/"+SumsAsset, sums)
	picked, ok, err := Pick("v0.4.0-beta.2", []Release{rel})
	if err != nil || !ok {
		t.Fatalf("Pick = %v, %v", ok, err)
	}
	got, err := (&Client{}).Download(context.Background(), picked, filepath.Join(t.TempDir(), "x.new"))
	if err != nil || got.Sum != sha256.Sum256([]byte(ExeAsset)) || string(got.Sums) != sums {
		t.Errorf("Download = %v, %v", got, err)
	}
	if want := []string{"/v0.5.0/" + SumsAsset, "/v0.5.0/" + ExeAsset}; !slices.Equal(s.asked, want) {
		t.Errorf("asked for %q, want %q", s.asked, want)
	}
}

func TestSpareNames(t *testing.T) {
	base := filepath.Join(t.TempDir(), "a.exe.new")
	seen := map[string]bool{}
	for range 200 {
		got, err := SpareName(base)
		if err != nil {
			t.Fatal(err)
		}
		number, err := strconv.Atoi(strings.TrimPrefix(got, base+"-"))
		if err != nil || number < 2 || !IsSpareName(filepath.Base(got), "a.exe.new") || seen[got] {
			t.Fatalf("SpareName = %q", got)
		}
		seen[got] = true
		if err := os.WriteFile(got, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"a.exe", "a.exe.new-", "a.exe.new-x", "a.exe.new2", "a.exe.newer", "a.exe.new--2", "a.exe.new-70000", "b.a.exe.new", ""} {
		if IsSpareName(name, "a.exe.new") {
			t.Errorf("%q is seen as a spare name", name)
		}
	}
}
