// SPDX-License-Identifier: GPL-2.0-or-later

package pluginupdate

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testStore(t *testing.T) Store {
	return New(t.TempDir(), "v0.3.0", time.Now, t.Logf)
}

func release(version, minVersion string) Release {
	return Release{Version: version, Minimum: minVersion, Date: "2026-12-28", Zip: "game.zip", Size: 3, SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte("zip")))}
}

func TestCatalog(t *testing.T) {
	r := release("v1.1.0", "v0.3.0-beta.3")
	r.Changes = strings.Split(strings.Repeat("hi\x00\n"+strings.Repeat("a", 245)+";", 15), ";")
	b, _ := json.Marshal(r)
	data := []byte(fmt.Sprintf(`[42,{"id":"bad","name":"Bad","repo":"http://github.com/x/y"},{"id":"one","name":"Game","repo":"https://github.com/org/game","future":1,"releases":[null,%s]},{"id":"two","name":"Two","repo":"https://github.com/org/repo"}]`, b))
	skipped := 0
	list, err := Parse(data, func(string, ...any) { skipped++ })
	if err != nil || len(list) != 2 || skipped != 3 || len(list["one"].Releases) != 1 {
		t.Fatalf("%v %v %d", list, err, skipped)
	}
	lines := list["one"].Releases[0].Changes
	if len(lines) != 12 || lines[0] != "hi"+strings.Repeat("a", 238) {
		t.Fatal(lines)
	}
	for _, bad := range []string{"null", "[", "{}", strings.Repeat(" ", maxList) + "[]"} {
		if _, err := Parse([]byte(bad), t.Logf); err == nil {
			t.Fatal("accepted invalid list")
		}
	}
	s := testStore(t)
	s.Source = func(_ context.Context, url string) (io.ReadCloser, error) {
		if url != ListURL {
			t.Fatal(url)
		}
		return io.NopCloser(bytes.NewReader(data)), nil
	}
	got, err := s.Check(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	data = []byte("bad")
	if _, err := s.Check(t.Context()); err == nil {
		t.Fatal("accepted bad check")
	}
	cached := s.Cached()
	if !cached.Checked.Equal(got.Checked) || len(cached.Entries) != 2 {
		t.Fatal(cached)
	}
}

func TestOffer(t *testing.T) {
	e := Entry{Releases: []Release{release("v2.0.0", "v0.4.0"), release("v1.1.0", "v0.3.0-beta.3"), release("v1.0.0", "v0.2.0")}}
	for _, tc := range []struct {
		installed, commander, want string
		needs                      bool
	}{
		{"", "v0.4.0", "v2.0.0", false},
		{"v1.0.0", "v0.3.0-beta.3", "v1.1.0", false},
		{"v1.0.0", "v0.3.0-beta.2", "", true},
		{"v1.1.0", "v0.3.0", "", true},
		{"v2.0.0", "v0.4.0", "", false},
		{"v2.1.0", "v0.3.0", "", false},
	} {
		got, needs := e.Choose(tc.installed, tc.commander)
		if got.Version != tc.want || needs != tc.needs {
			t.Errorf("%+v: %s %t", tc, got.Version, needs)
		}
	}
	dir := t.TempDir()
	for _, raw := range []string{`{"id":"x","version":"v1.2.3"}`, `{"id":"game"}`, `{"id":"game","version":"bad"}`} {
		if err := os.WriteFile(filepath.Join(dir, "plugin-release.json"), []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		if Installed(dir, "game") != "" {
			t.Fatal(raw)
		}
	}
}

func TestInvalidRelease(t *testing.T) {
	for _, bad := range []func(*Release){
		func(r *Release) { r.Version = "../v1.0.0" },
		func(r *Release) { r.Minimum = "any" },
		func(r *Release) { r.Date = "2026-02-30" },
		func(r *Release) { r.Zip = "../game.zip" },
		func(r *Release) { r.Zip = "folder\\game.zip" },
		func(r *Release) { r.Zip = "https://github.com/x/y.zip" },
		func(r *Release) { r.Zip = "nul.zip" },
		func(r *Release) { r.Size = 0 },
		func(r *Release) { r.Size = 64<<20 + 1 },
		func(r *Release) { r.SHA256 = strings.Repeat("x", 64) },
	} {
		r := release("v1.0.0", "v0.3.0")
		bad(&r)
		if r.valid() {
			t.Errorf("accepted %+v", r)
		}
	}
	for _, url := range []string{"http://github.com/org/name", "https://github.com:443/org/name", "https://x@github.com/org/name", "https://github.com/org/name?param", "https://github.com/org/name/zip", "https://github.com.evil/org/name"} {
		if repository.MatchString(url) {
			t.Error(url)
		}
	}
}

func TestCheckedBody(t *testing.T) {
	s := testStore(t)
	r := release("v1.1.0", "v0.3.0")
	for _, body := range []string{"zi", "zipcode", "bad", "zip"} {
		s.Source = func(ctx context.Context, url string) (io.ReadCloser, error) {
			if url != "https://github.com/org/repo/releases/download/v1.1.0/game.zip" {
				t.Fatal(url)
			}
			return io.NopCloser(strings.NewReader(body)), nil
		}
		f, err := os.CreateTemp(s.Dir, "asset")
		if err != nil {
			t.Fatal(err)
		}
		err = s.fetch(t.Context(), f, "https://github.com/org/repo", r)
		f.Close()
		if (err == nil) != (body == "zip") {
			t.Errorf("%s: %v", body, err)
		}
	}
}

func TestTheListAsItIsWritten(t *testing.T) {
	if ListURL != "https://raw.githubusercontent.com/Bananenbaas/commander-plugins/main/plugins.json" {
		t.Fatal(ListURL)
	}
	const list = `[{"id":"star-citizen","name":"SC Link","repo":"https://github.com/Bananenbaas/commander-plugin-star-citizen","description":"Live.","releases":[
		{"version":"v1.1.0","min_commander":"v0.3.0-beta.3","date":"2026-12-28","zip":"star-citizen-1.1.0.zip","size":12345678,
		"sha256":"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef","changes":["One \u202etxt.exe line."]}]}]`
	entries, err := Parse([]byte(list), t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	got, needs := entries["star-citizen"].Choose("v1.0.0", "v0.4.0-beta.1")
	if needs || got.Version != "v1.1.0" || got.Size != 12345678 || len(got.Changes) != 1 || got.Changes[0] != "One txt.exe line." {
		t.Fatal(got, needs)
	}
}

func TestAvailableText(t *testing.T) {
	raw := []map[string]string{{
		"id": "item", "name": "\u2066\n" + strings.Repeat("界", 66),
		"description": "A\t\u202e" + strings.Repeat("B", 222),
		"repo":        "https://github.com/org/item",
	}}
	b, err := json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	list, err := Parse(b, t.Logf)
	if err != nil || list["item"].Name != strings.Repeat("界", 64) || list["item"].Description != "A"+strings.Repeat("B", 199) {
		t.Fatal(list, err)
	}
}
