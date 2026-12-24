// SPDX-License-Identifier: GPL-2.0-or-later

package displaypad

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/gameswitch"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/procs"
)

// Status is what the loop is doing, for the window.
type Status struct {
	// Connected: the DisplayPad answered the start and is in use.
	Connected bool
	// BaseCamp: Base Camp runs, and the DisplayPad is left to it.
	BaseCamp bool
	// PicturesFailed: the DisplayPad did not take the pictures last sent;
	// it is started again after Retry. It ends when pictures go through.
	PicturesFailed bool
	// Game is the name of the game profile that is active while Connected:
	// the one switched to by hand while that holds, else the game started
	// last; "" for Desktop, and while the DisplayPad is not in use.
	Game    string
	Refusal device.Refusal
}

// Runner runs the steps of buttons: run.Steps, the KB7's runner.
type Runner interface {
	Tap(steps []action.Step, what string)
	HoldDown(c action.Chord, what string)
	HoldUp(c action.Chord, what string)
}

// Setup is what the loop works from: the game profiles, as the KB7's loop
// follows them, and the DisplayPad's part of the configuration folder.
type Setup struct {
	Games []layout.Game
	// Desktop is the default profile (layout.Config.Desktop), nil when there
	// is none: its name is what a switch to it by name looks for, and its
	// buttons show for a game profile without buttons of its own.
	Desktop *layout.Game
	Pad     *layout.Pad
}

// Deps is what Run works with.
type Deps struct {
	// Open opens the DisplayPad; ErrNotFound while none is connected.
	// Required.
	Open func() (Transport, error)
	// Load reads the configuration. Required. When it fails the loop goes
	// on with what it loaded before.
	Load func() (*Setup, error)
	// Running reports which of the named programs run (procs.Running when
	// nil).
	Running func([]string) (map[string]bool, error)
	// Steps runs the buttons' steps. Required.
	Steps Runner
	// Reload asks for Load again, after a save; nil: never.
	Reload <-chan struct{}
	// Locks brings true when Windows locks and false when it unlocks; nil:
	// never.
	Locks <-chan bool
	// Status gets every change of the status, from Run's goroutine, first
	// the status before anything is opened. Nil: no reports.
	Status func(Status)
	// Logf reports what happens; nil discards it.
	Logf func(format string, args ...any)
	// Poll is the time between two checks of the running programs (2 s
	// when zero), Retry the wait before a DisplayPad that did not answer
	// is started again (5 s), Answer the longest wait for an answer
	// (AnswerTimeout).
	Poll, Retry, Answer time.Duration
	// Look is a button as it is drawn now: one that shows a plugin value
	// with that value in it (plugin.Manager.Fill). Nil: every button as it
	// is.
	Look func(layout.Button) layout.Button
	// Values brings a signal when plugin values changed: the keys whose
	// pictures changed are sent again, each at most once per KeyGap. Nil:
	// never.
	Values <-chan struct{}
	// Pressed is told when a button that shows a plugin value is pressed
	// (down) or released, with where it is:
	// "displaypad/<game profile>/<position>". It is called from Run's
	// goroutine and must not wait. Nil: nobody is told.
	Pressed func(v layout.PluginValue, button string, down bool)
	// Switch is the game profile switched to by hand, which the KB7's loop
	// shares; nil: only games switch it.
	Switch *gameswitch.Switch
	Judge  *device.Judge
}

// KeyGap is the least time between two pictures of one key sent because a
// plugin value changed: at most 4 a second.
const KeyGap = 250 * time.Millisecond

const (
	defaultPoll  = 2 * time.Second
	defaultRetry = 5 * time.Second
	readWait     = 100 * time.Millisecond // longest wait for one key report
	betweenKeys  = time.Millisecond
	confirmRead  = 100 * time.Millisecond
)

// errNoAnswer is a command or image the DisplayPad did not answer in time.
var errNoAnswer = errors.New("the DisplayPad did not answer")

// errRefused is a command outside docs/DISPLAYPAD.md; it is never written.
var errRefused = errors.New("a command outside the DisplayPad's protocol notes")

var keyPicture = KeyPicture

type drawing struct {
	look     keyLook
	reusable bool
	data     []byte
	sum      [32]byte
}

type loop struct {
	d       Deps
	logf    func(string, ...any)
	running func([]string) (map[string]bool, error)
	setup   *Setup
	last    Status
	started bool // a status was reported

	t        Transport // nil while closed
	ready    bool      // the DisplayPad answered the start
	retryAt  time.Time // no start before this
	paused   bool      // Base Camp runs
	locked   bool      // Windows is locked
	failed   bool      // the pictures last sent were not taken
	order    []string  // the games' programs that run, most recently started first
	shown    string    // the file of devices/displaypad/profiles/ whose pictures the keys show; "" when not known
	sent     [Keys][32]byte
	have     [Keys]bool      // sent[k] is what key k shows
	sentAt   [Keys]time.Time // when key k's picture was last sent
	redrawAt time.Time       // when keys held back by KeyGap are due; zero for none
	bright   int             // the brightness sent since the start; -1 none
	down     [Keys]bool
	held     map[int]action.Chord
	confirm  *pending
	due      *pending
	switched <-chan struct{} // signalled when a switch by hand is made or ends
	ownEnd   bool            // this loop's poll ended the switch by hand since switched was last read
	gameWas  string          // the active game profile last told in the detailed log ("" for Desktop)
	gameTold bool            // gameWas was told
	orderWas []string        // the order when gameWas was told
	openMsg  string
	runMsg   string
	loadMsg  string
	brighMsg string
	picMsg   [Keys]string // why key k's picture could not be drawn, as last logged

	drawn [Keys]drawing

	refusal device.Refusal
}

// pending is the press of a button with Confirm, until it is released.
type pending struct {
	key   int
	b     layout.Button
	since time.Time
	done  bool
}

// Run drives the DisplayPad until ctx ends, then releases the keys its
// buttons hold and closes it. It returns an error only when d is
// incomplete.
//
// Every Poll it checks Base Camp and the games' programs. While any of Base
// Camp runs the DisplayPad stays closed. Otherwise it is opened, started
// (11 80 00 00 01, and its echo waited for; without one it is tried again
// after Retry, with nothing else sent in between), given the saved
// brightness and the pictures of the active game profile, the game started
// last (Desktop when none runs), one key at a time, each after the answer
// to the one before. A game profile without buttons of its own shows
// Desktop's. When the buttons shown change to another game profile's all
// twelve are sent again; after a Reload the ones that changed. A key press runs the
// button's steps (a Hold button holds its keys until the key is released, a
// button with Confirm runs them once it was held that long). A button that
// shows a plugin value is drawn through Look; when Values signals, the
// keys whose pictures changed are sent again, each at most once per
// KeyGap, and its presses and releases go to Pressed.
//
// With d.Switch, a game profile switched to by hand is the active one while
// that holds, and the keys follow such a switch, and its end, at once. Every
// poll tells d.Switch which games' programs run, so a game that starts or
// ends ends the switch.
//
// When Windows locks the DisplayPad is started again, the panel goes black
// and the lock picture is drawn over it; when it unlocks the panel goes
// black and the twelve pictures come back. Key presses are not acted on
// while Windows is locked.
func Run(ctx context.Context, d Deps) error {
	switch {
	case d.Open == nil:
		return errors.New("displaypad: no way to open the DisplayPad")
	case d.Load == nil:
		return errors.New("displaypad: no configuration")
	case d.Steps == nil:
		return errors.New("displaypad: no step runner")
	}
	l := &loop{d: d, logf: d.Logf, running: d.Running, bright: -1, held: map[int]action.Chord{}}
	if l.logf == nil {
		l.logf = func(string, ...any) {}
	}
	if l.running == nil {
		l.running = procs.Running
	}
	if l.d.Judge == nil {
		l.d.Judge = &device.Judge{Logf: l.logf}
	}
	if l.d.Poll <= 0 {
		l.d.Poll = defaultPoll
	}
	if l.d.Retry <= 0 {
		l.d.Retry = defaultRetry
	}
	if l.d.Answer <= 0 {
		l.d.Answer = AnswerTimeout
	}
	l.setup = &Setup{Pad: &layout.Pad{Brightness: -1, Buttons: map[string][]layout.Button{}}}
	l.load()
	var unwatch func()
	l.switched, unwatch = d.Switch.Watch()
	defer unwatch()
	defer l.drop()
	l.report()
	next := time.Now()
	for ctx.Err() == nil {
		l.events()
		now := time.Now()
		if !now.Before(next) {
			l.poll()
			next = time.Now().Add(l.d.Poll)
			continue
		}
		wait := next.Sub(now)
		if l.t == nil {
			l.idle(ctx, wait)
			continue
		}
		wait = min(wait, readWait)
		if until, ok := l.confirmDue(); ok {
			wait = min(wait, until)
		}
		if !l.redrawAt.IsZero() {
			until := time.Until(l.redrawAt)
			if until <= 0 {
				l.refresh()
				continue
			}
			wait = min(wait, until)
		}
		l.read(wait)
	}
	return nil
}

func (l *loop) report() {
	s := Status{Connected: l.ready, BaseCamp: l.paused, PicturesFailed: l.failed, Refusal: l.refusal}
	if l.ready {
		if g := l.game(); g != nil {
			s.Game = g.Name
		}
	}
	if l.started && s == l.last {
		return
	}
	if s.Connected && appdata.Detailed() && (!l.gameTold || s.Game != l.gameWas) {
		name := s.Game
		if name == "" {
			name = gameswitch.DesktopName(l.setup.Desktop)
		}
		appdata.Detailf("DisplayPad: the active game profile is %s: %s", name, gameswitch.Why(l.d.Switch, l.setup.Games, l.setup.Desktop, l.order, l.gameWas, l.orderWas))
		l.gameWas, l.orderWas, l.gameTold = s.Game, slices.Clone(l.order), true
	}
	l.started, l.last = true, s
	if l.d.Status != nil {
		l.d.Status(s)
	}
}

func (l *loop) logOnce(last *string, msg string) {
	if *last != msg {
		l.logf("%s", msg)
		*last = msg
	}
}

// load reads the configuration; on failure the last one stays.
func (l *loop) load() bool {
	s, err := l.d.Load()
	if err != nil {
		l.logOnce(&l.loadMsg, fmt.Sprintf("DisplayPad: reading the configuration: %v", err))
		return false
	}
	l.loadMsg = ""
	if s.Pad == nil {
		s.Pad = &layout.Pad{Brightness: -1}
	}
	l.setup = s
	return true
}

// events takes what came in on Reload and Locks, without waiting.
func (l *loop) events() {
	values := l.d.Values
	for {
		select {
		case <-l.d.Reload:
			l.reloaded()
		case <-values:
			values = nil
			l.refresh()
		case <-l.switched:
			l.switchedBy()
		case locked, ok := <-l.d.Locks:
			if !ok {
				l.d.Locks = nil
				continue
			}
			l.lock(locked)
		default:
			return
		}
	}
}

// idle waits for d, or until something comes in.
func (l *loop) idle(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	case <-l.d.Reload:
		l.reloaded()
	case <-l.d.Values:
		l.refresh()
	case <-l.switched:
		l.switchedBy()
	case locked, ok := <-l.d.Locks:
		if !ok {
			l.d.Locks = nil
			return
		}
		l.lock(locked)
	}
}

// switchedBy follows a game profile switched by hand, or such a switch that
// ended, at once. A switch that the KB7's loop ended, because it saw a game
// start or end first, is followed by a poll, so that this loop sees that
// game too before it changes the keys.
func (l *loop) switchedBy() {
	own := l.ownEnd
	l.ownEnd = false
	if _, ok := l.d.Switch.Get(); !ok && !own {
		l.poll()
		return
	}
	l.follow()
}

// game is the game profile switched to by hand while that holds, else the
// game profile started last among those running; nil for Desktop. A switch
// found by name is pinned to the game profile's file, so it stays on that
// game profile when it is renamed.
func (l *loop) game() *layout.Game {
	if p, ok := l.d.Switch.Get(); ok {
		if g, found := gameswitch.Find(p, l.setup.Games, l.setup.Desktop); found {
			l.d.Switch.Pin(p, g)
			return g
		}
	}
	if len(l.order) == 0 {
		return nil
	}
	for i := range l.setup.Games {
		if l.setup.Games[i].Program == l.order[0] {
			return &l.setup.Games[i]
		}
	}
	return nil
}

// file is the file of devices/displaypad/profiles/ whose buttons the keys show
// for the active game profile: its own, or the default profile's while it has
// none of its own. Two game profiles without buttons of their own have the
// same file, so a switch between them sends nothing.
func (l *loop) file() string { return l.setup.Pad.ShownFile(l.game(), l.setup.Desktop) }

// buttonAt is the button at key k of what the keys show, nil for none.
func (l *loop) buttonAt(k int) *layout.Button {
	file := l.shown
	if file == "" {
		file = l.file()
	}
	return l.buttonIn(file, k)
}

func (l *loop) poll() {
	var programs []string
	for _, g := range l.setup.Games {
		if g.Program != "" {
			programs = append(programs, g.Program)
		}
	}
	names := append(append([]string(nil), procs.BaseCamp...), programs...)
	running, err := l.running(names)
	if err != nil {
		l.logOnce(&l.runMsg, fmt.Sprintf("DisplayPad: checking the running programs: %v", err))
		return
	}
	l.runMsg = ""
	l.order = layout.StartOrder(l.order, running, l.setup.Games)
	if l.d.Switch.Seen(programs, running) {
		l.ownEnd = true
	}
	baseCamp := false
	for _, n := range procs.BaseCamp {
		baseCamp = baseCamp || running[n]
	}
	if baseCamp {
		if !l.paused {
			l.paused = true
			l.refusal = l.d.Judge.See(nil)
			l.logf("Base Camp is running; leaving the DisplayPad to it until it closes")
			l.drop()
		}
		l.report()
		return
	}
	if l.paused {
		l.paused = false
		l.retryAt = time.Time{}
		l.logf("Base Camp has closed; taking the DisplayPad back")
		l.report()
	}
	if l.t == nil {
		if time.Now().Before(l.retryAt) {
			return
		}
		l.connect()
		return
	}
	l.follow()
}

// follow sends the twelve pictures of the active game profile when the
// keys show another's, unless Windows is locked or the DisplayPad is not
// in use. The active game profile is reported first: it can change while the
// keys show the same buttons, and while Windows is locked.
func (l *loop) follow() {
	l.report()
	if l.t == nil || !l.ready || l.locked {
		return
	}
	if file := l.file(); file != l.shown {
		l.releaseHeld()
		l.logf("DisplayPad: showing the buttons of %s", file)
		l.sendKeys(file, true)
	}
}

func (l *loop) connect() {
	t, err := l.d.Open()
	l.refusal = l.d.Judge.See(err)
	if err != nil {
		if !errors.Is(err, ErrNotFound) {
			l.logOnce(&l.openMsg, fmt.Sprintf("opening the DisplayPad: %v", err))
		}
		l.report()
		return
	}
	l.openMsg = ""
	l.t = t
	l.down = [Keys]bool{}
	l.have = [Keys]bool{}
	l.shown, l.bright = "", -1
	if err := l.command(startCommand()); err != nil {
		l.logf("the DisplayPad did not answer the start (%v); trying again in %v", err, l.d.Retry)
		l.drop()
		l.retryAt = time.Now().Add(l.d.Retry)
		return
	}
	l.ready = true
	l.logf("DisplayPad connected")
	l.report()
	if !l.brightness() {
		return
	}
	if l.locked {
		l.showLock()
		return
	}
	l.sendKeys(l.file(), true)
}

// fail closes the DisplayPad after a command or image went wrong: when it
// did not answer, the pictures failed. It is started again after Retry.
func (l *loop) fail(what string, err error) {
	l.logf("DisplayPad: %s: %v", what, err)
	if errors.Is(err, errNoAnswer) {
		l.failed = true
	}
	l.drop()
	l.retryAt = time.Now().Add(l.d.Retry)
}

// drop releases the held keys and closes the DisplayPad.
func (l *loop) drop() {
	l.releaseHeld()
	if l.t != nil {
		if err := l.t.Close(); err != nil {
			l.logf("closing the DisplayPad: %v", err)
		}
		l.t = nil
	}
	l.ready, l.shown = false, ""
	l.down = [Keys]bool{}
	l.report()
}

// releaseHeld lets go of the keys of Hold buttons and forgets a press
// waiting for its Confirm.
func (l *loop) releaseHeld() {
	l.confirm, l.due = nil, nil
	if len(l.held) == 0 {
		return
	}
	for k, c := range l.held {
		l.d.Steps.HoldUp(c, where(k))
		delete(l.held, k)
	}
}

func where(k int) string { return fmt.Sprintf("DisplayPad position %d", k) }

// command writes c and waits for its echo, taking the key reports that
// come meanwhile.
func (l *loop) command(c []byte) error {
	start := time.Now()
	err := l.send(c)
	l.wrote(c, false, start, err)
	return err
}

// send is command without its detailed line.
func (l *loop) send(c []byte) error {
	if !Allowed(c) {
		return errRefused
	}
	if err := l.t.WriteCommand(c); err != nil {
		return err
	}
	return l.await(func(r []byte) bool { return echoes(c, r) })
}

// wrote writes the detailed line of the command c, or of the picture it
// announced when picture is set, that began at start: what it was, how
// long it took, and whether the DisplayPad answered. No bytes of it.
func (l *loop) wrote(c []byte, picture bool, start time.Time, err error) {
	if !appdata.Detailed() {
		return
	}
	what := describe(c)
	if picture {
		what = "the picture of " + strings.TrimPrefix(what, "the announce of the picture of ")
	}
	ms := time.Since(start).Milliseconds()
	switch {
	case err == nil:
		appdata.Detailf("DisplayPad: wrote %s in %dms, answered", what, ms)
	case errors.Is(err, errNoAnswer):
		appdata.Detailf("DisplayPad: wrote %s; not answered within %dms", what, ms)
	default:
		appdata.Detailf("DisplayPad: writing %s failed after %dms", what, ms)
	}
}

// describe names a command for the detailed log.
func describe(c []byte) string {
	switch {
	case bytes.Equal(c, startCommand()):
		return "the start"
	case bytes.Equal(c, panelCommand()):
		return "the announce of the picture of the whole panel"
	case len(c) > 4 && c[4] <= 100 && bytes.Equal(c, brightnessCommand(int(c[4]))):
		return fmt.Sprintf("the brightness %d %%", c[4])
	case len(c) > 4 && c[4] < Keys && bytes.Equal(c, keyCommand(int(c[4]))):
		return fmt.Sprintf("the announce of the picture of position %d", c[4])
	}
	return "a command that is not allowed"
}

// await reads until an answer for which match is true, for at most
// Answer. Key reports that come meanwhile are acted on.
func (l *loop) await(match func([]byte) bool) error {
	end := time.Now().Add(l.d.Answer)
	for {
		left := time.Until(end)
		if left <= 0 {
			return errNoAnswer
		}
		r, err := l.t.Read(left)
		if errors.Is(err, ErrTimeout) {
			return errNoAnswer
		}
		if err != nil {
			return err
		}
		if match(r) {
			return nil
		}
		l.input(r)
	}
}

// image announces an image with c, sends its data and waits until the
// DisplayPad took it.
func (l *loop) image(c, data []byte) error {
	start := time.Now()
	err := l.sendImage(c, data)
	l.wrote(c, true, start, err)
	return err
}

// sendImage is image without its detailed line.
func (l *loop) sendImage(c, data []byte) error {
	if err := l.send(c); err != nil {
		return err
	}
	for at := 0; at < len(data); at += DataLen {
		if err := l.t.WriteData(data[at : at+DataLen]); err != nil {
			return err
		}
	}
	return l.await(taken)
}

// brightness sends the saved brightness when it differs from what was
// sent since the start. It reports whether the DisplayPad is still open.
func (l *loop) brightness() bool {
	pct := l.setup.Pad.Brightness
	if pct < 0 || pct > 100 || pct == l.bright {
		return true
	}
	err := l.command(brightnessCommand(pct))
	switch {
	case err == nil:
		l.bright = pct
		l.brighMsg = ""
		return true
	case errors.Is(err, errNoAnswer):
		// The pictures can still go: the brightness is tried at the next
		// start or save.
		l.logOnce(&l.brighMsg, "DisplayPad: the brightness was not answered")
		return true
	}
	l.fail("sending the brightness", err)
	return false
}

// sendKeys sends the pictures of the buttons of file: all twelve, or with
// all false those that differ from what the keys show.
func (l *loop) sendKeys(file string, all bool) {
	l.shown = ""
	l.redrawAt = time.Time{}
	for k := 0; k < Keys; k++ {
		data, sum := l.keyImage(file, k)
		if !all && l.have[k] && l.sent[k] == sum {
			continue
		}
		if !l.sendKey(k, data, sum) {
			l.report()
			return
		}
	}
	l.shown = file
	l.failed = false
	l.report()
}

// keyImage is the image data of key k of file, as it is drawn now, and
// its hash.
func (l *loop) keyImage(file string, k int) ([]byte, [32]byte) {
	b := l.filledButton(file, k)
	look, settled := lookOf(b)
	d := l.draw(k, b, look, settled)
	return d.data, d.sum
}

func (l *loop) filledButton(file string, k int) *layout.Button {
	b := l.buttonIn(file, k)
	if b != nil && l.d.Look != nil {
		filled := l.d.Look(*b)
		b = &filled
	}
	return b
}

func (l *loop) draw(k int, b *layout.Button, look keyLook, settled bool) drawing {
	img, err := keyPicture(b)
	if err != nil {
		l.logOnce(&l.picMsg[k], fmt.Sprintf("DisplayPad position %d: the picture cannot be drawn, the key goes black: %v", k, err))
		img = nil
	} else {
		l.picMsg[k] = ""
	}
	data := keyData(img)
	l.drawn[k] = drawing{look: look, reusable: settled && err == nil, data: data, sum: sha256.Sum256(data)}
	return l.drawn[k]
}

// sendKey sends key k's picture. It reports false when that failed and
// the DisplayPad was closed.
func (l *loop) sendKey(k int, data []byte, sum [32]byte) bool {
	l.have[k] = false
	if err := l.image(keyCommand(k), data); err != nil {
		l.fail("sending the pictures", err)
		return false
	}
	l.sent[k], l.have[k], l.sentAt[k] = sum, true, time.Now()
	return true
}

// refresh sends again, after plugin values changed, the pictures of the
// keys shown that changed. A key sent less than KeyGap ago waits: it is
// sent once its gap is over (redrawAt).
func (l *loop) refresh() {
	l.redrawAt = time.Time{}
	if l.t == nil || !l.ready || l.locked || l.shown == "" {
		return
	}
	file := l.shown
	drew := false
	for k := 0; k < Keys; k++ {
		if drew {
			l.confirmDue()
			l.read(betweenKeys)
			if l.t == nil {
				return
			}
		}
		b := l.filledButton(file, k)
		look, settled := lookOf(b)
		d := l.drawn[k]
		drew = !settled || !d.reusable || d.look != look
		if drew {
			d = l.draw(k, b, look, settled)
		}
		if l.have[k] && l.sent[k] == d.sum {
			continue
		}
		if next := l.sentAt[k].Add(KeyGap); time.Now().Before(next) {
			if l.redrawAt.IsZero() || next.Before(l.redrawAt) {
				l.redrawAt = next
			}
			continue
		}
		if !l.sendKey(k, d.data, d.sum) {
			l.report()
			return
		}
	}
}

func (l *loop) buttonIn(file string, k int) *layout.Button {
	for _, b := range l.setup.Pad.Buttons[file] {
		if b.Position == k {
			return &b
		}
	}
	return nil
}

// black sends the panel black.
func (l *loop) black() error { return l.image(panelCommand(), panelData(nil)) }

// showLock starts the DisplayPad again, sends the panel black and then the
// lock picture, as Base Camp does when Windows locks.
func (l *loop) showLock() {
	l.releaseHeld()
	l.shown = ""
	l.have = [Keys]bool{}
	if err := l.command(startCommand()); err != nil {
		l.fail("starting for the lock picture", err)
		return
	}
	if err := l.black(); err != nil {
		l.fail("sending the panel black", err)
		return
	}
	path := l.setup.Pad.LockPicture
	if path == "" {
		return
	}
	img, err := LockPicture(path, l.setup.Pad.LockCrop)
	if err != nil {
		l.logf("DisplayPad: the lock picture cannot be drawn, the panel stays black: %v", err)
		return
	}
	if err := l.image(panelCommand(), panelData(img)); err != nil {
		l.fail("sending the lock picture", err)
	}
}

// lock follows Windows locking and unlocking.
func (l *loop) lock(locked bool) {
	if locked == l.locked {
		return
	}
	l.locked = locked
	if locked {
		l.logf("Windows is locked")
	} else {
		l.logf("Windows is unlocked")
	}
	if l.t == nil || !l.ready {
		return
	}
	if locked {
		l.showLock()
		return
	}
	if err := l.black(); err != nil {
		l.fail("sending the panel black", err)
		return
	}
	l.sendKeys(l.file(), true)
}

// reloaded reads the configuration again and brings the DisplayPad up to
// date: the brightness, and the pictures that changed (all of them when the
// game profile's file is another).
func (l *loop) reloaded() {
	lock, crop := l.setup.Pad.LockPicture, l.setup.Pad.LockCrop
	if !l.load() {
		return
	}
	// The active game profile may have another name now.
	l.report()
	if l.t == nil || !l.ready {
		return
	}
	if !l.brightness() {
		return
	}
	if l.locked {
		if l.setup.Pad.LockPicture != lock || l.setup.Pad.LockCrop != crop {
			l.showLock()
		}
		return
	}
	file := l.file()
	l.sendKeys(file, file != l.shown)
}

// read waits at most d for a report and acts on it.
func (l *loop) read(d time.Duration) bool {
	if l.t == nil {
		return false
	}
	r, err := l.t.Read(d)
	if errors.Is(err, ErrTimeout) {
		return false
	}
	if err != nil {
		l.logf("DisplayPad: reading: %v", err)
		l.drop()
		return true
	}
	l.input(r)
	return true
}

// input acts on a report: a key report presses and releases buttons;
// anything else is not looked at.
func (l *loop) input(r []byte) {
	down, ok := Pressed(r)
	if !ok {
		return
	}
	for k := 0; k < Keys; k++ {
		if down[k] == l.down[k] {
			continue
		}
		l.down[k] = down[k]
		if down[k] {
			l.press(k)
		} else {
			l.release(k)
		}
	}
}

func (l *loop) press(k int) {
	if l.locked || len(l.d.Locks) > 0 {
		return
	}
	b := l.buttonAt(k)
	if b == nil {
		return
	}
	l.tell(b, k, true)
	switch {
	case len(b.Action) == 0:
		// It only tells its plugin.
	case b.Mode == layout.Hold:
		c, ok := b.Action[0].(action.Chord)
		if _, held := l.held[k]; ok && !held {
			l.held[k] = c
			l.d.Steps.HoldDown(c, where(k))
		}
	case b.Confirm > 0:
		l.confirm = &pending{key: k, b: *b, since: time.Now()}
	default:
		l.d.Steps.Tap(b.Action, where(k))
	}
}

// tell tells the plugin of a button that shows a plugin value that it was
// pressed or released.
func (l *loop) tell(b *layout.Button, k int, down bool) {
	if b.Shows == nil || l.d.Pressed == nil {
		return
	}
	game := gameswitch.DesktopName(l.setup.Desktop)
	if g := l.game(); g != nil {
		game = g.Name
	}
	l.d.Pressed(*b.Shows, fmt.Sprintf("displaypad/%s/%d", game, k), down)
}

func (l *loop) release(k int) {
	if l.confirm != nil && l.confirm.key == k {
		l.confirm = nil
	}
	if l.due != nil && l.due.key == k {
		l.due = nil
	}
	if !l.locked {
		if b := l.buttonAt(k); b != nil {
			l.tell(b, k, false)
		}
	}
	if c, ok := l.held[k]; ok {
		delete(l.held, k)
		l.d.Steps.HoldUp(c, where(k))
	}
}

// confirmDue runs the steps of a press held for its Confirm, or says how
// long that still takes.
func (l *loop) confirmDue() (time.Duration, bool) {
	c := l.confirm
	if c == nil || c.done {
		return 0, false
	}
	left := time.Until(c.since.Add(c.b.Confirm))
	if left > 0 {
		return left, true
	}
	l.due = c
	until := time.Now().Add(confirmRead)
	for l.read(time.Millisecond) {
		if l.due != c {
			return l.confirmDue()
		}
		if !time.Now().Before(until) {
			l.due = nil
			if l.confirm != c {
				return l.confirmDue()
			}
			l.confirm = nil
			return 0, false
		}
	}
	l.due = nil
	if len(l.d.Locks) > 0 {
		return 0, true
	}
	c.done = true
	l.d.Steps.Tap(c.b.Action, where(c.key))
	return l.confirmDue()
}
