// SPDX-License-Identifier: GPL-2.0-or-later

// Package apply puts the configured layouts on the keyboard and gives the
// positions kb7screen has taken over back their original contents.
//
// Nothing is retried: the first keyboard error stops the work and is returned
// with its context. The ledger is changed in memory; it is stored through the
// caller's save function at fixed points, and the caller saves it once more
// when Apply or Restore returns.
//
// Canceling the context stops Apply and Restore only where nothing is left
// half done: never during a picture upload, and never between a profile's
// table writes. They then return ErrStopped.
package apply

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/ledger"
	"github.com/Bananenbaas/commander/screen/internal/light"
	"github.com/Bananenbaas/commander/screen/internal/picture"
	"github.com/Bananenbaas/commander/screen/internal/proto"
)

// Keyboard holds the keyboard operations apply and restore use. The
// keyboard package's *KB provides them.
type Keyboard interface {
	EnableNotifications() error
	SwitchProfile(p byte) error
	SwitchProfileFresh(p byte) error
	NextEvent(timeout time.Duration) (any, error)
	SeenProfile() (byte, bool)
	ReadButtons(p byte) (*proto.Table29, error)
	ReadTypes(p byte) (*proto.Table25, error)
	Upload(slot byte, data []byte) error
	WriteButtons(t *proto.Table29) error
	WriteTypes(t *proto.Table25) error
	WaitRedraw(timeout time.Duration) error
	ReadLightsTable(p byte) (*proto.Table11, error)
	WriteLightsTable(t *proto.Table11) error
	ReadNamesTable() (*proto.Table16, error)
	WriteNamesTable(t *proto.Table16) error
	FactoryReset() error
}

// ErrStopped is returned, wrapping the context's error, when Apply or Restore
// stopped because its context was canceled.
var ErrStopped = errors.New("apply: stopped")

// stopped returns ErrStopped once ctx is canceled, and nil before.
func stopped(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("%w (%w)", ErrStopped, err)
	}
	return nil
}

// Rename is one profile given a new name.
type Rename struct {
	Profile byte
	Name    string
}

// Report says what Apply or Restore did.
type Report struct {
	Uploaded, Skipped []ledger.Owner // buttons whose picture was sent, or was already in its slot
	Restored          []ledger.Owner // positions given back their original contents
	Lighting          []byte         // profiles whose stored lighting was written
	Renamed           []Rename       // profiles given a new name
	Written           []byte         // profiles whose defaults were written
	Kept              []byte         // profiles that already held their defaults: read, not written
	Notes             []string       // things the user should know about
	// Began is set once WriteDefaults has sent its first table to the
	// keyboard, also when that write failed: from then on the keyboard may
	// hold part of the defaults. FactoryReset sets it once the reset is on
	// its way: from then on the keyboard may have been reset.
	Began bool
	// On is the profile Apply left the keyboard on, or NoProfile when that
	// is not known: no profile was given to start from and none was switched
	// to, or a switch failed.
	On int
}

// NoProfile says the active profile is not known.
const NoProfile = noProfile

const (
	maxProfile = 4

	noProfile = -1               // the active profile is not known
	eventWait = time.Millisecond // longest wait for one report of waiting input
	maxEvents = 64               // most waiting reports read before a switch is left out

	redrawTimeout = 5 * time.Second // wait for the redraw that follows a type table
)

// session is the keyboard during one Apply or Restore. It remembers the
// profile the keyboard last confirmed, so that a switch to the profile that
// is already active is not sent: the keyboard does not confirm such a switch.
// While the active profile is not known, as at the first switch of a session
// that was given none, the switch goes through another profile first
// (SwitchProfileFresh).
//
// A session can start from a profile its caller saw the keyboard on. The
// keyboard cannot be asked which profile is active; it only reports changes.
// So before a switch is left out, the session reads the input that waits and
// asks for the last profile notification read (SeenProfile), which also
// covers the reports dropped while something else was waited for. What stays
// unseen is a change made on the keyboard between the caller's last look and
// the opening of the keyboard here.
type session struct {
	kb       Keyboard
	active   int  // the profile the keyboard is on as far as known, or noProfile
	switched bool // a switch was sent, so the keyboard may have left its profile
}

func newSession(kb Keyboard, active int) *session {
	if active < 0 || active > maxProfile {
		active = noProfile
	}
	return &session{kb: kb, active: active}
}

// switchTo makes p the active profile. The switch is left out when the
// keyboard last confirmed p and the input that waits reports no change since.
// A failed switch leaves the active profile unknown. After a switch that was
// sent, the button table of p is read, so that a table written next does not
// follow the keyboard's confirmation directly; see readAfterEvent. The error
// names p.
func (s *session) switchTo(p byte) error {
	if err := s.switchBare(p); err != nil {
		return profileErr(p, err)
	}
	return nil
}

// switchBare is switchTo with the keyboard's error as it is.
func (s *session) switchBare(p byte) error {
	if s.active == int(p) {
		s.follow()
		if s.active == int(p) {
			return nil
		}
	}
	known := s.active != noProfile
	s.active = noProfile
	s.switched = true
	var err error
	if known {
		err = s.kb.SwitchProfile(p)
	} else {
		err = s.kb.SwitchProfileFresh(p)
	}
	if err != nil {
		return err
	}
	s.active = int(p)
	return readAfterEvent(s.kb, p)
}

// readAfterEvent reads the button table of p and drops it. No table (0x29,
// 0x25, 0x11, 0x16) is written directly after an event of the keyboard, which
// is the confirmation of a profile switch or a redraw request: a table read
// comes between them. Measured on 2026-11-29: the first table the keyboard
// took right after such an event (0x29 1 ms after a confirmation, 0x29, 0x16
// and 0x11 each 1 ms after a redraw request) left it deaf for about 5 s to
// what came next, and every write that went well had a read before it, whose
// status the keyboard held back for about 105 ms. Why is not known. Waiting
// for the redraw request that follows a switch does not help: that is an
// event too.
func readAfterEvent(kb Keyboard, p byte) error {
	_, err := kb.ReadButtons(p)
	return err
}

// follow reads the input that waits, which the next switch would drop
// unread, and takes the active profile from its profile notifications: the
// profile may have been changed on the keyboard itself. Input that cannot be
// read, or more than maxEvents reports of it, leaves the profile unknown.
func (s *session) follow() {
	for range maxEvents {
		ev, err := s.kb.NextEvent(eventWait)
		if errors.Is(err, device.ErrTimeout) {
			// Nothing waits any more. A notification read and dropped
			// earlier, while something else was waited for, still counts.
			if p, ok := s.kb.SeenProfile(); ok {
				s.active = int(p)
			}
			return
		}
		if err != nil {
			s.active = noProfile
			return
		}
		if c, ok := ev.(proto.ProfileChanged); ok {
			s.active = int(c.Profile)
		}
	}
	s.active = noProfile
}

// job is one configured button with its rendered picture.
type job struct {
	o    ledger.Owner
	b    layout.Button
	data []byte
	hash string
}

// tables are a profile's tables as read in the first pass, with the
// restored positions already written into them. The second pass writes the
// whole type table back, so the restored positions keep their originals.
type tables struct {
	t29 *proto.Table29
	t25 *proto.Table25
}

func where(o ledger.Owner) string {
	return fmt.Sprintf("profile %d page %d position %d", o.Profile, o.Page, o.Position)
}

// Apply puts every layout of cfg on the keyboard.
//
// Every picture is rendered before the keyboard is touched, so a bad file or
// a title that does not fit stops Apply before anything is sent. Then Apply
// works in two passes over the profiles of cfg and those the ledger still
// holds positions in, in ascending order. The first pass reads each profile's
// tables, gives positions that are no longer in the layout their originals
// back, records the originals of positions taken over for the first time and
// stops trusting the slot of a position that no longer shows it; it ends by
// reading the 0x29 tables of the other profiles and keeping the slots of
// launchers kb7screen does not manage out of use (see avoidForeign). The second
// pass assigns slots, sends the pictures and writes the tables, profile by
// profile: the 0x29 table if an entry changed, then the whole 0x25 table,
// after which Apply waits for the keyboard's redraw before it switches to
// another profile. Removed positions have freed their slots before any is
// assigned, and a slot shared with a lower profile is never given to another
// picture while that profile still shows it. With full, every picture is sent
// again.
//
// Last, Apply sets the stored lighting (report 0x11) of every profile whose
// layout has [light] or [stored_light], in ascending order, where the
// keyboard holds other colors or another brightness than the layout asks
// for; see storeLighting. Other profiles' stored lighting is neither read
// nor written.
//
// Then it renames the profiles whose layout has a name that differs from the
// keyboard's, and gives a profile that a game profile no longer uses its
// factory name back when the ledger says apply named it, in one write of
// report 0x16; see rename.
//
// Apply switches to a profile only to write to it. When it switched and
// succeeds, it ends on the profile the run command would choose: the first
// one whose program is running, otherwise the desktop profile; when it had
// nothing to write, the keyboard stays on the profile it is on. running may
// be nil when no program is checked.
//
// Once ctx is canceled, Apply stops before the next profile of either pass,
// or before the next picture. A profile whose pictures it stops between
// still gets its tables written for the pictures already sent, and a slot
// sent in this Apply that a position not yet written shows is no longer
// trusted, so the next Apply sends it again and redraws every position that
// shows it. Apply then returns ErrStopped.
//
// save, which may be nil, is called after the first pass, so the originals
// are stored before anything is overwritten, and after each profile of the
// second pass; an error from it stops Apply. The caller must also save after
// Apply returns, whether or not it failed.
//
// A reporter in ctx (WithProgress) is told how far the second pass is:
// StagePictures before each upload, StageButtons before the tables of each
// profile that is written, StageStored once before the stored lighting and
// the names when a layout has either, and StageFinishing before the last
// switch. The first pass is not reported. Reporting sends nothing to the
// keyboard and changes no call or its order.
func Apply(ctx context.Context, kb Keyboard, cfg *layout.Config, l *ledger.Ledger, full bool, running func(name string) bool, save func() error) (Report, error) {
	return ApplyOn(ctx, kb, cfg, l, full, running, save, NoProfile)
}

// ApplyOn is Apply for a caller that saw the keyboard on profile active just
// before (NoProfile: not known). Apply then needs no detour through another
// profile to be sure of the active one, and sends no switch at all when it
// only writes to that profile. See session for what this relies on.
func ApplyOn(ctx context.Context, kb Keyboard, cfg *layout.Config, l *ledger.Ledger, full bool, running func(name string) bool, save func() error, active int) (rep Report, err error) {
	rep.On = NoProfile
	jobs, err := renderAll(cfg)
	if err != nil {
		return rep, err
	}
	profiles, err := managed(cfg, l)
	if err != nil {
		return rep, err
	}
	if err := stopped(ctx); err != nil {
		return rep, err
	}
	if full {
		l.Forget()
	}
	if err := kb.EnableNotifications(); err != nil {
		return rep, err
	}
	s := newSession(kb, active)
	defer func() { rep.On = s.active }()
	read := map[byte]tables{}
	for _, p := range profiles {
		if err := stopped(ctx); err != nil {
			return rep, err
		}
		t, err := prepare(s, l, p, jobs[p], &rep)
		if err != nil {
			return rep, err
		}
		read[p] = t
	}
	if err := avoidForeign(kb, l, jobs, read, &rep); err != nil {
		return rep, err
	}
	if err := saveLedger(save); err != nil {
		return rep, err
	}
	uploaded := map[byte]bool{}
	count := newTally(ctx, l, profiles, jobs, read)
	for i, p := range profiles {
		if len(jobs[p]) == 0 {
			continue
		}
		done, err := send(ctx, s, l, p, jobs[p], read[p], uploaded, &rep, count)
		if err != nil {
			// A stop leaves the jobs not taken unwritten; any other error
			// may have come before the tables of this profile were
			// written, so all of its jobs count as pending.
			first := 0
			if errors.Is(err, ErrStopped) {
				first = done
			}
			pending := append([]job(nil), jobs[p][first:]...)
			for _, q := range profiles[i+1:] {
				pending = append(pending, jobs[q]...)
			}
			distrust(l, uploaded, pending)
			return rep, err
		}
		if err := saveLedger(save); err != nil {
			return rep, err
		}
	}
	if len(lit(cfg)) > 0 || hasNames(cfg, l) {
		ReportProgress(ctx, Progress{Stage: StageStored})
	}
	for _, p := range lit(cfg) {
		if err := stopped(ctx); err != nil {
			return rep, err
		}
		written, err := storeLighting(s, p)
		if err != nil {
			return rep, err
		}
		if written {
			rep.Lighting = append(rep.Lighting, p.Number)
		}
	}
	if err := stopped(ctx); err != nil {
		return rep, err
	}
	if err := rename(kb, cfg, l, &rep); err != nil {
		return rep, err
	}
	if err := stopped(ctx); err != nil {
		return rep, err
	}
	ReportProgress(ctx, Progress{Stage: StageFinishing})
	if !s.switched {
		// Nothing made Apply leave the profile the keyboard is on. One last
		// look, so that On says where the keyboard is now.
		if s.active != noProfile {
			s.follow()
		}
		return rep, nil
	}
	return rep, s.switchTo(finalProfile(cfg, running))
}

// hasNames reports whether rename has the names table to read: a layout of
// cfg names its profile, or a profile whose name the ledger says apply
// manages is no longer used (freed).
func hasNames(cfg *layout.Config, l *ledger.Ledger) bool {
	for _, p := range cfg.Profiles {
		if p.Name != "" {
			return true
		}
	}
	return len(freed(cfg, l)) > 0
}

// FactoryName is the name a factory-fresh keyboard gives profile p:
// "DEFAULT 01" to "DEFAULT 05".
func FactoryName(p byte) string { return fmt.Sprintf("DEFAULT %02d", int(p)+1) }

// used returns the profiles cfg uses: those with a layout, and those a game
// profile is on, also one without a KB7 file.
func used(cfg *layout.Config) map[byte]bool {
	out := map[byte]bool{}
	for _, p := range cfg.Profiles {
		out[p.Number] = true
	}
	if cfg.Desktop != nil && cfg.Desktop.KB7 != nil {
		out[*cfg.Desktop.KB7] = true
	}
	for _, g := range cfg.Games {
		if g.KB7 != nil {
			out[*g.KB7] = true
		}
	}
	return out
}

// freed returns, in ascending order, the profiles whose name the ledger says
// apply manages and that cfg no longer uses: a game profile that was on it
// was taken off the KB7, moved to another profile or deleted.
func freed(cfg *layout.Config, l *ledger.Ledger) []byte {
	in := used(cfg)
	var out []byte
	for _, p := range l.Named() {
		if !in[p] {
			out = append(out, p)
		}
	}
	return out
}

// rename gives every profile whose layout has a name that differs from the
// keyboard's that name, in one write of report 0x16 (the keyboard holds all
// five names in it, and the write needs no profile switch). A profile that is
// freed (see freed) gets its factory name back in the same write, so the
// keyboard no longer shows the name of a game profile that left it. A profile
// no game profile ever used keeps the name it has. Nothing is read when no
// layout has a name and no profile is freed, and nothing written when every
// name already matches.
//
// The ledger records every profile a layout names (Name), and forgets a freed
// profile once its factory name is on the keyboard, and a profile in use
// whose layout has no name: that name is the keyboard's own.
func rename(kb Keyboard, cfg *layout.Config, l *ledger.Ledger, rep *Report) error {
	type want struct {
		p    byte
		name string
	}
	var wants []want
	for _, p := range cfg.Profiles {
		if p.Name != "" {
			wants = append(wants, want{p.Number, p.Name})
		} else {
			l.Unname(p.Number)
		}
	}
	gone := freed(cfg, l)
	for _, p := range gone {
		wants = append(wants, want{p, FactoryName(p)})
	}
	if len(wants) == 0 {
		return nil
	}
	sort.Slice(wants, func(i, j int) bool { return wants[i].p < wants[j].p })
	t, err := kb.ReadNamesTable()
	if err != nil {
		return fmt.Errorf("profile names: %w", err)
	}
	for _, p := range cfg.Profiles {
		if p.Name != "" {
			l.Name(p.Number)
		}
	}
	var done []Rename
	for _, w := range wants {
		if t.Name(int(w.p)) == w.name {
			continue
		}
		if err := t.SetName(int(w.p), w.name); err != nil {
			return profileErr(w.p, err)
		}
		done = append(done, Rename{w.p, w.name})
	}
	if len(done) > 0 {
		if err := kb.WriteNamesTable(t); err != nil {
			return fmt.Errorf("profile names: %w", err)
		}
		rep.Renamed = append(rep.Renamed, done...)
	}
	for _, p := range gone {
		l.Unname(p)
	}
	return nil
}

// lit returns the profiles of cfg with [light] or [stored_light], in
// ascending order.
func lit(cfg *layout.Config) []layout.Profile {
	var out []layout.Profile
	for _, p := range cfg.Profiles {
		if p.Light != nil || p.StoredLight != nil {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Number < out[j].Number })
	return out
}

// readStored reads the stored lighting (report 0x11) of profile p. When the
// table cannot be read while another profile is active (reading the table
// of an inactive profile is not measured), it switches to p and reads it
// again.
func readStored(s *session, p byte) (*proto.Table11, error) {
	t, err := s.kb.ReadLightsTable(p)
	if err != nil {
		if err := s.switchBare(p); err != nil {
			return nil, profileErr(p, fmt.Errorf("stored lighting: %w", err))
		}
		if t, err = s.kb.ReadLightsTable(p); err != nil {
			return nil, profileErr(p, err)
		}
	}
	return t, nil
}

// writeStored switches to the profile t names and writes t as its stored
// lighting.
func writeStored(s *session, t *proto.Table11) error {
	p := t.Profile()
	if err := s.switchBare(p); err != nil {
		return profileErr(p, fmt.Errorf("stored lighting: %w", err))
	}
	if err := s.kb.WriteLightsTable(t); err != nil {
		return profileErr(p, fmt.Errorf("stored lighting: %w", err))
	}
	return nil
}

// storeLighting reads the stored lighting of p (readStored) and writes it
// back when it differs from what the layout asks for, switching to p first
// (writeStored). The colors
// asked for are the [stored_light] color on every LED when it gives one,
// else the still picture of the [light] layers (light.Still), else the ones
// the keyboard holds; the brightness is the [stored_light] one when given,
// else the keyboard's. Every byte the table does not interpret is written
// back as read. It reports whether it wrote.
func storeLighting(s *session, p layout.Profile) (bool, error) {
	t, err := readStored(s, p.Number)
	if err != nil {
		return false, err
	}
	have := t.Colors()
	colors, brightness := have, t.Brightness()
	sl := p.StoredLight
	switch {
	case sl != nil && sl.Color.A != 0:
		colors = new(proto.LightPayload)
		for led := range light.NumLEDs {
			proto.SetLED(colors, led, sl.Color.R, sl.Color.G, sl.Color.B)
		}
	case p.Light != nil:
		colors = light.Still(p.Light)
	}
	if sl != nil && sl.Brightness >= 0 {
		brightness = sl.Brightness
	}
	if *colors == *have && brightness == t.Brightness() {
		return false, nil
	}
	t.SetColors(colors)
	if err := t.SetBrightness(brightness); err != nil {
		return false, profileErr(p.Number, err)
	}
	if err := writeStored(s, t); err != nil {
		return false, err
	}
	return true, nil
}

// avoidForeign ends the first pass. It reads the 0x29 table of every profile
// not read yet; a table is read for any profile without switching to it.
// Every slot shown by an application button that the ledger does not own
// and that the layouts do not take over belongs to a launcher kb7screen does
// not manage, on any page: the ledger is told to leave such a slot alone, with
// a note. When the layouts' pictures do not fit in the slots that are left,
// avoidForeign refuses, naming the launchers, before any picture is uploaded
// (the first pass may already have restored removed positions).
func avoidForeign(kb Keyboard, l *ledger.Ledger, jobs map[byte][]job, read map[byte]tables, rep *Report) error {
	taken := map[ledger.Owner]bool{}
	hashes := map[string]bool{}
	for _, js := range jobs {
		for _, j := range js {
			taken[j.o] = true
			hashes[j.hash] = true
		}
	}
	shownBy := map[byte][]ledger.Owner{}
	for p := byte(0); p <= maxProfile; p++ {
		t29 := read[p].t29
		if t29 == nil {
			var err error
			if t29, err = kb.ReadButtons(p); err != nil {
				return profileErr(p, err)
			}
		}
		for _, o := range places(int(p)) {
			i, _ := proto.Entry29Index(o.Page, o.Position)
			e := t29.Entry(i)
			if e.Kind != proto.KindApp || e.Slot < 1 || e.Slot > ledger.MaxSlot || taken[o] {
				continue
			}
			if _, owned := l.SlotOf(o); owned {
				continue
			}
			shownBy[e.Slot] = append(shownBy[e.Slot], o)
		}
	}
	var launchers []string
	for n := byte(1); n <= ledger.MaxSlot; n++ {
		if len(shownBy[n]) == 0 {
			continue
		}
		l.Block(n)
		var at []string
		for _, o := range shownBy[n] {
			at = append(at, where(o))
		}
		launchers = append(launchers, at...)
		rep.Notes = append(rep.Notes, fmt.Sprintf("slot %d is shown by %s, which kb7screen does not manage; it is not changed", n, strings.Join(at, " and ")))
	}
	if free := ledger.MaxSlot - len(shownBy); len(hashes) > free {
		return fmt.Errorf("the layouts hold %d different pictures, but launchers that kb7screen does not manage show %d of the %d slots (%s); empty them with kb7screen clear-launchers: %w",
			len(hashes), len(shownBy), ledger.MaxSlot, strings.Join(launchers, ", "), ledger.ErrNoSlot)
	}
	return nil
}

// distrust forgets the content of every slot sent in this Apply that one of
// the pending jobs, whose positions may not have been written, still uses: those
// positions were not redrawn, and the next Apply must send the slot again to
// redraw them.
func distrust(l *ledger.Ledger, uploaded map[byte]bool, pending []job) {
	for _, j := range pending {
		if n, ok := l.SlotOf(j.o); ok && uploaded[n] {
			l.ForgetSlot(n)
		}
	}
}

func saveLedger(save func() error) error {
	if save == nil {
		return nil
	}
	if err := save(); err != nil {
		return fmt.Errorf("saving the ledger: %w", err)
	}
	return nil
}

// renderAll renders every button, sorted per profile by page and position,
// and refuses layouts that need more pictures than there are slots.
func renderAll(cfg *layout.Config) (map[byte][]job, error) {
	jobs, n, err := renderJobs(cfg)
	if err != nil {
		return nil, err
	}
	if n > ledger.MaxSlot {
		return nil, fmt.Errorf("the layouts hold %d different pictures and there are %d slots: %w", n, ledger.MaxSlot, ledger.ErrNoSlot)
	}
	return jobs, nil
}

// CheckPictures renders every button of cfg and returns the number of
// different pictures, or an error naming the button that does not render.
func CheckPictures(cfg *layout.Config) (int, error) {
	_, n, err := renderJobs(cfg)
	return n, err
}

// renderJobs renders every button, sorted per profile by page and position,
// and counts the different pictures.
func renderJobs(cfg *layout.Config) (map[byte][]job, int, error) {
	jobs := map[byte][]job{}
	hashes := map[string]bool{}
	for _, p := range cfg.Profiles {
		for _, b := range p.Buttons {
			data, err := render(b)
			if err != nil {
				// The file as the folder names it: a layout in its root, or
				// a KB7 file such as kb7/profiles/x.toml.
				name := filepath.Base(p.File)
				if rel, rerr := filepath.Rel(cfg.Dir, p.File); rerr == nil && !strings.HasPrefix(rel, "..") {
					name = filepath.ToSlash(rel)
				}
				return nil, 0, fmt.Errorf("%s: page %d position %d: %w", name, b.Page, b.Position, err)
			}
			h := picture.Hash(data)
			hashes[h] = true
			o := ledger.Owner{Profile: int(p.Number), Page: b.Page, Position: b.Position}
			jobs[p.Number] = append(jobs[p.Number], job{o: o, b: b, data: data, hash: h})
		}
		js := jobs[p.Number]
		sort.Slice(js, func(i, j int) bool {
			if js[i].o.Page != js[j].o.Page {
				return js[i].o.Page < js[j].o.Page
			}
			return js[i].o.Position < js[j].o.Position
		})
	}
	return jobs, len(hashes), nil
}

// render returns the encoded picture of a button.
func render(b layout.Button) ([]byte, error) {
	img, err := RenderButton(b)
	if err != nil {
		return nil, err
	}
	return picture.Encode(img)
}

// RenderButton draws a button's picture: the part of its own picture its
// crop chooses (all of it, fitted, without a crop), or the built-in style
// with its symbol and title. Apply sends exactly this image.
func RenderButton(b layout.Button) (*image.NRGBA, error) {
	if b.Picture != "" {
		src, err := loadPNG(b.Picture)
		if err != nil {
			return nil, err
		}
		return picture.CropInto(src, picture.W, picture.H, b.Crop), nil
	}
	var sym image.Image
	if b.Symbol != "" {
		s, err := loadPNG(b.Symbol)
		if err != nil {
			return nil, err
		}
		sym = s
	}
	return picture.Render(b.Style(sym))
}

func loadPNG(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	return img, nil
}

// managed returns, in ascending order, the profiles of cfg and those the
// ledger still holds positions in. It refuses a ledger that lists a position
// kb7screen does not manage, before anything is sent.
func managed(cfg *layout.Config, l *ledger.Ledger) ([]byte, error) {
	set := map[byte]bool{}
	for _, p := range cfg.Profiles {
		set[p.Number] = true
	}
	for p := 0; p <= maxProfile; p++ {
		owners := l.Owners(p)
		if err := checkOwners(owners); err != nil {
			return nil, err
		}
		if len(owners) > 0 {
			set[byte(p)] = true
		}
	}
	out := make([]byte, 0, len(set))
	for p := range set {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out, nil
}

func checkOwners(owners []ledger.Owner) error {
	for _, o := range owners {
		if _, _, err := indexes(o); err != nil {
			return fmt.Errorf("the ledger lists %s, which kb7screen does not manage", where(o))
		}
	}
	return nil
}

// indexes returns the 0x29 and 0x25 entries of a position.
func indexes(o ledger.Owner) (i29, i25 int, err error) {
	if i29, err = proto.Entry29Index(o.Page, o.Position); err != nil {
		return 0, 0, err
	}
	if i25, err = proto.TypeIndex(o.Page, o.Position); err != nil {
		return 0, 0, err
	}
	return i29, i25, nil
}

// places lists every position of a profile that has a 0x29 entry, page by
// page.
func places(profile int) []ledger.Owner {
	var out []ledger.Owner
	for pg := 1; pg <= proto.Pages; pg++ {
		for pos := 0; pos < proto.PagePositions; pos++ {
			if _, err := proto.Entry29Index(pg, pos); err == nil {
				out = append(out, ledger.Owner{Profile: profile, Page: pg, Position: pos})
			}
		}
	}
	return out
}

// showsSlot reports whether e is an application button showing slot n.
func showsSlot(e proto.Entry29, n byte) bool {
	want := proto.AppEntry(n, "")
	return e.Mod == want.Mod && e.Key == want.Key && e.Kind == want.Kind && e.Slot == want.Slot
}

// prepare is the first pass over one profile: it reads the tables, restores
// and releases the positions no longer in the layout, records originals and
// stops trusting slots that a position no longer shows. Nothing else is
// written. The tables are read without switching to the profile (both read
// the same while another profile is active); it switches only when there are
// positions to restore.
func prepare(s *session, l *ledger.Ledger, p byte, jobs []job, rep *Report) (tables, error) {
	t29, err := s.kb.ReadButtons(p)
	if err != nil {
		return tables{}, profileErr(p, err)
	}
	t25, err := s.kb.ReadTypes(p)
	if err != nil {
		return tables{}, profileErr(p, err)
	}

	inLayout := map[ledger.Owner]bool{}
	for _, j := range jobs {
		inLayout[j.o] = true
	}
	var gone []ledger.Owner
	for _, o := range l.Owners(int(p)) {
		if !inLayout[o] {
			gone = append(gone, o)
		}
	}
	if len(gone) > 0 {
		if err := s.switchTo(p); err != nil {
			return tables{}, err
		}
	}
	if err := restore(s.kb, l, t29, t25, gone, rep); err != nil {
		return tables{}, profileErr(p, err)
	}
	if len(gone) > 0 {
		// The restore ended on a redraw request, and the second pass may
		// write to this profile with no switch and no other read before it.
		if err := readAfterEvent(s.kb, p); err != nil {
			return tables{}, profileErr(p, err)
		}
	}

	// A position that does not show the slot the ledger gives it was changed
	// by someone else, who may have reused the slot as well, or an earlier
	// apply stopped before writing it: the slot's picture is not trusted.
	for _, j := range jobs {
		i29, i25, err := indexes(j.o)
		if err != nil {
			return tables{}, fmt.Errorf("%s: %w", where(j.o), err)
		}
		cur := t29.Entry(i29)
		l.RecordOriginal(j.o, ledger.Original{Entry: cur, Type: t25.Type(i25)})
		if n, ok := l.SlotOf(j.o); ok && !showsSlot(cur, n) {
			l.ForgetSlot(n)
			rep.Notes = append(rep.Notes, fmt.Sprintf("%s does not show slot %d; its picture is sent again", where(j.o), n))
		}
	}
	return tables{t29, t25}, nil
}

// send is the second pass over one profile: it assigns the slots, sends the
// pictures that are not in them, writes the 0x29 table once if an entry
// changed and the whole 0x25 table when a position is to be redrawn. It
// switches to the profile only when there is something to send. uploaded
// collects the slots
// sent during this Apply, so every position showing one is redrawn.
//
// Once ctx is canceled, send takes no further job, writes the tables for
// the jobs it has taken and returns ErrStopped. It returns the number of jobs
// taken; the positions of the others are left as they are.
func send(ctx context.Context, s *session, l *ledger.Ledger, p byte, jobs []job, t tables, uploaded map[byte]bool, rep *Report, count *tally) (int, error) {
	var stop error
	slots := make([]byte, 0, len(jobs))
	for _, j := range jobs {
		if stop = stopped(ctx); stop != nil {
			break
		}
		slot, up, err := l.Assign(j.o, j.hash)
		if err != nil {
			return len(slots), fmt.Errorf("%s: %w", where(j.o), err)
		}
		if up {
			err = s.switchTo(p)
			if err == nil {
				count.picture()
				if err = s.kb.Upload(slot, j.data); err != nil {
					err = fmt.Errorf("%s, slot %d: %w", where(j.o), slot, err)
				}
			}
			if err != nil {
				// The slot does not hold the picture, or not all of it. The
				// position stays managed, as the keyboard may still show the
				// slot there, and the next apply sends the picture again.
				l.ForgetSlot(slot)
				return len(slots), err
			}
			uploaded[slot] = true
			count.sent++
			rep.Uploaded = append(rep.Uploaded, j.o)
		} else {
			rep.Skipped = append(rep.Skipped, j.o)
		}
		slots = append(slots, slot)
	}
	done := len(slots)
	if err := write(s, p, jobs[:done], slots, t, uploaded, count); err != nil {
		return done, err
	}
	return done, stop
}

// write is the end of send: it writes the 0x29 table once if the entry of a
// job changed, and then the whole 0x25 table, with every job's position an
// application button and every other position as read, if a position is to
// be redrawn: its entry or type changed, or the slot it shows was sent in
// this Apply. The keyboard redraws once it has taken the 0x25 table over;
// write waits for that, so that no later switch moves a queued change to
// another profile. Nothing stops it half way but a keyboard error.
//
// The per-position type report (0x35) is not used: it names no profile and
// the keyboard queues it, so a switch sent after it can change the wrong
// profile.
func write(s *session, p byte, jobs []job, slots []byte, t tables, uploaded map[byte]bool, count *tally) error {
	changed := false
	redraw := false
	for i, j := range jobs {
		pos, tpos, err := indexes(j.o)
		if err != nil {
			return fmt.Errorf("%s: %w", where(j.o), err)
		}
		want := proto.AppEntry(slots[i], j.b.Label)
		entryChanged := t.t29.Entry(pos) != want
		if entryChanged {
			if err := t.t29.SetEntry(pos, want); err != nil {
				return fmt.Errorf("%s: %w", where(j.o), err)
			}
			changed = true
		}
		if t.t25.Type(tpos) != proto.AppType {
			if err := t.t25.SetType(tpos, proto.AppType); err != nil {
				return fmt.Errorf("%s: %w", where(j.o), err)
			}
			redraw = true
		}
		if entryChanged || uploaded[slots[i]] {
			redraw = true
		}
	}
	if !redraw {
		return nil
	}
	count.tables()
	if err := s.switchTo(p); err != nil {
		return err
	}
	if changed {
		if err := s.kb.WriteButtons(t.t29); err != nil {
			return profileErr(p, err)
		}
	}
	if err := writeTypes(s.kb, t.t25); err != nil {
		return profileErr(p, err)
	}
	count.writes++
	return nil
}

// writeTypes writes a whole type table and waits for the keyboard to redraw,
// which says it has taken the table over. Until then a profile switch could
// move the change to another profile, so an error leaves the caller to stop
// without switching.
func writeTypes(kb Keyboard, t25 *proto.Table25) error {
	if err := kb.WriteTypes(t25); err != nil {
		return err
	}
	if err := kb.WaitRedraw(redrawTimeout); err != nil {
		return fmt.Errorf("the type table was written but the keyboard did not redraw: %w", err)
	}
	return nil
}

// finalProfile is the profile the run command would choose: the one of the
// game started last, or the desktop profile when no game with a profile runs.
// Apply cannot know the start order, so games running now count as started
// together and the first game in the order of cfg.Games wins.
func finalProfile(cfg *layout.Config, running func(string) bool) byte {
	if running == nil {
		return cfg.DesktopProfile()
	}
	m := map[string]bool{}
	for _, g := range cfg.Games {
		if g.Program != "" && running(g.Program) {
			m[g.Program] = true
		}
	}
	p, _ := cfg.Choose(layout.StartOrder(nil, m, cfg.Games))
	return p
}

// Restore gives the positions the ledger lists for profile their recorded
// original contents, releases them and drops their originals. Positions
// without a recorded original are emptied. It switches to profile to do so
// and does not switch back.
//
// Restore works on one profile, whose tables are written together, so a
// canceled ctx stops it only before it touches the keyboard; it then returns
// ErrStopped and nothing was changed.
//
// save, which may be nil, is called once the positions are restored; an error
// from it is returned. The caller must also save after Restore returns,
// whether or not it failed.
func Restore(ctx context.Context, kb Keyboard, l *ledger.Ledger, profile byte, save func() error) (Report, error) {
	var rep Report
	if profile > maxProfile {
		return rep, fmt.Errorf("profile %d: profiles are 0 to %d", profile, maxProfile)
	}
	owners := l.Owners(int(profile))
	if err := checkOwners(owners); err != nil {
		return rep, err
	}
	if len(owners) == 0 {
		rep.Notes = append(rep.Notes, fmt.Sprintf("the ledger lists no positions of profile %d; nothing was changed", profile))
		return rep, nil
	}
	if err := stopped(ctx); err != nil {
		return rep, err
	}
	if err := kb.EnableNotifications(); err != nil {
		return rep, err
	}
	if err := newSession(kb, noProfile).switchTo(profile); err != nil {
		return rep, err
	}
	t29, err := kb.ReadButtons(profile)
	if err != nil {
		return rep, profileErr(profile, err)
	}
	t25, err := kb.ReadTypes(profile)
	if err != nil {
		return rep, profileErr(profile, err)
	}
	if err := restore(kb, l, t29, t25, owners, &rep); err != nil {
		return rep, profileErr(profile, err)
	}
	if err := saveLedger(save); err != nil {
		return rep, err
	}
	return rep, nil
}

// restore writes the originals of owners, checked by checkOwners, into the
// profile's 0x29 and then its whole 0x25, and waits for the keyboard's
// redraw. Once the keyboard has redrawn, it releases
// the positions and drops their originals, so a later takeover records what
// they hold then. An original label the table cannot hold is left empty,
// with a note.
func restore(kb Keyboard, l *ledger.Ledger, t29 *proto.Table29, t25 *proto.Table25, owners []ledger.Owner, rep *Report) error {
	if len(owners) == 0 {
		return nil
	}
	for _, o := range owners {
		i29, i25, err := indexes(o)
		if err != nil {
			return fmt.Errorf("%s: %w", where(o), err)
		}
		orig, _ := l.Original(o) // without one: an all-zero entry and type 00/00
		e := orig.Entry
		if err := t29.SetEntry(i29, e); err != nil {
			e.Label = ""
			if err2 := t29.SetEntry(i29, e); err2 != nil {
				return errors.Join(err, err2)
			}
			rep.Notes = append(rep.Notes, fmt.Sprintf("%s: the original label %q cannot be written back; it is left empty", where(o), orig.Entry.Label))
		}
		if err := t25.SetType(i25, orig.Type); err != nil {
			return err
		}
	}
	if err := kb.WriteButtons(t29); err != nil {
		return err
	}
	if err := writeTypes(kb, t25); err != nil {
		return err
	}
	for _, o := range owners {
		l.Release(o)
		l.ForgetOriginal(o)
		rep.Restored = append(rep.Restored, o)
	}
	return nil
}
