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

type Status struct {
	Connected      bool
	BaseCamp       bool
	PicturesFailed bool
	Game           string
	Refusal        device.Refusal
}

type Runner interface {
	Tap(steps []action.Step, what string)
	HoldDown(c action.Chord, what string)
	HoldUp(c action.Chord, what string)
}

type Setup struct {
	Games   []layout.Game
	Desktop *layout.Game
	Pad     *layout.Pad
}

type Deps struct {
	Open                func() (Transport, error)
	Load                func() (*Setup, error)
	Running             func([]string) (map[string]bool, error)
	Steps               Runner
	Reload              <-chan struct{}
	Locks               <-chan bool
	Status              func(Status)
	Logf                func(format string, args ...any)
	Poll, Retry, Answer time.Duration
	Look                func(layout.Button) layout.Button
	Values              <-chan struct{}
	Pressed             func(v layout.PluginValue, button string, down bool)
	Switch              *gameswitch.Switch
	Judge               *device.Judge
}

const KeyGap = 250 * time.Millisecond

const (
	defaultPoll  = 2 * time.Second
	defaultRetry = 5 * time.Second
	readWait     = 100 * time.Millisecond
	betweenKeys  = time.Millisecond
	confirmRead  = 100 * time.Millisecond
)

var errNoAnswer = errors.New("the DisplayPad did not answer")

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
	started bool

	t        Transport
	ready    bool
	retryAt  time.Time
	paused   bool
	locked   bool
	failed   bool
	order    []string
	shown    string
	sent     [Keys][32]byte
	have     [Keys]bool
	sentAt   [Keys]time.Time
	redrawAt time.Time
	bright   int
	down     [Keys]bool
	held     map[int]action.Chord
	confirm  *pending
	due      *pending
	switched <-chan struct{}
	ownEnd   bool
	gameWas  string
	gameTold bool
	orderWas []string
	openMsg  string
	runMsg   string
	loadMsg  string
	brighMsg string
	picMsg   [Keys]string

	drawn [Keys]drawing

	refusal device.Refusal
}

type pending struct {
	key   int
	b     layout.Button
	since time.Time
	done  bool
}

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

func (l *loop) switchedBy() {
	own := l.ownEnd
	l.ownEnd = false
	if _, ok := l.d.Switch.Get(); !ok && !own {
		l.poll()
		return
	}
	l.follow()
}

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

func (l *loop) file() string { return l.setup.Pad.ShownFile(l.game(), l.setup.Desktop) }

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

func (l *loop) fail(what string, err error) {
	l.logf("DisplayPad: %s: %v", what, err)
	if errors.Is(err, errNoAnswer) {
		l.failed = true
	}
	l.drop()
	l.retryAt = time.Now().Add(l.d.Retry)
}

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

func (l *loop) command(c []byte) error {
	start := time.Now()
	err := l.send(c)
	l.wrote(c, false, start, err)
	return err
}

func (l *loop) send(c []byte) error {
	if !Allowed(c) {
		return errRefused
	}
	if err := l.t.WriteCommand(c); err != nil {
		return err
	}
	return l.await(func(r []byte) bool { return echoes(c, r) })
}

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

func (l *loop) image(c, data []byte) error {
	start := time.Now()
	err := l.sendImage(c, data)
	l.wrote(c, true, start, err)
	return err
}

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
		l.logOnce(&l.brighMsg, "DisplayPad: the brightness was not answered")
		return true
	}
	l.fail("sending the brightness", err)
	return false
}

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

func (l *loop) sendKey(k int, data []byte, sum [32]byte) bool {
	l.have[k] = false
	if err := l.image(keyCommand(k), data); err != nil {
		l.fail("sending the pictures", err)
		return false
	}
	l.sent[k], l.have[k], l.sentAt[k] = sum, true, time.Now()
	return true
}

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

func (l *loop) black() error { return l.image(panelCommand(), panelData(nil)) }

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

func (l *loop) reloaded() {
	lock, crop := l.setup.Pad.LockPicture, l.setup.Pad.LockCrop
	if !l.load() {
		return
	}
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
