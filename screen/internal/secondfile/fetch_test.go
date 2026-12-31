// SPDX-License-Identifier: GPL-2.0-or-later

package secondfile

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/ownfiles"
	"github.com/Bananenbaas/commander/screen/internal/update"
)

func TestFetch(t *testing.T) {
	b := newBench(t)
	var agent string
	b.github.files[ownPath] = func(w http.ResponseWriter, r *http.Request) {
		agent = r.UserAgent()
		fmt.Fprint(w, ownData)
	}
	if got := b.Fetch(t.Context()); got != Fetched {
		t.Errorf("Fetch = %q\n%s", got, b.log)
	}
	b.holds(t, map[string]string{ownName: ownData})
	noted(t, b.at(ownName))
	if notes, _ := appdata.LoadDevicesFiles(); notes[0].Sum != sumText(b.own) {
		t.Errorf("noted with the sum %q", notes[0].Sum)
	}
	if asked := b.github.requests(); !slices.Equal(asked, []string{"github.com" + ownPath}) || agent != "Commander/"+ownTag {
		t.Errorf("asked for %q as %q", asked, agent)
	}
	if got := b.Fetch(t.Context()); got != Fetched || len(b.github.requests()) != 1 {
		t.Errorf("a second Fetch = %q, %q", got, b.github.requests())
	}
}

func TestFetchThatFails(t *testing.T) {
	for name, c := range map[string]struct {
		put  func(t *testing.T, b *bench)
		want Outcome
	}{
		"not on GitHub": {func(_ *testing.T, b *bench) { delete(b.github.files, ownPath) }, Failed},
		"another file":  {func(_ *testing.T, b *bench) { b.github.put(ownPath, "evil") }, Failed},
		"a refused address": {func(_ *testing.T, b *bench) {
			b.github.files[ownPath] = func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, "https://example.invalid/x", http.StatusFound)
			}
		}, Failed},
		"no connection": {func(_ *testing.T, b *bench) {
			b.client.HTTP = &http.Client{Transport: &http.Transport{DialContext: func(context.Context, string, string) (net.Conn, error) {
				return nil, &net.OpError{Op: "dial", Net: "tcp", Err: &net.DNSError{Err: "no such host", Name: "github.com"}}
			}}}
		}, NoInternet},
		"no folder": {func(_ *testing.T, b *bench) {
			f := b.dir
			b.dir = filepath.Join(b.dir, "gone")
			b.File = b.startOwn()
			b.dir = f
		}, CantSave},
		"no folder to lock": {func(_ *testing.T, b *bench) { b.refused = os.ErrPermission }, CantSave},
		"no note":           {func(t *testing.T, _ *bench) { breakSettings(t) }, CantSave},
		"no place for it": {func(_ *testing.T, b *bench) {
			b.promote = refuses
		}, CantSave},
		"gone before it has its name": {func(_ *testing.T, b *bench) {
			b.o.Client = afterIt{b.client, func() {
				for _, path := range b.downloads() {
					os.Remove(path)
				}
			}}
		}, Gone},
		"gone right after it": {func(_ *testing.T, b *bench) {
			b.afterPromotion(func() { os.Remove(b.at(ownName)) })
		}, Gone},
		"another file right after it": {func(t *testing.T, b *bench) {
			b.afterPromotion(func() { b.write(t, ownName, "x") })
		}, Failed},
	} {
		t.Run(name, func(t *testing.T) {
			b := newBench(t)
			c.put(t, b)
			if got := b.Fetch(t.Context()); got != c.want {
				t.Errorf("Fetch = %q, want %q\n%s", got, c.want, b.log)
			}
			if strings.HasPrefix(name, "no note") && len(b.github.requests()) != 0 {
				t.Error("downloaded without a note")
			}
			if len(b.log.all) == 0 {
				t.Error("nothing in the log")
			}
			if len(b.downloads()) > 0 {
				t.Error("the download stays")
			}
			if name != "no note" && !isThere(b.at(ownName)) && name != "gone right after it" {
				noted(t)
			}
			if !b.locked.TryLock() {
				t.Error("the lock stays")
			}
		})
	}
}

func TestFetchLeavesNoNoteOfAFailedDownload(t *testing.T) {
	b := newBench(t)
	b.github.put(ownPath, "evil")
	b.Fetch(t.Context())
	noted(t)
}

func TestFetchCanceled(t *testing.T) {
	b := newBench(t)
	ctx, cancel := context.WithCancel(t.Context())
	b.github.files[ownPath] = func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "MZ")
		w.(http.Flusher).Flush()
		cancel()
		<-r.Context().Done()
	}
	if got := b.Fetch(ctx); got != Failed {
		t.Errorf("Fetch = %q", got)
	}
	b.holds(t, map[string]string{})
}

func TestFetchTooSlow(t *testing.T) {
	b := newBench(t)
	b.fetchLimit = 2 * time.Second
	b.github.files[ownPath] = func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "MZ")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}
	if got := b.Fetch(t.Context()); got != Failed {
		t.Errorf("Fetch = %q", got)
	}
	b.holds(t, map[string]string{})
}

func TestFetchDuringAnUpdate(t *testing.T) {
	b := newBench(t)
	b.locked.Lock()
	if got := b.Fetch(t.Context()); got != Busy {
		t.Errorf("Fetch = %q", got)
	}
	b.write(t, ownName, ownData)
	if got := b.Fetch(t.Context()); got != Fetched {
		t.Errorf("Fetch with the file there = %q", got)
	}
	if b.locked.TryLock() {
		t.Error("the lock of the update was let go")
	}
	if asked := b.github.requests(); len(asked) != 0 {
		t.Errorf("asked for %q", asked)
	}
}

func TestFetchBesideAnotherFetch(t *testing.T) {
	b := newBench(t)
	in, on := make(chan struct{}), make(chan struct{})
	b.github.files[ownPath] = func(w http.ResponseWriter, _ *http.Request) {
		close(in)
		<-on
		fmt.Fprint(w, ownData)
	}
	first := make(chan Outcome)
	go func() { first <- b.Fetch(t.Context()) }()
	<-in
	if got := b.Fetch(t.Context()); got != Busy {
		t.Errorf("the second Fetch = %q", got)
	}
	close(on)
	if got := <-first; got != Fetched {
		t.Errorf("the first Fetch = %q", got)
	}
}

func TestFetchInPlaceOfAWrongFile(t *testing.T) {
	b := newBench(t)
	note(t, b.write(t, ownName, "half"))
	if got := b.Fetch(t.Context()); got != Fetched {
		t.Errorf("Fetch = %q\n%s", got, b.log)
	}
	b.holds(t, map[string]string{ownName: ownData, ownName + ".old-n": "half"})
	noted(t, b.at(ownName))
}

func TestFetchKeepsAFileOfSomeoneElse(t *testing.T) {
	b := newBench(t)
	b.write(t, ownName, "mine")
	b.write(t, ownName+".old", "mine too")
	b.write(t, ownName+".new", "and mine")
	if got := b.Fetch(t.Context()); got != Fetched {
		t.Errorf("Fetch = %q\n%s", got, b.log)
	}
	b.holds(t, map[string]string{ownName: ownData, ownName + ".old": "mine too", ownName + ".old-n": "mine", ownName + ".new": "and mine"})
	noted(t, b.at(ownName))
}

func TestAFailedFetchTouchesNoFileOfSomeoneElse(t *testing.T) {
	b := newBench(t)
	b.write(t, ownName, "mine")
	b.github.put(ownPath, "evil")
	if got := b.Fetch(t.Context()); got != Failed {
		t.Errorf("Fetch = %q", got)
	}
	b.holds(t, map[string]string{ownName: "mine"})
	noted(t)
}

type beforeIt struct {
	Client
	do func(dst string)
}

func (c beforeIt) DownloadSecond(ctx context.Context, tag string, s update.Second, dst string) error {
	c.do(dst)
	return c.Client.DownloadSecond(ctx, tag, s, dst)
}

func TestFetchKeepsAFileThatCameInBetween(t *testing.T) {
	b := newBench(t)
	b.o.Client = beforeIt{b.client, func(dst string) { b.write(t, filepath.Base(dst), "mine") }}
	if got := b.Fetch(t.Context()); got != CantSave {
		t.Errorf("Fetch = %q", got)
	}
	b.holds(t, map[string]string{ownName + ".new-n": "mine"})
	noted(t)
}

func TestARenameThatNeverWorksEndsInTime(t *testing.T) {
	b := newBench(t)
	tries := 0
	b.promote = func(h *ownfiles.Held, to string) error {
		tries++
		return refuses(h, to)
	}
	begin := time.Now()
	if got := b.Fetch(t.Context()); got != CantSave || tries < 2 {
		t.Errorf("Fetch = %q after %d tries", got, tries)
	}
	if d := time.Since(begin); d < b.patience || d > 20*time.Second {
		t.Errorf("gave up after %v", d)
	}
}

func TestByItself(t *testing.T) {
	for _, c := range []struct {
		updated, needed, there, asks bool
	}{
		{updated: false, needed: false},
		{updated: true, needed: false},
		{updated: false, needed: true},
		{updated: true, needed: true, there: true},
		{updated: true, needed: true, asks: true},
	} {
		b := newBench(t)
		delete(b.github.files, ownPath)
		if c.there {
			b.write(t, ownName, ownData)
		}
		got, asked := b.ByItself(t.Context(), c.updated, c.needed)
		if asked != c.asks || c.asks && got != Failed {
			t.Errorf("%+v: %q, %v", c, got, asked)
		}
		b.ByItself(t.Context(), c.updated, c.needed)
		want := 0
		if c.asks {
			want = 1
		}
		if n := len(b.github.requests()); n != want {
			t.Errorf("%+v: %d requests, want %d", c, n, want)
		}
	}
}

func TestTheRightFileThatCameDuringTheDownloadStays(t *testing.T) {
	for name, there := range map[string]string{"nothing": "", "a wrong file": "half"} {
		t.Run(name, func(t *testing.T) {
			b := newBench(t)
			if there != "" {
				b.write(t, ownName, there)
			}
			b.o.Client = afterIt{b.client, func() { b.write(t, ownName, ownData) }}
			b.promote = func(h *ownfiles.Held, to string) error {
				t.Errorf("%s became %s", h.Path(), to)
				return h.MoveToFree(to)
			}
			if got := b.Fetch(t.Context()); got != Fetched {
				t.Errorf("Fetch = %q\n%s", got, b.log)
			}
			b.holds(t, map[string]string{ownName: ownData})
			noted(t)
		})
	}
}
