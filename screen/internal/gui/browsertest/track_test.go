// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sync"
	"testing"
	"time"
)

type comparison struct {
	folder  string
	webs    map[string]web
	found   *differences
	reached *reached

	mu     sync.Mutex
	opened map[string]int
	tracks map[string]*track
	states int
	calls  int
}

type track struct {
	of     *comparison
	name   string
	side   string
	before *track
	looks  []stored
	seen   int
	calls  []made
	met    bool
}

type stored struct {
	where string
	sum   [sha256.Size]byte
	file  string
}

const (
	sideBefore = "before"
	sideAfter  = "after"
)

func newComparison(t *testing.T, before, after web) *comparison {
	return &comparison{
		folder: t.TempDir(),
		webs:   map[string]web{sideBefore: before, sideAfter: after},
		found:  &differences{known: map[string]int{}}, reached: &reached{files: map[string]map[span]function{}},
		opened: map[string]int{}, tracks: map[string]*track{},
	}
}

var comparing sync.Map

func (c *comparison) run(t *testing.T, test func(*testing.T)) {
	t.Helper()
	comparing.Store(t.Name(), c)
	defer comparing.Delete(t.Name())
	t.Run(sideBefore, test)
	t.Run(sideAfter, test)
	c.mu.Lock()
	defer c.mu.Unlock()
	for name, k := range byName(c.tracks) {
		if within, _, _ := splitSide(name); within == t.Name() && !k.met {
			c.found.add("cases", "a window that opened before does not open", name, "", nil)
		}
	}
}

var sideInName = regexp.MustCompile(`^(.*?)/(` + sideBefore + `|` + sideAfter + `)((?:/.*)?)$`)

func splitSide(name string) (test, side, rest string) {
	if m := sideInName.FindStringSubmatch(name); m != nil {
		return m[1], m[2], m[3]
	}
	return "", "", name
}

func trackOf(t testing.TB) *track {
	test, side, rest := splitSide(t.Name())
	found, ok := comparing.Load(test)
	if !ok {
		return nil
	}
	c := found.(*comparison)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.opened[t.Name()]++
	name := test + "/" + sideBefore + rest
	if n := c.opened[t.Name()]; n > 1 {
		name = fmt.Sprintf("%s, window %d", name, n)
	}
	k := &track{of: c, name: name, side: side}
	if side == sideBefore {
		c.tracks[name] = k
		return k
	}
	if k.before = c.tracks[name]; k.before == nil {
		c.found.add("cases", "a window opens that did not open before", name, "", nil)
		k.before = &track{}
	}
	k.before.met = true
	return k
}

func (k *track) web() web {
	if k == nil {
		return nil
	}
	return k.of.webs[k.side]
}

type look struct {
	view    json.RawMessage
	picture []byte
}

func (p *page) look() {
	p.t.Helper()
	if p.track == nil {
		return
	}
	var now look
	p.js("testLook()", &now.view)
	var shot struct{ Data []byte }
	if err := p.pipe.call(p.session, "Page.captureScreenshot", object{"format": "png", "optimizeForSpeed": true}, &shot); err != nil {
		p.t.Fatal(err)
	}
	now.picture = shot.Data
	test, _, rest := splitSide(p.t.Name())
	if err := p.track.add(test+rest+", "+calledFrom(), now); err != nil {
		p.t.Fatal(err)
	}
}

func calledFrom() string {
	pcs := make([]uintptr, 20)
	frames := runtime.CallersFrames(pcs[:runtime.Callers(3, pcs)])
	for {
		f, more := frames.Next()
		if file := filepath.Base(f.File); !more || !slices.Contains([]string{"track_test.go", "page_test.go", "actions_test.go"}, file) {
			return fmt.Sprintf("%s:%d", file, f.Line)
		}
	}
}

func (k *track) add(where string, now look) error {
	sum := sha256.Sum256(append(append([]byte{}, now.view...), now.picture...))
	if k.side == sideBefore {
		file := filepath.Join(k.of.folder, fmt.Sprintf("%x", sum))
		k.looks = append(k.looks, stored{where: where, sum: sum, file: file})
		return now.write(file)
	}
	k.of.mu.Lock()
	k.of.states++
	k.of.mu.Unlock()
	at := k.seen
	k.seen++
	if at >= len(k.before.looks) || k.before.looks[at].sum == sum {
		return nil
	}
	was, err := readLook(k.before.looks[at].file)
	if err != nil {
		return err
	}
	return k.of.found.compare(where, was, now)
}

func (l look) write(file string) error {
	if _, err := os.Stat(file + ".json"); err == nil {
		return nil
	}
	if err := os.WriteFile(file+".png", l.picture, 0o600); err != nil {
		return err
	}
	return os.WriteFile(file+".json", l.view, 0o600)
}

func readLook(file string) (look, error) {
	view, err := os.ReadFile(file + ".json")
	if err != nil {
		return look{}, err
	}
	picture, err := os.ReadFile(file + ".png")
	return look{view: view, picture: picture}, err
}

func (p *page) endTrack() {
	p.t.Helper()
	k := p.track
	if k == nil {
		return
	}
	p.forward(time.Second)
	k.calls = p.calls()
	if k.side == sideBefore {
		return
	}
	p.takeReached()
	c := k.of
	if k.seen != len(k.before.looks) {
		c.found.add("cases", "the case has another number of states", k.name, fmt.Sprintf("%d became %d", len(k.before.looks), k.seen), nil)
	}
	c.mu.Lock()
	c.calls += len(k.calls)
	c.mu.Unlock()
	what, known := compareCalls(k.before.calls, k.calls)
	if what != "" {
		c.found.add("calls", what, k.name, "", nil)
	}
	for _, why := range known {
		c.found.addKnown(why)
	}
}
