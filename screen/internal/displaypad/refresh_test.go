// SPDX-License-Identifier: GPL-2.0-or-later

package displaypad

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/layout"
)

func onDraw(t *testing.T, fn func(n int)) *int {
	t.Helper()
	n := new(int)
	t.Cleanup(func() { keyPicture = KeyPicture })
	keyPicture = func(b *layout.Button) (*image.NRGBA, error) {
		*n++
		if fn != nil {
			fn(*n)
		}
		return KeyPicture(b)
	}
	return n
}

type shownPad struct {
	*loop
	pad    *fakePad
	runner *fakeRunner
	log    *logBook
}

func showKeys(t *testing.T, look func(layout.Button) layout.Button, buttons ...layout.Button) *shownPad {
	t.Helper()
	p := &shownPad{pad: newFakePad(), runner: &fakeRunner{}, log: &logBook{}}
	tr, err := p.pad.Open()
	if err != nil {
		t.Fatal(err)
	}
	p.loop = &loop{
		d:    Deps{Steps: p.runner, Look: look, Answer: patience, Retry: time.Second, Judge: &device.Judge{}},
		logf: p.log.logf, held: map[int]action.Press{}, t: tr, ready: true,
		setup: setupWith(map[string][]layout.Button{"desktop.toml": buttons}),
	}
	p.sendKeys("desktop.toml", true)
	if p.shown != "desktop.toml" {
		t.Fatal("the keys were not sent")
	}
	return p
}

func settleAtOnce(t *testing.T) {
	t.Helper()
	was := settledAfter
	t.Cleanup(func() { settledAfter = was })
	settledAfter = 0
}

func (p *shownPad) gapOver() { p.sentAt = [Keys]time.Time{} }

func (p *shownPad) gapStays() {
	for k := range p.sentAt {
		p.sentAt[k] = time.Now().Add(time.Hour)
	}
}

func (p *shownPad) refreshed() [][]byte {
	before := len(p.pad.writes())
	p.refresh()
	return commands(p.pad.writes()[before:])
}

func twelve(at func(k int) layout.Button) []layout.Button {
	out := make([]layout.Button, Keys)
	for k := range out {
		out[k] = at(k)
	}
	return out
}

func titled(titles *[Keys]string) func(layout.Button) layout.Button {
	return func(b layout.Button) layout.Button {
		if b.Shows != nil {
			b.Title = titles[b.Position]
		}
		return b
	}
}

func solidPNG(t *testing.T, path string, c color.NRGBA, mod time.Time) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join((&png.Encoder{CompressionLevel: png.NoCompression}).Encode(f, img), f.Close(), os.Chtimes(path, mod, mod)); err != nil {
		t.Fatal(err)
	}
}

func TestOnlyTheValueSymbolChanges(t *testing.T) {
	settleAtOnce(t)
	dir := t.TempDir()
	up, down := filepath.Join(dir, "up.png"), filepath.Join(dir, "down.png")
	old := time.Now().Add(-time.Hour)
	solidPNG(t, up, color.NRGBA{A: 255}, old)
	solidPNG(t, down, color.NRGBA{A: 128}, old)
	symbol := up
	p := showKeys(t, func(b layout.Button) layout.Button {
		b.Title, b.Symbol = "Gear", symbol
		return b
	}, pluginButton(4))
	for _, step := range []struct {
		path string
		sent int
	}{{up, 0}, {down, 1}, {down, 0}, {up, 1}} {
		symbol = step.path
		p.gapOver()
		if got := p.refreshed(); len(got) != step.sent || len(got) == 1 && !reflect.DeepEqual(got[0], keyCommand(4)) {
			t.Errorf("with %q: % x sent, want %d keys", symbol, got, step.sent)
		}
	}
}

func TestOnlyTheStrengthOfTheIconChanges(t *testing.T) {
	settleAtOnce(t)
	path := filepath.Join(t.TempDir(), "gear.png")
	solidPNG(t, path, color.NRGBA{A: 255}, time.Now().Add(-time.Hour))
	dim := false
	p := showKeys(t, func(b layout.Button) layout.Button {
		b.Symbol, b.Dim = path, dim
		return b
	}, pluginButton(4))
	for _, step := range []struct {
		dim  bool
		sent int
	}{{false, 0}, {true, 1}, {true, 0}, {false, 1}} {
		dim = step.dim
		p.gapOver()
		if got := p.refreshed(); len(got) != step.sent || len(got) == 1 && !reflect.DeepEqual(got[0], keyCommand(4)) {
			t.Errorf("dimmed %v: % x sent, want %d keys", dim, got, step.sent)
		}
	}
}

func TestOneChangedValueDrawsOneKey(t *testing.T) {
	var titles [Keys]string
	drawn := onDraw(t, nil)
	p := showKeys(t, titled(&titles), twelve(pluginButton)...)
	p.gapOver()
	*drawn = 0
	if got := p.refreshed(); *drawn != 0 || len(got) != 0 {
		t.Errorf("no value changed: %d keys drawn, % x sent", *drawn, got)
	}
	titles[4] = "50"
	*drawn = 0
	if got := p.refreshed(); *drawn != 1 || !reflect.DeepEqual(got, [][]byte{keyCommand(4)}) {
		t.Errorf("one value changed: %d keys drawn, want 1; % x sent", *drawn, got)
	}
}

func TestValueHeldByKeyGapIsSentAfterIt(t *testing.T) {
	var titles [Keys]string
	p := showKeys(t, titled(&titles), pluginButton(4))
	p.gapStays()
	titles[4] = "50"
	if got := p.refreshed(); len(got) != 0 || p.redrawAt != p.sentAt[4].Add(KeyGap) {
		t.Fatalf("within the gap: % x sent, due %v", got, p.redrawAt)
	}
	p.gapOver()
	if got := p.refreshed(); !reflect.DeepEqual(got, [][]byte{keyCommand(4)}) || !p.redrawAt.IsZero() {
		t.Fatalf("after the gap: % x sent, due %v", got, p.redrawAt)
	}
	p.gapStays()
	titles[4] = "60"
	p.refresh()
	titles[4] = "50"
	if got := p.refreshed(); len(got) != 0 || !p.redrawAt.IsZero() {
		t.Fatalf("back to what the key shows: % x sent, due %v", got, p.redrawAt)
	}
}

func TestChangedFileIsShownAtTheNextSignal(t *testing.T) {
	settleAtOnce(t)
	blue := color.NRGBA{B: 0xff, A: 0xff}
	old := time.Now().Add(-time.Hour)
	for name, button := range map[string]func(path string) layout.Button{
		"picture": func(path string) layout.Button { return layout.Button{Position: 2, Picture: path} },
		"symbol":  func(path string) layout.Button { return layout.Button{Position: 2, Color: red, Symbol: path} },
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "p.png")
			solidPNG(t, path, red, old)
			p := showKeys(t, nil, button(path))
			next := func(what string, want int) {
				t.Helper()
				p.gapOver()
				if got := p.refreshed(); len(got) != want {
					t.Errorf("%s: %d keys sent, want %d", what, len(got), want)
				}
			}
			next("nothing changed", 0)
			solidPNG(t, path, color.NRGBA{G: 0xff, A: 0x80}, old.Add(time.Second))
			next("another file", 1)
			next("the same file", 0)
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			next("no file", 1)
			next("still no file", 0)
			solidPNG(t, path, blue, old.Add(time.Second))
			next("the file is back", 1)
			if n := strings.Count(strings.Join(p.log.all(), "\n"), "cannot be drawn"); n != 1 {
				t.Errorf("%d lines about the missing file, want 1", n)
			}
		})
	}
}

func TestChangedFontFileIsShownAtTheNextSignal(t *testing.T) {
	settleAtOnce(t)
	path := filepath.Join(t.TempDir(), "f.ttf")
	font := func(name string) {
		t.Helper()
		data, err := os.ReadFile(filepath.Join("..", "picture", "fonts", name))
		if err != nil {
			t.Fatal(err)
		}
		old := time.Now().Add(-time.Hour)
		if err := errors.Join(os.WriteFile(path, data, 0o644), os.Chtimes(path, old, old)); err != nil {
			t.Fatal(err)
		}
	}
	font("Rajdhani-SemiBold.ttf")
	p := showKeys(t, nil, layout.Button{Position: 2, Color: red, Title: "Jump", Font: path})
	p.gapOver()
	if got := p.refreshed(); len(got) != 0 {
		t.Errorf("nothing changed: %d keys sent", len(got))
	}
	font("ShareTechMono-Regular.ttf")
	if got := p.refreshed(); len(got) != 1 {
		t.Errorf("another font file: %d keys sent, want 1", len(got))
	}
}

func TestFileWrittenTwiceAtOnceIsShown(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.png")
	now := time.Now()
	solidPNG(t, path, red, now)
	size := fileSize(t, path)
	p := showKeys(t, nil, layout.Button{Position: 2, Picture: path})
	solidPNG(t, path, color.NRGBA{G: 0xff, A: 0xff}, now)
	if fileSize(t, path) != size {
		t.Fatal("the two files differ in size")
	}
	p.gapOver()
	if got := p.refreshed(); len(got) != 1 {
		t.Errorf("%d keys sent, want 1", len(got))
	}
}

func fileSize(t *testing.T, path string) int64 {
	t.Helper()
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return fi.Size()
}

func TestReloadReadsEveryPictureAgain(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.png")
	old := time.Now().Add(-time.Hour)
	solidPNG(t, path, red, old)
	p := showKeys(t, nil, layout.Button{Position: 2, Picture: path})
	p.d.Load = func() (*Setup, error) { return p.setup, nil }
	p.bright = p.setup.Pad.Brightness
	solidPNG(t, path, color.NRGBA{G: 0xff, A: 0xff}, old)
	drawn := onDraw(t, nil)
	before := len(p.pad.writes())
	p.reloaded()
	if got := commands(p.pad.writes()[before:]); *drawn != Keys || !reflect.DeepEqual(got, [][]byte{keyCommand(2)}) {
		t.Errorf("%d keys drawn, % x sent", *drawn, got)
	}
}

func TestPictureThatFailedIsTriedAtEverySignal(t *testing.T) {
	settleAtOnce(t)
	path := filepath.Join(t.TempDir(), "p.png")
	old := time.Now().Add(-time.Hour)
	if err := errors.Join(os.WriteFile(path, []byte("no picture"), 0o644), os.Chtimes(path, old, old)); err != nil {
		t.Fatal(err)
	}
	drawn := onDraw(t, nil)
	p := showKeys(t, nil, layout.Button{Position: 2, Picture: path})
	*drawn = 0
	for i := 0; i < 3; i++ {
		if got := p.refreshed(); len(got) != 0 {
			t.Errorf("% x sent for a key that is black already", got)
		}
	}
	if *drawn < 3 {
		t.Errorf("tried %d times at 3 signals", *drawn)
	}
	if n := len(p.log.all()); n != 1 {
		t.Errorf("%d lines, want 1: %q", n, p.log.all())
	}
}

func TestPressIsTakenBetweenTwoKeys(t *testing.T) {
	var titles [Keys]string
	p := showKeys(t, titled(&titles), twelve(func(k int) layout.Button {
		b := pluginButton(k)
		b.Action = tapButton(k, "a.exe").Action
		return b
	})...)
	for k := range titles {
		titles[k] = fmt.Sprint(k)
	}
	p.gapStays()
	at := 0
	onDraw(t, func(n int) {
		if n == 1 {
			p.pad.press(7)
		}
		if at == 0 && len(p.runner.list()) > 0 {
			at = n
		}
	})
	if got := p.refreshed(); len(got) != 0 {
		t.Fatalf("% x sent within the gap", got)
	}
	if at != 2 {
		t.Errorf("the press during the first of twelve keys was acted on before drawing key number %d, want 2", at)
	}
}

func TestConfirmIsKeptWhileKeysAreDrawn(t *testing.T) {
	var titles [Keys]string
	p := showKeys(t, titled(&titles), twelve(func(k int) layout.Button {
		b := pluginButton(k)
		b.Action, b.Confirm = tapButton(k, "a.exe").Action, 30*time.Millisecond
		return b
	})...)
	for k := range titles {
		titles[k] = fmt.Sprint(k)
	}
	p.gapStays()
	onDraw(t, func(n int) {
		switch n {
		case 1:
			p.pad.press(7)
		case 3:
			time.Sleep(60 * time.Millisecond)
		case 4:
			p.pad.press()
		}
	})
	p.refresh()
	if got := p.runner.list(); len(got) != 1 {
		t.Errorf("steps %q after a press held longer than its Confirm", got)
	}
}

func TestReadFailsBetweenTwoKeys(t *testing.T) {
	var titles [Keys]string
	p := showKeys(t, titled(&titles), twelve(pluginButton)...)
	for k := range titles {
		titles[k] = fmt.Sprint(k)
	}
	p.gapOver()
	onDraw(t, func(n int) {
		if n == 1 {
			p.pad.set(func(f *fakePad) { f.readErr = errFakeClosed })
		}
	})
	p.refresh()
	if p.t != nil || p.ready || p.pad.isOpen() {
		t.Error("the DisplayPad is still in use after a read failed")
	}
	if n := len(p.log.all()); n != 1 {
		t.Errorf("%d lines, want 1: %q", n, p.log.all())
	}
}

func TestValueNotTakenStartsAgainWithAllTwelve(t *testing.T) {
	var mu sync.Mutex
	value := "74"
	h := start(t, setupWith(map[string][]layout.Button{"desktop.toml": {pluginButton(4)}}), func(h *harness) {
		h.values = make(chan struct{}, 1)
		h.look = func(b layout.Button) layout.Button {
			mu.Lock()
			defer mu.Unlock()
			b.Title = value
			return b
		}
	})
	h.until("twelve pictures", func() bool { return picturesComplete(h.pad.writes()) })
	h.until("the status", func() bool { return h.status().Connected })
	h.pad.set(func(f *fakePad) { f.noTake = true })
	mu.Lock()
	value = "50"
	mu.Unlock()
	h.values <- struct{}{}
	h.until("the failure", func() bool { return h.status().PicturesFailed })
	h.pad.set(func(f *fakePad) { f.noTake = false })
	h.until("the pictures", func() bool { s := h.status(); return s.Connected && !s.PicturesFailed })
	h.stop()
	cs := commands(h.pad.writes())
	want := [][]byte{startCommand(), brightnessCommand(40)}
	for k := 0; k < Keys; k++ {
		want = append(want, keyCommand(k))
	}
	if got := cs[len(cs)-len(want):]; !reflect.DeepEqual(got, want) {
		t.Errorf("after the failure % x", got)
	}
}

func TestPressIsTakenWhileValuesKeepComing(t *testing.T) {
	for _, at := range []int{0, 5, Keys - 1} {
		t.Run(fmt.Sprint("position ", at), func(t *testing.T) { pressWhileValuesKeepComing(t, at, false) })
		t.Run(fmt.Sprint("position ", at, " with the same picture"), func(t *testing.T) { pressWhileValuesKeepComing(t, at, true) })
	}
}

func pressWhileValuesKeepComing(t *testing.T, at int, samePicture bool) {
	b := pluginButton(at)
	b.Action = tapButton(at, "a.exe").Action
	var h *harness
	looks, pressed, polls, drawn, allowed := 0, 0, 0, 0, 0
	acted, over := false, make(chan struct{})
	onDraw(t, func(n int) {
		time.Sleep(30 * time.Millisecond)
		if n == Keys+3 {
			pressed, polls = n, h.polls()
			h.pad.press(at)
		}
		if pressed == 0 || drawn > 0 {
			return
		}
		acted = len(h.runner.list()) > 0
		if most := 2 + h.polls() - polls; acted || n-pressed > most {
			drawn, allowed = n-pressed, most
			close(over)
		}
	})
	if samePicture {
		draw := keyPicture
		keyPicture = func(b *layout.Button) (*image.NRGBA, error) {
			_, err := draw(b)
			return nil, err
		}
	}
	start(t, setupWith(map[string][]layout.Button{"desktop.toml": {b}}), func(s *harness) {
		h = s
		s.poll = 500 * time.Millisecond
		s.values = make(chan struct{}, 1)
		s.look = func(b layout.Button) layout.Button {
			looks++
			b.Title = fmt.Sprint(looks)
			if drawn == 0 {
				select {
				case s.values <- struct{}{}:
				default:
				}
			}
			return b
		}
	})
	select {
	case <-over:
	case <-time.After(patience):
		t.Fatal("the press was not taken")
	}
	h.quiet()
	h.stop()
	if !acted || drawn > allowed {
		t.Errorf("acted on %v, %d pictures after the press, want at most %d", acted, drawn, allowed)
	}
	if got := h.runner.list(); len(got) != 1 {
		t.Errorf("steps %q for one press", got)
	}
}

type hookedPad struct {
	Transport
	sending func()
}

func (h *hookedPad) WriteData(r []byte) error {
	h.sending()
	return h.Transport.WriteData(r)
}

type hookedRunner struct {
	*fakeRunner
	tapped func()
}

func (h *hookedRunner) Tap(steps []action.Step, p action.Press, what string) {
	h.tapped()
	h.fakeRunner.Tap(steps, p, what)
}

func TestValueThatComesDuringARefreshIsShown(t *testing.T) {
	for name, arm := range map[string]func(t *testing.T, p *shownPad, value func()){
		"a key is drawn": func(t *testing.T, p *shownPad, value func()) {
			onDraw(t, func(n int) {
				if n == 2 {
					value()
				}
			})
		},
		"a drawing gives the same picture": func(t *testing.T, p *shownPad, value func()) {
			n := onDraw(t, nil)
			draw := keyPicture
			keyPicture = func(b *layout.Button) (*image.NRGBA, error) {
				if *n >= Keys {
					return draw(b)
				}
				same := *b
				same.Title = ""
				img, err := draw(&same)
				if *n == Keys {
					value()
				}
				return img, err
			}
		},
		"a press is handled": func(t *testing.T, p *shownPad, value func()) {
			p.d.Pressed = func(layout.PluginValue, string, bool) { value() }
			onDraw(t, func(n int) {
				if n == 1 {
					p.pad.press(7)
				}
			})
		},
		"a hold is checked": func(t *testing.T, p *shownPad, value func()) {
			p.d.Steps = &hookedRunner{p.runner, value}
			onDraw(t, func(n int) {
				switch n {
				case 1:
					p.pad.press(7)
				case 3:
					time.Sleep(20 * time.Millisecond)
				}
			})
		},
		"a picture is sent": func(t *testing.T, p *shownPad, value func()) {
			p.t = &hookedPad{p.t, value}
		},
	} {
		t.Run(name, func(t *testing.T) {
			var titles [Keys]string
			p := showKeys(t, titled(&titles), twelve(func(k int) layout.Button {
				b := pluginButton(k)
				b.Action, b.Confirm = tapButton(k, "a.exe").Action, 10*time.Millisecond
				return b
			})...)
			values := make(chan struct{}, 1)
			p.d.Values = values
			came := false
			arm(t, p, func() {
				if came {
					return
				}
				came = true
				titles[0], titles[Keys-1] = "new", "new"
				values <- struct{}{}
			})
			for k := range titles {
				titles[k] = fmt.Sprint(k)
			}
			p.gapOver()
			values <- struct{}{}
			p.events()
			if !came {
				t.Fatal("no value came during the refresh")
			}
			p.events()
			if !p.redrawAt.IsZero() {
				p.gapOver()
				p.refresh()
			}
			for _, k := range []int{0, Keys - 1} {
				b := pluginButton(k)
				b.Title = "new"
				img, err := KeyPicture(&b)
				if err != nil {
					t.Fatal(err)
				}
				if !p.have[k] || p.sent[k] != sha256.Sum256(keyData(img)) {
					t.Errorf("key %d does not show the value that came last", k)
				}
			}
		})
	}
}

func TestPollGoesOnWhileValuesKeepComing(t *testing.T) {
	looks := 0
	h := start(t, setupWith(map[string][]layout.Button{"desktop.toml": {pluginButton(Keys - 1)}}), func(h *harness) {
		h.values = make(chan struct{}, 1)
		h.look = func(b layout.Button) layout.Button {
			looks++
			b.Title = fmt.Sprint(looks)
			select {
			case h.values <- struct{}{}:
			default:
			}
			return b
		}
	})
	h.until("twelve pictures", func() bool { return picturesComplete(h.pad.writes()) })
	h.setRunning("Base Camp.exe", true)
	h.until("Base Camp", func() bool { return h.status().BaseCamp })
}

func TestOtherFileWithTheSameSizeAndTimeIsShown(t *testing.T) {
	settleAtOnce(t)
	green := color.NRGBA{G: 0xff, A: 0xff}
	old := time.Now().Add(-time.Hour)
	for name, replace := range map[string]func(t *testing.T, path string){
		"written over": func(t *testing.T, path string) { solidPNG(t, path, green, old) },
		"renamed over": func(t *testing.T, path string) {
			solidPNG(t, path+".new", green, old)
			if err := os.Rename(path+".new", path); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "p.png")
			solidPNG(t, path, red, old)
			p := showKeys(t, nil, layout.Button{Position: 2, Picture: path})
			p.gapOver()
			drawn := onDraw(t, nil)
			if got := p.refreshed(); *drawn != 0 || len(got) != 0 {
				t.Errorf("the same file: %d keys drawn, %d sent", *drawn, len(got))
			}
			replace(t, path)
			if got := p.refreshed(); len(got) != 1 {
				t.Errorf("%d keys sent, want 1", len(got))
			}
		})
	}
}

func TestPressAfterTheLockNoticeRunsNothing(t *testing.T) {
	var titles [Keys]string
	p := showKeys(t, titled(&titles), twelve(func(k int) layout.Button {
		b := pluginButton(k)
		b.Action = tapButton(k, "a.exe").Action
		return b
	})...)
	locks := make(chan bool, 16)
	p.d.Locks = locks
	for k := range titles {
		titles[k] = fmt.Sprint(k)
	}
	onDraw(t, func(n int) {
		if n == 1 {
			locks <- true
			p.pad.press(7)
		}
	})
	p.refresh()
	p.events()
	if got := p.runner.list(); len(got) != 0 || !p.locked {
		t.Errorf("locked %v, steps %q after the lock notice", p.locked, got)
	}
}

func TestConfigurationThatDoesNotLoadKeepsTheLastOne(t *testing.T) {
	p := showKeys(t, nil, tapButton(3, "a.exe"))
	was := p.setup
	p.d.Load = func() (*Setup, error) { return nil, errors.New("not loaded") }
	before := len(p.pad.writes())
	p.reloaded()
	if p.setup != was {
		t.Error("a configuration that does not load took the place of the last one")
	}
	if got := p.pad.writes()[before:]; len(got) != 0 {
		t.Errorf("%d reports sent", len(got))
	}
}

type deafToBrightness struct{ *fakePad }

func (d deafToBrightness) WriteCommand(r []byte) error {
	d.set(func(f *fakePad) { f.silent = r[0] == 0x12 })
	return d.fakePad.WriteCommand(r)
}

func TestUnansweredBrightnessStillSendsThePictures(t *testing.T) {
	p := showKeys(t, nil)
	p.t = deafToBrightness{p.pad}
	p.d.Load = func() (*Setup, error) {
		return setupWith(map[string][]layout.Button{"desktop.toml": {tapButton(3, "a.exe")}}), nil
	}
	for _, want := range [][][]byte{{brightnessCommand(40), keyCommand(3)}, {brightnessCommand(40)}} {
		before := len(p.pad.writes())
		p.reloaded()
		if got := commands(p.pad.writes()[before:]); !reflect.DeepEqual(got, want) {
			t.Fatalf("sent % x, want % x", got, want)
		}
		if p.t == nil || p.failed {
			t.Fatal("the DisplayPad was closed for its brightness")
		}
	}
}

func TestCommandOutsideTheProtocolIsNotWritten(t *testing.T) {
	p := showKeys(t, nil)
	p.d.Answer = 50 * time.Millisecond
	before := len(p.pad.writes())
	for _, c := range [][]byte{command(0x11), brightnessCommand(101), keyCommand(Keys)} {
		if err := p.command(c); !errors.Is(err, errRefused) {
			t.Errorf("% x: %v", c[:5], err)
		}
		if err := p.image(c, keyData(nil)); !errors.Is(err, errRefused) {
			t.Errorf("% x with a picture: %v", c[:5], err)
		}
	}
	if got := p.pad.writes()[before:]; len(got) != 0 {
		t.Errorf("%d reports written", len(got))
	}
}

func confirmKeys(t *testing.T, after time.Duration) *shownPad {
	t.Helper()
	var titles [Keys]string
	p := showKeys(t, titled(&titles), twelve(func(k int) layout.Button {
		b := pluginButton(k)
		b.Action, b.Confirm = tapButton(k, "a.exe").Action, after
		return b
	})...)
	for k := range titles {
		titles[k] = fmt.Sprint(k)
	}
	p.gapStays()
	return p
}

func TestReleaseDuringASlowDrawingEndsTheConfirm(t *testing.T) {
	for name, reports := range map[string]func(p *shownPad){
		"released":                func(p *shownPad) { p.pad.press() },
		"another key, released":   func(p *shownPad) { p.pad.press(7, 3); p.pad.press(3); p.pad.press() },
		"released, pressed again": func(p *shownPad) { p.pad.press(); p.pad.press(7); p.pad.press() },
	} {
		t.Run(name, func(t *testing.T) {
			p := confirmKeys(t, 500*time.Millisecond)
			onDraw(t, func(n int) {
				switch n {
				case 1:
					p.pad.press(7)
				case 3:
					reports(p)
					time.Sleep(600 * time.Millisecond)
				}
			})
			p.refresh()
			if got := p.runner.list(); len(got) != 0 {
				t.Errorf("steps %q for a key released before its Confirm was over", got)
			}
		})
	}
}

func TestReleaseWaitingForTheLoopEndsTheConfirm(t *testing.T) {
	p := confirmKeys(t, 20*time.Millisecond)
	p.pad.press(7)
	p.read(patience)
	p.pad.press()
	time.Sleep(40 * time.Millisecond)
	if _, waits := p.confirmDue(); waits || p.confirm != nil {
		t.Error("the press still waits for its Confirm after the release")
	}
	if got := p.runner.list(); len(got) != 0 {
		t.Errorf("steps %q", got)
	}
}

func TestConfirmDueWhileALockNoticeWaitsRunsNothing(t *testing.T) {
	p := confirmKeys(t, 20*time.Millisecond)
	locks := make(chan bool, 16)
	p.d.Locks = locks
	p.pad.press(7)
	p.read(patience)
	locks <- true
	time.Sleep(40 * time.Millisecond)
	p.confirmDue()
	p.events()
	p.confirmDue()
	if got := p.runner.list(); len(got) != 0 || !p.locked {
		t.Errorf("locked %v, steps %q after the lock notice", p.locked, got)
	}
}

func TestReadFailsWhileAConfirmIsDue(t *testing.T) {
	p := confirmKeys(t, 20*time.Millisecond)
	p.pad.press(7)
	p.read(patience)
	p.pad.set(func(f *fakePad) { f.readErr = errFakeClosed })
	time.Sleep(40 * time.Millisecond)
	p.refresh()
	p.confirmDue()
	p.read(0)
	if got := p.runner.list(); len(got) != 0 || p.t != nil {
		t.Errorf("steps %q, open %v", got, p.t != nil)
	}
}

func TestAnotherPressThatWaitsKeepsTheConfirmThatIsDue(t *testing.T) {
	for name, tt := range map[string]struct {
		waiting [][]int
		steps   []string
	}{
		"both stay down":                     {[][]int{{7, 3}}, []string{"7", "3"}},
		"the first is let go after":          {[][]int{{7, 3}, {3}}, []string{"3"}},
		"the first is let go before":         {[][]int{{}, {3}}, []string{"3"}},
		"the first is let go and down again": {[][]int{{7, 3}, {3}, {7, 3}}, []string{"7"}},
		"the second is let go":               {[][]int{{7, 3}, {7}}, []string{"7"}},
	} {
		t.Run(name, func(t *testing.T) {
			p := confirmKeys(t, 200*time.Millisecond)
			p.pad.press(7)
			p.read(patience)
			for _, keys := range tt.waiting {
				p.pad.press(keys...)
			}
			for range 2 {
				time.Sleep(220 * time.Millisecond)
				p.confirmDue()
				for p.read(time.Millisecond) {
				}
			}
			var want []string
			for _, k := range tt.steps {
				want = append(want, "tap a.exe at DisplayPad position "+k)
			}
			if got := p.runner.list(); !reflect.DeepEqual(got, want) {
				t.Errorf("steps %q, want %q", got, want)
			}
		})
	}
}

type queuedReports struct {
	Transport
	taken int
	flood time.Time
}

func (q *queuedReports) Read(timeout time.Duration) ([]byte, error) {
	if time.Now().Before(q.flood) {
		return command(0x99), nil
	}
	if q.taken >= 64 && timeout <= 0 {
		return nil, ErrTimeout
	}
	q.taken++
	return q.Transport.Read(timeout)
}

func TestConfirmWaitsForEveryReportThatWasWaiting(t *testing.T) {
	for name, tt := range map[string]struct {
		others  int
		release bool
		flood   time.Duration
		steps   int
	}{
		"a release after hundreds of others": {others: 600, release: true},
		"only hundreds of others":            {others: 600, steps: 1},
		"others without an end":              {flood: 400 * time.Millisecond},
	} {
		t.Run(name, func(t *testing.T) {
			p := confirmKeys(t, 20*time.Millisecond)
			p.pad.press(7)
			p.read(patience)
			for range tt.others {
				p.pad.in <- command(0x99)
			}
			if tt.release {
				p.pad.press()
			}
			time.Sleep(40 * time.Millisecond)
			p.t = &queuedReports{Transport: p.t, flood: time.Now().Add(tt.flood)}
			p.confirmDue()
			time.Sleep(time.Until(p.t.(*queuedReports).flood))
			p.confirmDue()
			if got := p.runner.list(); len(got) != tt.steps {
				t.Errorf("steps %q, want %d", got, tt.steps)
			}
		})
	}
}
