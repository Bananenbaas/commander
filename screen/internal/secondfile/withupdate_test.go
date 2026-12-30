// SPDX-License-Identifier: GPL-2.0-or-later

package secondfile

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

func sums(entries ...string) []byte {
	var b strings.Builder
	for i := 0; i < len(entries); i += 2 {
		_, sum, _ := strings.Cut(built("", entries[i+1]), ":")
		fmt.Fprintf(&b, "%s  %s\n", sum, entries[i])
	}
	return []byte(b.String())
}

func TestWithUpdate(t *testing.T) {
	b := newBench(t)
	b.write(t, ownName, ownData)
	b.WithUpdate(t.Context(), nextTag, sums("commander-windows-amd64.exe", "x", newName, newData))
	b.holds(t, map[string]string{ownName: ownData, newName: newData})
	noted(t, b.at(newName))
	if asked := b.github.requests(); !slices.Equal(asked, []string{"github.com" + newPath}) {
		t.Errorf("asked for %q", asked)
	}
	if got := b.startNext().Look(); got != Ready {
		t.Errorf("the next Commander sees %v", got)
	}
}

func TestAnUpdateFromACommanderWithoutASecondFile(t *testing.T) {
	b := newBench(t)
	b.start(ownTag, "").WithUpdate(t.Context(), nextTag, sums(newName, newData))
	b.holds(t, map[string]string{newName: newData})
}

func TestAnUpdateThatHasNothingToFetch(t *testing.T) {
	kept := "commander-devices-0.5.0-beta.3.exe"
	for name, c := range map[string]struct {
		tag  string
		sums []byte
		put  map[string]string
		says string
	}{
		"no second file":              {nextTag, sums("commander-windows-amd64.exe", "x"), map[string]string{ownName: ownData}, "0 lines"},
		"two of them":                 {nextTag, sums(newName, newData, ownName, ownData), map[string]string{ownName: ownData}, "2 lines"},
		"a bad version":               {nextTag, sums("commander-devices-9.exe", newData), map[string]string{ownName: ownData}, "no name for a file"},
		"no list at all":              {nextTag, nil, map[string]string{ownName: ownData}, "0 lines"},
		"its own file, unchanged":     {nextTag, sums(ownName, ownData), map[string]string{ownName: ownData}, "unchanged"},
		"another file, unchanged":     {nextTag, sums(kept, "kept"), map[string]string{ownName: ownData, kept: "kept"}, "unchanged"},
		"its own name, other content": {nextTag, sums(ownName, "other"), map[string]string{ownName: ownData}, "another sum"},
		"its own name, file missing":  {nextTag, sums(ownName, "other"), nil, "another sum"},
		"its own name, file wrong":    {nextTag, sums(ownName, "other"), map[string]string{ownName: "wrong"}, "another sum"},
	} {
		t.Run(name, func(t *testing.T) {
			b := newBench(t)
			for file, content := range c.put {
				b.write(t, file, content)
			}
			b.WithUpdate(t.Context(), c.tag, c.sums)
			b.holds(t, c.put)
			noted(t)
			if asked := b.github.requests(); len(asked) != 0 {
				t.Errorf("asked for %q", asked)
			}
			if got := b.log.String(); !strings.Contains(got, c.says) {
				t.Errorf("the log says %q, want %q", got, c.says)
			}
		})
	}
}

func TestItsOwnFileThatIsMissingComesWithTheUpdate(t *testing.T) {
	b := newBench(t)
	b.github.put(downloads+nextTag+"/"+ownName, ownData)
	b.WithUpdate(t.Context(), nextTag, sums(ownName, ownData))
	b.holds(t, map[string]string{ownName: ownData})
	if asked := b.github.requests(); !slices.Equal(asked, []string{"github.com" + downloads + nextTag + "/" + ownName}) {
		t.Errorf("asked for %q", asked)
	}
}

func TestASecondFileOfAnUpdateThatFails(t *testing.T) {
	for name, fail := range map[string]func(t *testing.T, b *bench){
		"not there":    func(_ *testing.T, b *bench) { delete(b.github.files, newPath) },
		"another file": func(_ *testing.T, b *bench) { b.github.put(newPath, "evil") },
		"no place": func(_ *testing.T, b *bench) {
			b.rename = func(from, to string) error {
				return &os.LinkError{Op: "rename", Old: from, New: to, Err: os.ErrPermission}
			}
		},
		"no settings": func(t *testing.T, _ *bench) { breakSettings(t) },
		"too slow": func(_ *testing.T, b *bench) {
			b.updateLimit = 50 * time.Millisecond
			b.github.files[newPath] = func(w http.ResponseWriter, r *http.Request) {
				fmt.Fprint(w, "MZ")
				w.(http.Flusher).Flush()
				<-r.Context().Done()
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			b := newBench(t)
			b.write(t, ownName, ownData)
			fail(t, b)
			b.WithUpdate(t.Context(), nextTag, sums(newName, newData))
			b.holds(t, map[string]string{ownName: ownData})
			if got := b.log.String(); !strings.Contains(got, newName) {
				t.Errorf("the log says %q", got)
			}
		})
	}
}

func TestASecondFileCanceledWithTheUpdate(t *testing.T) {
	b := newBench(t)
	ctx, cancel := context.WithCancel(t.Context())
	b.github.files[newPath] = func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "MZ")
		w.(http.Flusher).Flush()
		cancel()
		<-r.Context().Done()
	}
	b.WithUpdate(ctx, nextTag, sums(newName, newData))
	b.holds(t, map[string]string{})
	noted(t)
}

func TestAnUpdateKeepsAFileOfSomeoneElse(t *testing.T) {
	b := newBench(t)
	b.write(t, newName, "mine")
	b.WithUpdate(t.Context(), nextTag, sums(newName, newData))
	b.holds(t, map[string]string{newName: newData, newName + ".old": "mine"})
	noted(t, b.at(newName))
}

func TestAnUpdateReplacesTheRestOfAnEarlierOne(t *testing.T) {
	b := newBench(t)
	note(t, b.write(t, newName, "half"))
	b.WithUpdate(t.Context(), nextTag, sums(newName, newData))
	b.holds(t, map[string]string{newName: newData})
}
