// SPDX-License-Identifier: GPL-2.0-or-later

package displaypad

import (
	"bytes"
	"errors"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/procs"
	"github.com/Bananenbaas/commander/screen/internal/run"
)

var errBroken = errors.New("it failed")

type breakable struct {
	mu        sync.Mutex
	broken    bool
	dangerous bool
	turns     bool
	reports   []func(error)
}

func (b *breakable) err() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.broken {
		return errBroken
	}
	return nil
}

func (b *breakable) set(broken bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.broken = broken
}

func (b *breakable) Down(action.Key) error      { return b.err() }
func (b *breakable) Up(action.Key) error        { return b.err() }
func (b *breakable) Run(string, []string) error { return b.err() }
func (b *breakable) Open(string) error          { return b.err() }
func (b *breakable) game(string) error          { return b.err() }

func (b *breakable) Danger(action.Plugin) (bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	was := b.dangerous
	b.dangerous = b.dangerous || b.turns
	return was, nil
}

func (b *breakable) Action(_ action.Plugin, _ bool, report func(error)) error {
	if err := b.err(); err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.reports = append(b.reports, report)
	return nil
}

func (b *breakable) pluginFails(press int) {
	b.mu.Lock()
	report := b.reports[press]
	b.mu.Unlock()
	report(errBroken)
}

type failing struct {
	*harness
	*breakable
}

func failingPad(t *testing.T, setup *Setup, prepare func(h *harness), test func(f *failing)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		b := &breakable{broken: true}
		keys := action.NewKeys(b)
		steps := run.StartSteps(&action.Executor{Keys: keys, L: b, Plugins: b, Game: b.game}, t.Logf)
		t.Cleanup(func() { steps.Stop(time.Minute); keys.Close() })
		h := start(t, setup, func(h *harness) {
			h.steps = steps
			if prepare != nil {
				prepare(h)
			}
		})
		h.until("twelve pictures", func() bool { return keysSent(h.pad.writes()) == Keys })
		time.Sleep(time.Second)
		test(&failing{h, b})
	})
}

func does(pos int, steps ...action.Step) layout.Button {
	b := tapButton(pos, "")
	b.Action = steps
	return b
}

func onDesktop(buttons ...layout.Button) *Setup {
	return setupWith(map[string][]layout.Button{"desktop.toml": buttons})
}

func (f *failing) tap(k int) {
	f.pad.press(k)
	time.Sleep(10 * time.Millisecond)
	f.pad.press()
}

type sentKey struct {
	name string
	at   time.Time
}

func (f *failing) pictures(k int, plain map[string]layout.Button) []sentKey {
	f.t.Helper()
	known := map[string][]byte{}
	for name, b := range plain {
		img, err := KeyPicture(&b)
		if err != nil {
			f.t.Fatal(err)
		}
		known[name] = keyData(img)
		known[name+" failed"] = withSign(keyData(img))
	}
	var out []sentKey
	ws := f.pad.writes()
	for i, w := range ws {
		if w.data || !bytes.Equal(w.r, keyCommand(k)) {
			continue
		}
		end := i + 1
		for end < len(ws) && ws[end].data {
			end++
		}
		data, name := lastImage(ws[i:end]), "another picture"
		for n, d := range known {
			if bytes.Equal(d, data) {
				name = n
			}
		}
		out = append(out, sentKey{name, w.at})
	}
	return out
}

func (f *failing) wantKey(k int, b layout.Button, want ...string) []sentKey {
	f.t.Helper()
	return f.wantPictures(k, map[string]layout.Button{"plain": b}, want...)
}

func (f *failing) wantPictures(k int, plain map[string]layout.Button, want ...string) []sentKey {
	f.t.Helper()
	got := f.pictures(k, plain)
	var names []string
	for _, p := range got {
		names = append(names, p.name)
	}
	if !slices.Equal(names, want) {
		f.t.Fatalf("position %d showed %q, want %q", k, names, want)
	}
	for i := 1; i < len(got); i++ {
		if gap := got[i].at.Sub(got[i-1].at); gap < KeyGap {
			f.t.Errorf("position %d was sent again after %v", k, gap)
		}
	}
	return got
}

func wantFor(t *testing.T, ps []sentKey, i int, want time.Duration) {
	t.Helper()
	if got := ps[i+1].at.Sub(ps[i].at); got < want-10*time.Millisecond || got > want+150*time.Millisecond {
		t.Errorf("%q stood there for %v, want %v", ps[i].name, got, want)
	}
}

func TestAFailedActionShowsOnItsKey(t *testing.T) {
	chord := action.Chord{Keys: []action.Key{action.A}}
	held := does(4, chord)
	held.Mode = layout.Hold
	for name, b := range map[string]layout.Button{
		"a program":         does(4, action.Run{Program: "gone.exe"}),
		"a website":         does(4, action.Open{Target: "https://example.org"}),
		"a plugin":          does(4, action.Plugin{Plugin: "sc", Action: "gear"}),
		"a game profile":    does(4, action.SwitchGame{Name: "gone"}),
		"keys":              does(4, chord),
		"keys while held":   held,
		"after other steps": does(4, action.Wait{D: 100 * time.Millisecond}, action.Run{Program: "gone.exe"}),
	} {
		t.Run(name, func(t *testing.T) {
			failingPad(t, onDesktop(tapButton(3, "b.exe"), b), nil, func(f *failing) {
				f.tap(4)
				time.Sleep(5 * time.Second)
				wantFor(t, f.wantKey(4, b, "plain", "plain failed", "plain"), 1, 2*time.Second)
				f.wantKey(3, tapButton(3, ""), "plain")
			})
		})
	}
}

func TestAPressThatIsLeftOutShowsAsFailed(t *testing.T) {
	b := does(4, action.Wait{D: 20 * time.Second})
	failingPad(t, onDesktop(b), nil, func(f *failing) {
		for range 3 {
			f.tap(4)
			time.Sleep(100 * time.Millisecond)
		}
		time.Sleep(10 * time.Second)
		wantFor(t, f.wantKey(4, b, "plain", "plain failed", "plain"), 1, 2*time.Second)
	})
}

func TestAnActionThatWorksShowsNothing(t *testing.T) {
	b := does(4, action.Run{Program: "a.exe"}, action.Plugin{Plugin: "sc", Action: "gear"})
	failingPad(t, onDesktop(b), nil, func(f *failing) {
		f.set(false)
		f.tap(4)
		time.Sleep(3 * time.Second)
		f.wantKey(4, b, "plain")
	})
}

func TestAPressThatIsNotConfirmedIsNoFailure(t *testing.T) {
	asks := does(4, action.Run{Program: "gone.exe"})
	asks.Confirm = time.Second
	eject := does(4, eject)
	for name, tt := range map[string]struct {
		b                layout.Button
		dangerous, turns bool
	}{
		"a button that asks":            {b: asks},
		"a dangerous action":            {b: eject, dangerous: true},
		"dangerous only since it began": {b: eject, turns: true},
	} {
		t.Run(name, func(t *testing.T) {
			failingPad(t, onDesktop(tt.b), nil, func(f *failing) {
				f.breakable.mu.Lock()
				f.dangerous, f.turns = tt.dangerous, tt.turns
				f.breakable.mu.Unlock()
				f.tap(4)
				time.Sleep(3 * time.Second)
				f.wantKey(4, tt.b, "plain")
			})
		})
	}
}

func (f *failing) releaseWithSign(t *testing.T, b layout.Button) {
	t.Helper()
	f.wantKey(4, b, "plain", "plain failed")
	released := time.Now()
	f.pad.press()
	time.Sleep(3 * time.Second)
	got := f.wantKey(4, b, "plain", "plain failed", "plain")
	if left := got[2].at.Sub(released); left < 2*time.Second || left > 2150*time.Millisecond {
		t.Errorf("the sign stayed for %v after release, want 2 seconds", left)
	}
}

func TestAConfirmedPressThatFails(t *testing.T) {
	b := does(4, eject)
	failingPad(t, onDesktop(b), nil, func(f *failing) {
		f.dangerous = true
		f.pad.press(4)
		time.Sleep(5 * time.Second)
		f.releaseWithSign(t, b)
	})
}

func TestAHeldKeyThatFailsHasOneSign(t *testing.T) {
	b := does(4, action.Chord{Keys: []action.Key{action.A}})
	b.Mode = layout.Hold
	failingPad(t, onDesktop(b), nil, func(f *failing) {
		f.pad.press(4)
		time.Sleep(5 * time.Second)
		f.releaseWithSign(t, b)

		f.set(false)
		f.pad.press(4)
		time.Sleep(time.Second)
		f.set(true)
		f.pad.press()
		time.Sleep(3 * time.Second)
		f.wantKey(4, b, "plain", "plain failed", "plain", "plain failed", "plain")
	})
}

func TestHoldingAgainDuringTheSign(t *testing.T) {
	b := does(4, action.Run{Program: "gone.exe"})
	b.Confirm = time.Second
	for name, works := range map[string]bool{"works": true, "fails": false} {
		t.Run(name, func(t *testing.T) {
			failingPad(t, onDesktop(b), nil, func(f *failing) {
				f.pad.press(4)
				time.Sleep(1500 * time.Millisecond)
				f.pad.press()
				time.Sleep(1500 * time.Millisecond)
				f.set(!works)
				f.pad.press(4)
				time.Sleep(5 * time.Second)
				if works {
					wantFor(t, f.wantKey(4, b, "plain", "plain failed", "plain"), 1, 3*time.Second)
					f.pad.press()
				} else {
					f.releaseWithSign(t, b)
				}
			})
		})
	}
}

func TestASecondPressDuringTheSign(t *testing.T) {
	b := does(4, action.Run{Program: "a.exe"})
	for name, tt := range map[string]struct {
		after time.Duration
		works bool
		stood time.Duration
	}{
		"it fails again":           {time.Second, false, 3 * time.Second},
		"it works":                 {time.Second, true, time.Second},
		"it works within a moment": {50 * time.Millisecond, true, KeyGap},
	} {
		t.Run(name, func(t *testing.T) {
			failingPad(t, onDesktop(b), nil, func(f *failing) {
				f.tap(4)
				time.Sleep(tt.after)
				f.set(!tt.works)
				f.tap(4)
				time.Sleep(4 * time.Second)
				wantFor(t, f.wantKey(4, b, "plain", "plain failed", "plain"), 1, tt.stood)
			})
		})
	}
}

func TestAPluginSaysLaterThatItFailed(t *testing.T) {
	gear := action.Plugin{Plugin: "sc", Action: "gear"}
	b := does(4, gear, action.Wait{D: 500 * time.Millisecond}, action.Run{Program: "a.exe"})
	t.Run("after release", func(t *testing.T) {
		failingPad(t, onDesktop(b), nil, func(f *failing) {
			f.set(false)
			f.tap(4)
			time.Sleep(time.Second)
			f.pluginFails(0)
			time.Sleep(3 * time.Second)
			wantFor(t, f.wantKey(4, b, "plain", "plain failed", "plain"), 1, 2*time.Second)
		})
	})
	t.Run("while other steps still run", func(t *testing.T) {
		failingPad(t, onDesktop(b), nil, func(f *failing) {
			f.set(false)
			f.tap(4)
			f.pluginFails(0)
			time.Sleep(4 * time.Second)
			wantFor(t, f.wantKey(4, b, "plain", "plain failed", "plain"), 1, 2*time.Second)
		})
	})
	t.Run("after another step of the press failed", func(t *testing.T) {
		failingPad(t, onDesktop(b), nil, func(f *failing) {
			f.set(false)
			f.tap(4)
			f.set(true)
			time.Sleep(1500 * time.Millisecond)
			f.pluginFails(0)
			time.Sleep(4 * time.Second)
			wantFor(t, f.wantKey(4, b, "plain", "plain failed", "plain"), 1, 2*time.Second)
		})
	})
	t.Run("the press before it, after the next one worked", func(t *testing.T) {
		failingPad(t, onDesktop(b), nil, func(f *failing) {
			f.set(false)
			f.tap(4)
			time.Sleep(time.Second)
			f.tap(4)
			time.Sleep(time.Second)
			f.pluginFails(0)
			time.Sleep(3 * time.Second)
			f.wantKey(4, b, "plain")
			f.pluginFails(1)
			time.Sleep(3 * time.Second)
			f.wantKey(4, b, "plain", "plain failed", "plain")
		})
	})
}

func TestAValueChangesUnderTheSign(t *testing.T) {
	var mu sync.Mutex
	value := "74"
	b := pluginButton(4)
	b.Action = []action.Step{action.Run{Program: "gone.exe"}}
	shows := func(v string) layout.Button { b := b; b.Title = v; return b }
	prepare := func(h *harness) {
		h.values = make(chan struct{}, 1)
		h.look = func(b layout.Button) layout.Button {
			if b.Shows != nil {
				mu.Lock()
				defer mu.Unlock()
				b.Title = value
			}
			return b
		}
	}
	set := func(f *failing, v string) {
		mu.Lock()
		value = v
		mu.Unlock()
		f.values <- struct{}{}
	}
	plain := map[string]layout.Button{"74": shows("74"), "50": shows("50")}
	t.Run("while held", func(t *testing.T) {
		value = "74"
		failingPad(t, onDesktop(b), prepare, func(f *failing) {
			f.pad.press(4)
			time.Sleep(3 * time.Second)
			set(f, "50")
			time.Sleep(time.Second)
			f.wantPictures(4, plain, "74", "74 failed", "50 failed")
			f.pad.press()
			time.Sleep(3 * time.Second)
			f.wantPictures(4, plain, "74", "74 failed", "50 failed", "50")
		})
	})
	t.Run("during the sign", func(t *testing.T) {
		value = "74"
		failingPad(t, onDesktop(b), prepare, func(f *failing) {
			f.tap(4)
			time.Sleep(time.Second)
			set(f, "50")
			time.Sleep(4 * time.Second)
			got := f.wantPictures(4, plain, "74", "74 failed", "50 failed", "50")
			if stood := got[3].at.Sub(got[1].at); stood < 1990*time.Millisecond || stood > 2150*time.Millisecond {
				t.Errorf("the sign stood there for %v", stood)
			}
		})
	})
	t.Run("just before it", func(t *testing.T) {
		value = "74"
		failingPad(t, onDesktop(b), prepare, func(f *failing) {
			set(f, "50")
			f.until("the new value", func() bool { return len(f.pictures(4, plain)) == 2 })
			f.tap(4)
			time.Sleep(4 * time.Second)
			wantFor(t, f.wantPictures(4, plain, "74", "50", "50 failed", "50"), 2, 2*time.Second)
		})
	})
}

func TestTheSignGoesForGood(t *testing.T) {
	slow := does(4, action.Wait{D: time.Second}, action.Run{Program: "gone.exe"})
	fast := does(4, action.Run{Program: "gone.exe"})
	other := does(4, action.Run{Program: "gone.exe"})
	other.Title = "Other"
	plain := map[string]layout.Button{"plain": fast, "other": other}
	type change struct {
		away, back func(f *failing)
		between    []string
	}
	for what, c := range map[string]change{
		"another game profile": {
			func(f *failing) { f.setRunning(starCitizen.Program, true) },
			func(f *failing) { f.setRunning(starCitizen.Program, false) }, []string{"other"},
		},
		"a lock":     {func(f *failing) { f.locks <- true }, func(f *failing) { f.locks <- false }, nil},
		"unplugging": {unplug(true), unplug(false), nil},
		"Base Camp": {
			func(f *failing) { f.setRunning(procs.BaseCamp[0], true) },
			func(f *failing) { f.setRunning(procs.BaseCamp[0], false) }, nil,
		},
	} {
		for name, b := range map[string]layout.Button{"during the sign": fast, "while held": fast, "during the action": slow} {
			t.Run(what+" "+name, func(t *testing.T) {
				setup := setupWith(map[string][]layout.Button{"desktop.toml": {b}, "star-citizen.toml": {other}}, starCitizen)
				failingPad(t, setup, nil, func(f *failing) {
					if name == "while held" {
						f.pad.press(4)
					} else {
						f.tap(4)
					}
					time.Sleep(300 * time.Millisecond)
					c.away(f)
					time.Sleep(300 * time.Millisecond)
					c.back(f)
					time.Sleep(time.Second)
					if name == "while held" && what != "unplugging" {
						f.pad.press()
					}
					time.Sleep(3 * time.Second)
					want := []string{"plain"}
					if name != "during the action" {
						want = append(want, "plain failed")
					}
					want = append(append(want, c.between...), "plain")
					f.wantPictures(4, plain, want...)
					if name == "while held" && what == "unplugging" {
						f.tap(4)
						time.Sleep(3 * time.Second)
						f.wantPictures(4, plain, append(want, "plain failed", "plain")...)
					}
				})
			})
		}
	}
}

func TestAnotherGameProfileWithTheSameButtons(t *testing.T) {
	for name, wait := range map[string]time.Duration{"during the sign": 0, "during the action": time.Second} {
		t.Run(name, func(t *testing.T) {
			b := does(4, action.Run{Program: "gone.exe"})
			want := []string{"plain", "plain failed", "plain"}
			if wait > 0 {
				b.Action = append([]action.Step{action.Wait{D: wait}}, b.Action...)
				want = want[:1]
			}
			setup := setupWith(map[string][]layout.Button{"desktop.toml": {b}}, starCitizen)
			failingPad(t, setup, nil, func(f *failing) {
				f.tap(4)
				time.Sleep(500 * time.Millisecond)
				f.setRunning(starCitizen.Program, true)
				time.Sleep(200 * time.Millisecond)
				f.setRunning(starCitizen.Program, false)
				time.Sleep(4 * time.Second)
				if got := f.wantKey(4, b, want...); wait == 0 {
					wantFor(t, got, 1, 500*time.Millisecond)
				}
			})
		})
	}
}

func unplug(gone bool) func(f *failing) {
	return func(f *failing) {
		f.pad.set(func(p *fakePad) {
			p.readErr = nil
			if gone {
				p.readErr = errFakeClosed
			}
		})
	}
}

func TestASaveDuringTheSign(t *testing.T) {
	b, beside := does(4, action.Run{Program: "gone.exe"}), tapButton(5, "b.exe")
	sameLook := does(4, action.Run{Program: "another.exe"})
	for name, tt := range map[string]struct {
		saved []layout.Button
		stood time.Duration
	}{
		"of another button":     {[]layout.Button{b, tapButton(6, "c.exe")}, 2 * time.Second},
		"of the button's steps": {[]layout.Button{sameLook, beside}, time.Second},
		"while held":            {[]layout.Button{sameLook, beside}, time.Second},
	} {
		t.Run(name, func(t *testing.T) {
			failingPad(t, onDesktop(b, beside), nil, func(f *failing) {
				if name == "while held" {
					f.pad.press(4)
				} else {
					f.tap(4)
				}
				time.Sleep(time.Second)
				f.harness.mu.Lock()
				f.setup = onDesktop(tt.saved...)
				f.harness.mu.Unlock()
				f.reload <- struct{}{}
				if name == "while held" {
					time.Sleep(time.Second)
					f.pad.press()
				}
				time.Sleep(3 * time.Second)
				wantFor(t, f.wantKey(4, b, "plain", "plain failed", "plain"), 1, tt.stood)
			})
		})
	}
}

func TestTheSignNeedsNoNewCommand(t *testing.T) {
	b := does(4, action.Run{Program: "gone.exe"})
	failingPad(t, onDesktop(b), nil, func(f *failing) {
		before := len(f.pad.writes())
		f.tap(4)
		time.Sleep(3 * time.Second)
		for _, c := range commands(f.pad.writes()[before:]) {
			if !bytes.Equal(c, keyCommand(4)) {
				t.Errorf("% x was sent", c[:10])
			}
		}
	})
}

func TestAPressOnButtonsThatAreNotShownYet(t *testing.T) {
	p := showKeys(t, nil, does(4, action.Run{Program: "gone.exe"}))
	p.presses = 1
	if p.took(outcome{token{key: 4, number: 1, file: "star-citizen.toml"}, errBroken}) || !p.signs[4].until.IsZero() {
		t.Error("its sign came on a button of the page before it")
	}
}

func TestTheStepsNeverWaitForTheLoop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := showKeys(t, nil, does(4, action.Run{Program: "gone.exe"}))
		b := &breakable{broken: true}
		steps := run.StartSteps(&action.Executor{L: b}, t.Logf)
		p.d.Steps = steps
		for range 1000 {
			p.press(4)
		}
		synctest.Wait()
		if n := len(p.results.take()); n != 1000 {
			t.Errorf("%d of 1000 results came through while the loop was busy", n)
		}
		steps.Stop(time.Minute)
	})
}
