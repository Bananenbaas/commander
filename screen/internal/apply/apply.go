// SPDX-License-Identifier: GPL-2.0-or-later

package apply

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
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

var ErrStopped = errors.New("apply: stopped")

func stopped(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("%w (%w)", ErrStopped, err)
	}
	return nil
}

type Rename struct {
	Profile byte
	Name    string
}

type Report struct {
	Uploaded, Skipped []ledger.Owner
	Restored          []ledger.Owner
	Lighting          []byte
	Renamed           []Rename
	Written           []byte
	Kept              []byte
	Notes             []string
	Began             bool
	On                int
	Chosen            int
}

const NoProfile = noProfile

const (
	maxProfile = 4

	noProfile = -1
	eventWait = time.Millisecond
	maxEvents = 64

	redrawTimeout = 5 * time.Second
)

type session struct {
	kb       Keyboard
	active   int
	chosen   int
	switched bool
}

func newSession(kb Keyboard, active int) *session {
	if active < 0 || active > maxProfile {
		active = noProfile
	}
	return &session{kb: kb, active: active, chosen: noProfile}
}

func (s *session) switchTo(p byte) error {
	if err := s.switchBare(p); err != nil {
		return profileErr(p, err)
	}
	return nil
}

func (s *session) switchBare(p byte) error {
	if was := s.active; was != noProfile {
		s.follow()
		if s.active == int(p) && was == int(p) {
			return nil
		}
		if s.active == int(p) {
			return readAfterEvent(s.kb, p)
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

func readAfterEvent(kb Keyboard, p byte) error {
	_, err := kb.ReadButtons(p)
	return err
}

func (s *session) follow() {
	for range maxEvents {
		ev, err := s.kb.NextEvent(eventWait)
		if errors.Is(err, device.ErrTimeout) {
			if p, ok := s.kb.SeenProfile(); ok {
				s.saw(p)
			}
			return
		}
		if err != nil {
			s.active = noProfile
			return
		}
		if c, ok := ev.(proto.ProfileChanged); ok {
			s.saw(c.Profile)
		}
	}
	s.active = noProfile
}

func (s *session) saw(p byte) {
	if s.active != int(p) {
		s.active, s.chosen = int(p), int(p)
	}
}

type job struct {
	o    ledger.Owner
	b    layout.Button
	data []byte
	hash string
}

type tables struct {
	t29 *proto.Table29
	t25 *proto.Table25
}

func where(o ledger.Owner) string {
	return fmt.Sprintf("profile %d page %d position %d", o.Profile, o.Page, o.Position)
}

func Apply(ctx context.Context, kb Keyboard, cfg *layout.Config, l *ledger.Ledger, full bool, running func(name string) bool, save func() error) (Report, error) {
	return ApplyOn(ctx, kb, cfg, l, full, running, save, NoProfile)
}

func ApplyOn(ctx context.Context, kb Keyboard, cfg *layout.Config, l *ledger.Ledger, full bool, running func(name string) bool, save func() error, active int) (rep Report, err error) {
	rep.On, rep.Chosen = NoProfile, NoProfile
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
	defer func() { rep.On, rep.Chosen = s.active, s.chosen }()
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
	if hasStored(cfg, l) {
		ReportProgress(ctx, Progress{Stage: StageStored})
	}
	for _, p := range lit(cfg) {
		if err := stopped(ctx); err != nil {
			return rep, err
		}
		written, err := storeLighting(s, l, p, save)
		if err != nil {
			return rep, err
		}
		if written {
			rep.Lighting = append(rep.Lighting, p.Number)
		}
	}
	if err := freeLighting(ctx, s, cfg, l, &rep); err != nil {
		return rep, err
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
		if s.active != noProfile {
			s.follow()
		}
		return rep, nil
	}
	return rep, s.switchTo(finalProfile(cfg, running))
}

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
	gone := freed(cfg, l.Named())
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

func writeStored(s *session, t *proto.Table11, before func() error) error {
	p := t.Profile()
	if err := s.switchBare(p); err != nil {
		return profileErr(p, fmt.Errorf("stored lighting: %w", err))
	}
	if err := before(); err != nil {
		return err
	}
	if err := s.kb.WriteLightsTable(t); err != nil {
		return profileErr(p, fmt.Errorf("stored lighting: %w", err))
	}
	return nil
}

func storeLighting(s *session, l *ledger.Ledger, p layout.Profile, save func() error) (bool, error) {
	t, err := readStored(s, p.Number)
	if err != nil {
		return false, err
	}
	note := func() error { return noteLit(l, p.Number, save) }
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
		if colors != have {
			return false, note()
		}
		return false, nil
	}
	t.SetColors(colors)
	if err := t.SetBrightness(brightness); err != nil {
		return false, profileErr(p.Number, err)
	}
	if err := writeStored(s, t, note); err != nil {
		return false, err
	}
	return true, nil
}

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

func CheckPictures(cfg *layout.Config) (int, error) {
	_, n, err := renderJobs(cfg)
	return n, err
}

func renderJobs(cfg *layout.Config) (map[byte][]job, int, error) {
	jobs := map[byte][]job{}
	hashes := map[string]bool{}
	for _, p := range cfg.Profiles {
		for _, b := range p.Buttons {
			data, err := render(b)
			if err != nil {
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

func render(b layout.Button) ([]byte, error) {
	img, err := RenderButton(b)
	if err != nil {
		return nil, err
	}
	return picture.Encode(img)
}

func renderButton(b layout.Button, times int, render func(picture.Style) (*image.NRGBA, error)) (*image.NRGBA, error) {
	if b.Picture != "" {
		src, err := loadPNG(b.Picture)
		if err != nil {
			return nil, err
		}
		img := picture.CropInto(src, picture.W*times, picture.H*times, b.Crop)
		if b.PictureText {
			ink, err := render(b.Style(nil))
			if err != nil {
				return nil, err
			}
			draw.Draw(img, img.Bounds(), ink, image.Point{}, draw.Over)
		}
		return img, nil
	}
	var sym image.Image
	if b.Symbol != "" {
		s, err := loadPNG(b.Symbol)
		if err != nil {
			return nil, err
		}
		sym = s
	}
	return render(b.Style(sym))
}

func loadPNG(path string) (image.Image, error) {
	img, err := picture.LoadPNG(path)
	if picture.IsOpenError(err) {
		return nil, err
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	return img, nil
}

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

func indexes(o ledger.Owner) (i29, i25 int, err error) {
	if i29, err = proto.Entry29Index(o.Page, o.Position); err != nil {
		return 0, 0, err
	}
	if i25, err = proto.TypeIndex(o.Page, o.Position); err != nil {
		return 0, 0, err
	}
	return i29, i25, nil
}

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

func showsSlot(e proto.Entry29, n byte) bool {
	want := proto.AppEntry(n, "")
	return e.Mod == want.Mod && e.Key == want.Key && e.Kind == want.Kind && e.Slot == want.Slot
}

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
		if err := readAfterEvent(s.kb, p); err != nil {
			return tables{}, profileErr(p, err)
		}
	}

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
			if stop = stopped(ctx); err == nil && stop != nil {
				l.ForgetSlot(slot)
				break
			}
			if err == nil {
				count.picture()
				if err = s.kb.Upload(slot, j.data); err != nil {
					err = fmt.Errorf("%s, slot %d: %w", where(j.o), slot, err)
				}
			}
			if err != nil {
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

func writeTypes(kb Keyboard, t25 *proto.Table25) error {
	if err := kb.WriteTypes(t25); err != nil {
		return err
	}
	if err := kb.WaitRedraw(redrawTimeout); err != nil {
		return fmt.Errorf("the type table was written but the keyboard did not redraw: %w", err)
	}
	return nil
}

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

func restore(kb Keyboard, l *ledger.Ledger, t29 *proto.Table29, t25 *proto.Table25, owners []ledger.Owner, rep *Report) error {
	if len(owners) == 0 {
		return nil
	}
	for _, o := range owners {
		i29, i25, err := indexes(o)
		if err != nil {
			return fmt.Errorf("%s: %w", where(o), err)
		}
		orig, _ := l.Original(o)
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
