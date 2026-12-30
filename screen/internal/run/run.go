// SPDX-License-Identifier: GPL-2.0-or-later

package run

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"unicode"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/gameswitch"
	"github.com/Bananenbaas/commander/screen/internal/keyboard"
	"github.com/Bananenbaas/commander/screen/internal/keys"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/light"
	"github.com/Bananenbaas/commander/screen/internal/procs"
	"github.com/Bananenbaas/commander/screen/internal/proto"
)

type Keyboard interface {
	EnableNotifications() error
	SwitchProfile(p byte) error
	SwitchProfileFresh(p byte) error
	NextEvent(timeout time.Duration) (any, error)
	ReadButtons(p byte) (*proto.Table29, error)
	StreamLights(p *proto.LightPayload) error
	ReadLights(p byte) (*proto.LightPayload, int, error)
	Close() error
}

type Status struct {
	USBRelease   uint16
	Profile      int
	Name         string
	Names        [5]string
	Game         string
	Waiting      string
	Refusal      device.Refusal
	Unconfirmed  bool
	ScreenOff    int
	ScreenFailed string
}

const WaitReplug = "replug"

const (
	WaitFirmware   = "firmware"
	WaitIncomplete = "incomplete"
)

const replugAfter = 3

type StepsRun struct{ Done <-chan struct{} }

func (*StepsRun) Error() string { return "a button's step still runs" }

type Deps struct {
	Open     func() (Keyboard, error)
	Running  func([]string) (map[string]bool, error)
	Exec     *action.Executor
	Now      func() time.Time
	Poll     time.Duration
	Logf     func(format string, args ...any)
	Light    *light.Engine
	Keys     <-chan keys.Event
	Status   func(Status)
	LockHeld func() bool
	Resume   *Resume
	Audio    Audio
	Trace    Trace
	Check    bool
	Checked  func(changed bool)
	Signals  func() map[string]bool
	Switch   *gameswitch.Switch
	Judge    *device.Judge
}

type Trace interface {
	Dump(reason string)
	Missed()
	LightingPause(held bool, duration time.Duration)
	Recent(reason string)
	Mark(text string)
	Answered()
}

type noTrace struct{}

func (noTrace) Dump(string)                       {}
func (noTrace) LightingPause(bool, time.Duration) {}
func (noTrace) Missed()                           {}
func (noTrace) Recent(string)                     {}
func (noTrace) Mark(string)                       {}
func (noTrace) Answered()                         {}

const (
	defaultPoll = 2 * time.Second
	readTimeout = 100 * time.Millisecond
	stopTimeout = 5 * time.Second
	confirmRead = 100 * time.Millisecond
)

type spot struct{ profile, page, position byte }

func (s spot) String() string {
	return fmt.Sprintf("profile %d page %d position %d", s.profile, s.page, s.position)
}

type loop struct {
	cfg     *layout.Config
	open    func() (Keyboard, error)
	running func([]string) (map[string]bool, error)
	now     func() time.Time
	every   time.Duration
	logf    func(string, ...any)
	w       *worker
	status  func(Status)
	last    Status

	names   []string
	order   []string
	managed []layout.Profile
	buttons map[spot]layout.Button
	chords  map[spot]action.Chord

	kb       Keyboard
	active   byte
	expected byte
	held     map[spot]bool
	paused   bool
	confirm  *pendingTap
	recheck  bool
	checked  func(changed bool)
	openMsg  string
	runMsg   string
	resume   *Resume
	failures int
	assumed  bool

	trace   Trace
	signals func() map[string]bool

	sw       *gameswitch.Switch
	switched <-chan struct{}
	ownEnd   bool
	programs []string
	lostMsg  string
	gameWas  string
	gameTold bool
	orderWas []string

	ended   string
	endedAt time.Time

	eng        *light.Engine
	keys       <-chan keys.Event
	flips      map[spot]string
	wasRunning map[string]bool
	nextFrame  time.Time
	streamed   bool
	shown      byte
	ackLogged  bool
	ackMissed  int
	ackSince   time.Time
	lockHeld   func() bool
	lockFrom   time.Time
	silentSets int
	lockOn     bool
	lockUntil  time.Time
	lightUntil time.Time
	lockLogged bool
	lockPauses int
	lockSince  time.Time
	pausedAt   time.Time
	lag        time.Duration
	brightMsg  string
	profNames  [5]string
	namesRead  bool
	stored     map[byte]*proto.LightPayload
	levels     map[byte]int

	mix    mixer
	health health
	scr    screen

	judge          *device.Judge
	refusal        device.Refusal
	refusedRelease uint16
}

func Run(ctx context.Context, cfg *layout.Config, d Deps) (err error) {
	l, err := newLoop(cfg, d)
	if err != nil {
		return err
	}
	var unwatch func()
	l.switched, unwatch = d.Switch.Watch()
	defer unwatch()
	l.leadChosen()
	l.w = startWorker(ctx, d.Exec, l.logf)
	defer func() { err = l.stop() }()
	l.report(Status{Profile: -1, Waiting: "keyboard"})
	next := l.now()
	for ctx.Err() == nil {
		l.drainKeys()
		l.drainChanges()
		l.switchedStep(ctx)
		l.screenStep(ctx)
		l.mixStep(ctx)
		l.healthStep(ctx)
		if !l.now().Before(next) {
			l.poll(ctx)
			next = l.now().Add(l.every)
			continue
		}
		left := next.Sub(l.now())
		if l.kb == nil {
			l.idle(ctx, left)
			continue
		}
		wait := min(left, readTimeout)
		if until, ok := l.confirmDue(ctx); ok {
			wait = min(wait, until)
		}
		if l.kb == nil {
			continue
		}
		if due, ok := l.frameDue(); ok {
			until := due.Sub(l.now())
			if until <= 0 {
				l.frame(ctx)
				continue
			}
			wait = min(wait, until)
		}
		if until, ok := l.mixDue(); ok {
			wait = min(wait, until)
		}
		l.read(ctx, wait)
	}
	return nil
}

func newLoop(cfg *layout.Config, d Deps) (*loop, error) {
	switch {
	case cfg == nil:
		return nil, errors.New("run: no configuration")
	case d.Open == nil:
		return nil, errors.New("run: no way to open the keyboard")
	case d.Exec == nil:
		return nil, errors.New("run: no executor")
	}
	l := &loop{
		cfg: cfg, open: d.Open, status: d.Status, running: d.Running, now: d.Now, every: d.Poll, logf: d.Logf,
		buttons: map[spot]layout.Button{}, chords: map[spot]action.Chord{}, held: map[spot]bool{},
		flips: map[spot]string{}, wasRunning: map[string]bool{}, resume: d.Resume, lockHeld: d.LockHeld,
		recheck: d.Check, checked: d.Checked, signals: d.Signals, sw: d.Switch,
	}
	if d.Light != nil && anyLit(cfg.Profiles) {
		l.eng, l.keys = d.Light, d.Keys
	}
	if d.Audio != nil {
		l.mix.audio, l.mix.changes = d.Audio, d.Audio.Changes()
	}
	if l.running == nil {
		l.running = procs.Running
	}
	if l.now == nil {
		l.now = time.Now
	}
	if l.every <= 0 {
		l.every = defaultPoll
	}
	if l.logf == nil {
		l.logf = func(string, ...any) {}
	}
	l.judge = d.Judge
	if l.judge == nil {
		l.judge = &device.Judge{Now: l.now, Logf: l.logf}
	}
	l.trace = d.Trace
	if l.trace == nil {
		l.trace = noTrace{}
	}
	profiles := append([]layout.Profile(nil), cfg.Profiles...)
	sort.SliceStable(profiles, func(i, j int) bool { return profiles[i].Number < profiles[j].Number })
	l.names = append([]string(nil), procs.Swarm...)
	seen := map[string]bool{}
	for _, n := range procs.Swarm {
		seen[n] = true
	}
	for _, g := range cfg.Games {
		if n := g.Program; n != "" && !seen[n] {
			seen[n] = true
			l.names = append(l.names, n)
			l.programs = append(l.programs, n)
		}
	}
	for _, p := range profiles {
		found := false
		for _, b := range p.Buttons {
			found = true
			s := spot{p.Number, byte(b.Page), byte(b.Position)}
			l.buttons[s] = b
			if name := flipsState(p.Light, b); name != "" {
				l.flips[s] = name
			}
			if b.Mode == layout.Hold {
				var c action.Chord
				ok := len(b.Action) == 1
				if ok {
					c, ok = b.Action[0].(action.Chord)
				}
				if !ok {
					return nil, fmt.Errorf("run: %s: a hold button needs exactly one key chord", s)
				}
				l.chords[s] = c
			}
		}
		if found {
			l.managed = append(l.managed, p)
		}
	}
	return l, nil
}

func (l *loop) report(s Status) {
	s.ScreenOff, s.ScreenFailed = l.scr.minutes, l.scr.failed
	if l.status == nil || s == l.last {
		return
	}
	l.whyGame(s)
	l.last = s
	l.status(s)
}

func (l *loop) whyGame(s Status) {
	if !appdata.Detailed() || s.Waiting != "" || s.Profile < 0 {
		return
	}
	if l.gameTold && s.Game == l.gameWas {
		return
	}
	name := s.Game
	if name == "" {
		name = gameswitch.DesktopName(l.cfg.Desktop)
	}
	appdata.Detailf("KB7: the active game profile is %s: %s", name, gameswitch.Why(l.sw, l.cfg.Games, l.cfg.Desktop, l.order, l.gameWas, l.orderWas))
	l.gameWas, l.orderWas, l.gameTold = s.Game, slices.Clone(l.order), true
}

func (l *loop) ready() {
	if l.failures >= replugAfter || l.health.silent {
		l.report(Status{Profile: -1, Waiting: WaitReplug})
		return
	}
	var release uint16
	if k, ok := l.kb.(interface{ USBRelease() uint16 }); ok {
		release = k.USBRelease()
	}
	l.report(Status{USBRelease: release, Profile: int(l.active), Name: l.nameOf(l.active), Names: l.profNames, Game: l.game(), Unconfirmed: l.assumed})
}

func (l *loop) game() string {
	if g, ok := l.picked(); ok {
		if g == nil {
			return ""
		}
		return g.Name
	}
	if len(l.order) == 0 {
		return ""
	}
	for _, g := range l.cfg.Games {
		if g.Program == l.order[0] {
			return g.Name
		}
	}
	return ""
}

func (l *loop) waiting() {
	if l.failures >= replugAfter {
		l.report(Status{Profile: -1, Waiting: WaitReplug})
		return
	}
	st := Status{Profile: -1, Waiting: "keyboard", Refusal: l.refusal, USBRelease: l.refusedRelease}
	switch l.refusal.Kind {
	case device.Firmware:
		st.Waiting = WaitFirmware
	case device.Incomplete:
		st.Waiting = WaitIncomplete
	}
	l.report(st)
}

func (l *loop) answered() {
	was := l.failures >= replugAfter
	l.failures = 0
	if was {
		l.ready()
	}
}

func (l *loop) failed() {
	l.failures++
	if l.failures == replugAfter {
		l.logf("the keyboard does not answer; unplug it and plug it back in")
		l.trace.Dump(fmt.Sprintf("the keyboard does not answer: %d failed connects or switches in a row", l.failures))
	}
}

func (l *loop) nameOf(p byte) string {
	if int(p) < len(l.profNames) {
		return l.profNames[p]
	}
	return ""
}

func (l *loop) prof(p byte) string {
	if n := l.nameOf(p); n != "" {
		return fmt.Sprintf("profile %d (%s)", p, n)
	}
	return fmt.Sprintf("profile %d", p)
}

func (l *loop) readNames() {
	l.profNames, l.namesRead = [5]string{}, false
	nk, ok := l.kb.(interface{ ProfileNames() ([5]string, error) })
	if !ok {
		return
	}
	names, err := nk.ProfileNames()
	if err != nil {
		l.logf("reading the profile names: %v", err)
		return
	}
	for i, n := range names {
		l.profNames[i] = cleanName(n)
	}
	l.namesRead = true
}

func cleanName(n string) string {
	n = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(n, ""))
	return strings.TrimSpace(n)
}

func sleep(ctx context.Context, d time.Duration) {
	if d <= 0 {
		return
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
	case <-ctx.Done():
	}
}

func (l *loop) logOnce(last *string, msg string) {
	if *last != msg {
		l.logf("%s", msg)
		*last = msg
	}
}

func (l *loop) poll(ctx context.Context) {
	running, err := l.running(l.names)
	if err != nil {
		l.logOnce(&l.runMsg, fmt.Sprintf("checking the running programs: %v", err))
		return
	}
	l.runMsg = ""
	if ctx.Err() != nil {
		return
	}
	l.order = l.sw.Order(l.order, running, l.cfg.Games)
	if l.sw.Seen(l.programs, running) {
		l.ownEnd = true
		l.logf("a game started or ended: the game profile switched to by hand no longer holds")
	}
	l.noteStarts(running)
	if anyOf(running, procs.Swarm) {
		if !l.paused {
			l.paused, l.recheck, l.resume, l.failures = true, true, nil, 0
			l.refusal = l.judge.See(nil)
			l.logf("Swarm II is running; leaving the keyboard to it until it closes")
			l.shut(ctx, true)
			l.report(Status{Profile: -1, Waiting: "Swarm II"})
		}
		return
	}
	if l.paused {
		l.paused = false
		l.logf("Swarm II has closed; taking the keyboard back")
	}
	if l.kb == nil {
		l.connect(ctx)
		return
	}
	l.follow(ctx)
}

func (l *loop) switchedStep(ctx context.Context) {
	select {
	case <-l.switched:
	default:
		return
	}
	own := l.ownEnd
	l.ownEnd = false
	if l.kb == nil || l.paused {
		return
	}
	if _, ok := l.sw.Get(); !ok && !own {
		l.poll(ctx)
		return
	}
	l.follow(ctx)
}

func (l *loop) follow(ctx context.Context) {
	want := l.expect()
	if want == l.expected {
		if l.last.Waiting == "" && l.last.Profile >= 0 && l.last.Game != l.game() {
			l.ready()
		}
		return
	}
	if want == l.active {
		l.logf("%s is already active", l.prof(want))
		l.expected = want
		l.ready()
		return
	}
	if l.locked() {
		return
	}
	l.logf("switching to %s", l.prof(want))
	if l.switchTo(ctx, want, switchPlain) {
		l.ready()
	}
}

func anyOf(running map[string]bool, names []string) bool {
	for _, n := range names {
		if running[n] {
			return true
		}
	}
	return false
}

func (l *loop) expect() byte {
	p, _ := l.place(nil)
	return p
}

func (l *loop) picked() (*layout.Game, bool) {
	p, ok := l.sw.Get()
	if !ok {
		return nil, false
	}
	g, found := gameswitch.Find(p, l.cfg.Games, l.cfg.Desktop)
	if !found {
		l.logOnce(&l.lostMsg, fmt.Sprintf("no game profile is called %q; the game profile stays", p.Name))
	} else {
		l.lostMsg = ""
		l.sw.Pin(p, g)
	}
	return g, found
}

func (l *loop) lead(p byte) {
	if !l.sw.Leads(gameswitch.LeadKB7) {
		return
	}
	pick, ok := gameswitch.UsingKB7(l.cfg, p)
	if !ok {
		l.logf("no game profile uses %s; the game profile stays", l.prof(p))
		return
	}
	name := pick.Name
	if pick.Desktop {
		name = gameswitch.DesktopName(l.cfg.Desktop)
	}
	l.logf("%s was chosen on the keyboard: switching to the game profile %s", l.prof(p), name)
	l.expected = p
	l.sw.Set(pick)
}

func (l *loop) connect(ctx context.Context) {
	want, r := l.expect(), l.resume
	target, why := l.place(r)
	how := switchFresh
	if r != nil {
		on, known := r.On, r.Known
		if r.Active {
			on, known = r.Profile, true
		}
		if known {
			how = switchPlain
			if target == on {
				how = switchNone
			}
		}
	}
	kb, err := l.open()
	l.refusal = l.judge.See(err)
	l.refusedRelease = 0
	var layoutErr *device.LayoutError
	if l.refusal.Kind != device.NotRefused && errors.As(err, &layoutErr) {
		l.refusedRelease = layoutErr.Release
	}
	if err != nil {
		msg := fmt.Sprintf("opening the keyboard: %v", err)
		if errors.Is(err, device.ErrNotFound) {
			msg = "waiting for the keyboard"
			l.failures, l.resume = 0, nil
		} else {
			l.failed()
		}
		l.logOnce(&l.openMsg, msg)
		l.waiting()
		return
	}
	l.openMsg = ""
	l.kb = kb
	l.resetMixer()
	l.stored, l.levels = map[byte]*proto.LightPayload{}, map[byte]int{}
	if !l.release(ctx) {
		return
	}
	if err := kb.EnableNotifications(); err != nil {
		l.logf("enabling touch notifications: %v", err)
		l.failed()
		l.drop(ctx)
		return
	}
	l.failures = 0
	l.resume = nil
	l.nextFrame, l.streamed, l.ackLogged, l.lockLogged = l.now().Add(quiet), false, false, false
	l.mix.after, l.mix.owed = l.now().Add(quiet), false
	l.startHealth()
	l.readNames()
	l.sayPlace(r, target, why)
	if !l.switchTo(ctx, target, how) {
		return
	}
	l.expected = want
	l.logf("keyboard ready on %s", l.prof(target))
	l.scr.due = true
	l.ready()
	if l.recheck {
		l.check(ctx)
	}
}

const (
	switchPlain = iota
	switchFresh
	switchNone
)

func (l *loop) switchTo(ctx context.Context, p byte, how int) bool {
	if !l.release(ctx) {
		return false
	}
	if l.ended != "" && how != switchNone {
		l.trace.Mark(fmt.Sprintf("switching to profile %d, %dms after %s was seen ending", p, l.now().Sub(l.endedAt).Milliseconds(), l.ended))
		l.ended = ""
	}
	var err error
	switch how {
	case switchPlain:
		err = l.kb.SwitchProfile(p)
	case switchFresh:
		err = l.kb.SwitchProfileFresh(p)
	}
	if err != nil {
		l.failed()
		if !errors.Is(err, device.ErrTimeout) {
			l.logf("switching to profile %d: %v", p, err)
			l.drop(ctx)
			return false
		}
		l.logf("the keyboard did not confirm the switch to profile %d; assuming it is active", p)
	}
	l.active, l.expected, l.assumed = p, p, err != nil
	if !l.activate(ctx) {
		return false
	}
	if err == nil {
		l.failures = 0
		if how != switchNone {
			l.trace.Answered()
		}
	}
	return true
}

func (l *loop) drop(ctx context.Context) {
	l.shut(ctx, false)
	if l.kb == nil {
		l.waiting()
	}
}

func (l *loop) shut(ctx context.Context, rest bool) {
	if !l.release(ctx) || l.kb == nil {
		return
	}
	if rest {
		if err := l.rest(); err != nil {
			l.logf("leaving the keyboard's lighting: %v", err)
		}
	}
	l.streamed = false
	if err := l.kb.Close(); err != nil {
		l.logf("closing the keyboard: %v", err)
	}
	l.kb = nil
	l.scr = screen{}
}

func (l *loop) release(ctx context.Context) bool {
	clear(l.held)
	l.confirm = nil
	done := make(chan struct{})
	l.w.add(op{kind: opRelease, what: "releasing the held keys", done: done})
	select {
	case <-done:
		return true
	case <-ctx.Done():
		return false
	}
}

func (l *loop) check(ctx context.Context) {
	changed, unread := false, false
	for _, p := range l.managed {
		t, err := l.kb.ReadButtons(p.Number)
		if err != nil {
			l.logf("reading the buttons of profile %d: %v", p.Number, err)
			if errors.Is(err, device.ErrDisconnected) || errors.Is(err, device.ErrClosed) {
				l.drop(ctx)
				return
			}
			unread = true
			continue
		}
		if bad := stale(t, p.Buttons); len(bad) > 0 {
			changed = true
			l.logf("profile %d, %s: the keyboard's button table differs from the layout (Swarm II may have changed it); run kb7screen apply to put the buttons back",
				p.Number, positions(bad))
		}
	}
	if l.renamed() {
		changed = true
	}
	if unread && !changed {
		return
	}
	l.recheck = false
	if l.checked != nil {
		l.checked(changed)
	}
}

func (l *loop) renamed() bool {
	if !l.namesRead {
		return false
	}
	profiles := append([]layout.Profile(nil), l.cfg.Profiles...)
	sort.SliceStable(profiles, func(i, j int) bool { return profiles[i].Number < profiles[j].Number })
	differs := false
	for _, p := range profiles {
		if p.Name == "" || int(p.Number) >= len(l.profNames) {
			continue
		}
		if got, want := l.profNames[p.Number], cleanName(p.Name); got != want {
			differs = true
			l.logf("profile %d is named %q on the keyboard, not %q", p.Number, got, want)
		}
	}
	return differs
}

type place struct{ page, position int }

func stale(t *proto.Table29, buttons []layout.Button) []place {
	var bad []place
	for _, b := range buttons {
		i, err := proto.Entry29Index(b.Page, b.Position)
		if err != nil {
			continue
		}
		e := t.Entry(i)
		if e.Kind != proto.KindApp || e.Slot == 0 || e.Label != b.Label {
			bad = append(bad, place{b.Page, b.Position})
		}
	}
	sort.Slice(bad, func(i, j int) bool {
		if bad[i].page != bad[j].page {
			return bad[i].page < bad[j].page
		}
		return bad[i].position < bad[j].position
	})
	return bad
}

func positions(ps []place) string {
	var groups []string
	for i := 0; i < len(ps); {
		j := i
		var nums []string
		for ; j < len(ps) && ps[j].page == ps[i].page; j++ {
			nums = append(nums, strconv.Itoa(ps[j].position))
		}
		word := "position "
		if len(nums) > 1 {
			word = "positions "
		}
		groups = append(groups, fmt.Sprintf("page %d %s%s", ps[i].page, word, strings.Join(nums, ", ")))
		i = j
	}
	return strings.Join(groups, "; ")
}

func (l *loop) read(ctx context.Context, timeout time.Duration) bool {
	ev, err := l.kb.NextEvent(timeout)
	if err != nil {
		if errors.Is(err, device.ErrTimeout) {
			return errors.Is(err, keyboard.ErrSkipped)
		}
		l.logf("reading the keyboard: %v; opening it again", err)
		l.drop(ctx)
		return true
	}
	l.answered()
	switch ev := ev.(type) {
	case proto.ProfileChanged:
		if !l.release(ctx) {
			return true
		}
		chosen := ev.Profile != l.active
		l.active, l.assumed = ev.Profile, false
		l.logf("%s is active", l.prof(ev.Profile))
		if chosen {
			l.lead(ev.Profile)
		}
		if l.activate(ctx) {
			l.ready()
		}
	case proto.Touch:
		l.touch(ev)
	case proto.SystemSlide:
		l.systemSlide(ev)
	case proto.ProgramSlide:
		l.programSlide(ev)
	case proto.Redraw:
		if ev.View == redrawMain {
			l.mixRedraw()
		}
	case proto.Brightness:
		if l.eng != nil {
			l.setBrightness(ev.Percent)
		}
	}
	return true
}

func (l *loop) touch(ev proto.Touch) {
	s := spot{l.active, ev.Page, ev.Position}
	l.confirm = nil
	b, ok := l.buttons[s]
	if !ok || (ev.Down && ev.Kind != proto.TypeApp) {
		return
	}
	what := s.String()
	switch {
	case b.Mode == layout.Tap:
		if ev.Down {
			if need := l.w.exec.HoldFor(b.Action, b.Press()); need > 0 {
				l.confirm = &pendingTap{s: s, b: b, since: l.now(), need: need}
				return
			}
			l.tapAction(s, b, 0, what)
		}
	case ev.Down:
		if !l.held[s] {
			l.held[s] = true
			l.sent(s, []action.Step{l.chords[s]})
			l.w.add(op{kind: opHoldDown, chord: l.chords[s], what: what})
		}
	default:
		if l.held[s] {
			delete(l.held, s)
			l.w.add(op{kind: opHoldUp, what: what})
		}
	}
}

type pendingTap struct {
	s     spot
	b     layout.Button
	since time.Time
	need  time.Duration
	done  bool
}

func (l *loop) tapAction(s spot, b layout.Button, held time.Duration, what string) {
	l.sent(s, b.Action)
	if len(b.Action) > 0 {
		press := b.Press()
		press.Held = held
		l.w.add(op{kind: opTap, steps: b.Action, press: press, what: what})
	}
}

func (l *loop) confirmDue(ctx context.Context) (time.Duration, bool) {
	c := l.confirm
	if c == nil || c.done {
		return 0, false
	}
	left := c.since.Add(c.need).Sub(l.now())
	if left > 0 {
		return left, true
	}
	until := l.now().Add(confirmRead)
	for l.read(ctx, time.Millisecond) {
		if l.confirm != c {
			return l.confirmDue(ctx)
		}
		if !l.now().Before(until) {
			l.confirm = nil
			return 0, false
		}
	}
	c.done = true
	l.tapAction(c.s, c.b, l.now().Sub(c.since), c.s.String())
	return 0, false
}

func (l *loop) stop() error {
	l.confirm = nil
	var left error
	if !l.w.stop(stopTimeout) {
		l.logf("an action is still running; stopping without waiting for it")
		left = &StepsRun{Done: l.w.gone()}
	}
	l.leave()
	return left
}

func (l *loop) leave() {
	if l.kb == nil {
		return
	}
	defer func() {
		if err := l.kb.Close(); err != nil {
			l.logf("closing the keyboard: %v", err)
		}
		l.kb = nil
	}()
	if err := l.rest(); err != nil {
		l.logf("leaving the keyboard's lighting: %v", err)
	}
}
