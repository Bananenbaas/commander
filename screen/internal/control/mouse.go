// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/battery"
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/folder"
	"github.com/Bananenbaas/commander/screen/internal/g703"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/mouse"

	"github.com/Bananenbaas/commander/screen/internal/panics"
)

func mouseRefusals(n module.DeviceName) map[string]string {
	return map[string]string{
		"notFound":         n.Bare() + " not connected. Turn it on, or plug in its receiver.",
		"ghub":             "G HUB is controlling " + n.InSentence() + ". Close G HUB to use " + n.InSentence() + " in Commander.",
		"changed":          n.AtStart() + " was changed outside Commander since you opened this page. You now see its current settings.",
		"unreadable":       "Could not read the profile stored on " + n.InSentence() + ". Restore the default settings to use " + n.InSentence() + " in Commander.",
		"fixed":            "Could not save. Left click and Right click can't be changed.",
		"value":            "Could not save. " + n.AtStart() + " can't store this setting.",
		"readBack":         "Could not save. " + n.AtStart() + " didn't accept the changes. Nothing has been changed.",
		"noDefaults":       "Commander saves the default settings right before its first change to " + n.InSentence() + ".",
		"defaultsNotSaved": "Could not save. Commander can't store " + n.Possessive() + " default settings. Nothing has been changed.",
		"notLoaded":        "The changes are saved on " + n.InSentence() + ", but " + n.InSentence() + " isn't using them.",
		"firmware":         "Could not save. " + module.RefusalReason(n, device.Refusal{Kind: device.Firmware}),
		"failed":           "Could not save. The reason is in the log.",
	}
}

func restoreRefusals(n module.DeviceName) map[string]string {
	return map[string]string{
		"readBack":           "Could not restore the default settings. " + n.AtStart() + " didn't accept the changes.",
		"defaultsUnreadable": "Could not restore the default settings. Commander can't read " + n.Possessive() + " saved default settings.",
		"notLoaded":          "The default settings are saved on " + n.InSentence() + ", but " + n.InSentence() + " isn't using them.",
		"firmware":           "Could not restore the default settings. " + module.RefusalReason(n, device.Refusal{Kind: device.Firmware}),
		"failed":             "Could not restore the default settings. The reason is in the log.",
	}
}

func refusalCode(err error) string {
	switch {
	case errors.Is(err, mouse.ErrNotLoaded):
		return "notLoaded"
	case errors.Is(err, mouse.ErrNotFound):
		return "notFound"
	case errors.Is(err, mouse.ErrGHub):
		return "ghub"
	case errors.Is(err, mouse.ErrChanged):
		return "changed"
	case errors.Is(err, mouse.ErrUnreadable):
		return "unreadable"
	case errors.Is(err, g703.ErrFixed):
		return "fixed"
	case errors.Is(err, g703.ErrBinding), errors.Is(err, g703.ErrLED), errors.Is(err, g703.ErrIdle), errors.Is(err, mouse.ErrNotOffered), errors.Is(err, errValue):
		return "value"
	case errors.Is(err, mouse.ErrReadBack):
		return "readBack"
	case errors.Is(err, mouse.ErrNoDefaults):
		return "noDefaults"
	case errors.Is(err, mouse.ErrDefaultsNotSaved):
		return "defaultsNotSaved"
	case errors.Is(err, mouse.ErrDefaultsUnreadable):
		return "defaultsUnreadable"
	}
	return "failed"
}

func saveRefusalCode(err error) string {
	code := refusalCode(err)
	var he *hidpp.Error
	if code == "failed" && errors.As(err, &he) {
		return "readBack"
	}
	return code
}

var errValue = errors.New("a value the mouse cannot hold")

func mouseDevice(call string, args json.RawMessage) error {
	if noArgs(args) {
		return nil
	}
	var a struct {
		Device *string `json:"device"`
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return fmt.Errorf("%s: bad arguments: %w", call, err)
	}
	if a.Device != nil && *a.Device != mouse.ID {
		return fmt.Errorf("%s: unknown device %q", call, *a.Device)
	}
	return nil
}

var (
	mouseButtonNames = map[uint16]string{
		g703.MouseLeft:    "left",
		g703.MouseRight:   "right",
		g703.MouseMiddle:  "middle",
		g703.MouseBack:    "back",
		g703.MouseForward: "forward",
	}
	dpiNames = map[byte]string{
		g703.DPINext:     "next",
		g703.DPIPrevious: "previous",
		g703.DPICycle:    "cycle",
	}
)

type mouseOut struct {
	Device   string      `json:"device"`
	Found    bool        `json:"found"`
	Name     string      `json:"name"`
	InCharge string      `json:"inCharge"`
	Readable bool        `json:"readable"`
	Profile  *profileOut `json:"profile"`
	Defaults struct {
		Exists bool   `json:"exists"`
		Taken  string `json:"taken"`
	} `json:"defaults"`
	Battery     *int           `json:"battery"`
	DPIChoices  map[string]any `json:"dpiChoices"`
	Rates       []int          `json:"rates"`
	BatteryText string         `json:"batteryText"`
}

type profileOut struct {
	Sector      int              `json:"sector"`
	Base        string           `json:"base"`
	ReportRate  int              `json:"reportRate"`
	DPI         []int            `json:"dpi"`
	DefaultStep int              `json:"defaultStep"`
	Buttons     []map[string]any `json:"buttons"`
	Lighting    []zoneOut        `json:"lighting"`
	Still       *stillOut        `json:"still"`
	Idle        *idleTimes       `json:"idle"`
}

func bindingOut(i int, b g703.Binding) map[string]any {
	out := map[string]any{"kind": "other"}
	switch b.Kind {
	case g703.KindMouse:
		out = map[string]any{"kind": "mouse", "button": mouseButtonNames[b.Button]}
	case g703.KindKey:
		if name := action.KeyName(action.Key(b.Usage)); name != "" {
			out = map[string]any{
				"kind": "key", "key": name,
				"ctrl": b.Mods&g703.ModCtrl != 0, "shift": b.Mods&g703.ModShift != 0,
				"alt": b.Mods&g703.ModAlt != 0, "win": b.Mods&g703.ModWin != 0,
			}
		}
	case g703.KindDPI:
		out = map[string]any{"kind": "dpi", "dpi": dpiNames[b.DPI]}
	case g703.KindNone:
		out = map[string]any{"kind": "none"}
	}
	if i == g703.ButtonLeft || i == g703.ButtonRight {
		out["fixed"] = true
	}
	return out
}

func hertz(ms byte) int {
	if ms == 0 {
		return 0
	}
	return 1000 / int(ms)
}

func millis(hz int) (byte, bool) {
	if hz <= 0 || hz > 1000 {
		return 0, false
	}
	ms := (1000 + hz/2) / hz
	if ms < 1 || ms > 255 || 1000/ms != hz {
		return 0, false
	}
	return byte(ms), true
}

func mouseInfo(r mouse.Reading) mouseOut {
	out := mouseOut{Device: mouse.ID, Found: r.Found}
	out.Defaults.Exists = r.Defaults
	if r.Defaults && !r.Info.Taken.IsZero() {
		out.Defaults.Taken = r.Info.Taken.Local().Format(takenLayout)
	}
	if !r.Found {
		return out
	}
	out.Name = r.Name
	out.InCharge = "mouse"
	if r.GHub {
		out.InCharge = "ghub"
	}
	out.Readable = r.Readable && r.Profile != nil
	if r.Battery >= 0 {
		b := r.Battery
		out.Battery = &b
		out.BatteryText = battery.LevelText(battery.Level{Percent: b})
	}
	if r.DPI.Known() {
		if r.DPI.Values != nil {
			vs := make([]int, len(r.DPI.Values))
			for i, v := range r.DPI.Values {
				vs[i] = int(v)
			}
			out.DPIChoices = map[string]any{"values": vs}
		} else {
			out.DPIChoices = map[string]any{"min": int(r.DPI.Min), "max": int(r.DPI.Max), "step": int(r.DPI.Step)}
		}
	}
	for _, ms := range r.Rates {
		out.Rates = append(out.Rates, hertz(ms))
	}
	if !out.Readable {
		return out
	}
	p := r.Profile
	po := &profileOut{
		Sector:      int(r.Sector),
		Base:        hex.EncodeToString(r.Base),
		ReportRate:  hertz(p.RateMillis()),
		DPI:         []int{},
		DefaultStep: p.DefaultStep(),
	}
	for _, v := range p.DPI() {
		if v == 0 {
			break
		}
		po.DPI = append(po.DPI, int(v))
	}
	for i := range g703.Buttons {
		po.Buttons = append(po.Buttons, bindingOut(i, p.Button(i)))
	}
	po.Lighting = lightingOut(p)
	po.Still = stillLightingOut(p)
	po.Idle = idleOut(p)
	out.Profile = po
	return out
}

type buttonIn struct {
	Kind   string `json:"kind"`
	Button string `json:"button"`
	Key    string `json:"key"`
	Ctrl   bool   `json:"ctrl"`
	Shift  bool   `json:"shift"`
	Alt    bool   `json:"alt"`
	Win    bool   `json:"win"`
	DPI    string `json:"dpi"`
}

type profileIn struct {
	Sector      int        `json:"sector"`
	Base        string     `json:"base"`
	ReportRate  int        `json:"reportRate"`
	DPI         []int      `json:"dpi"`
	DefaultStep int        `json:"defaultStep"`
	Buttons     []buttonIn `json:"buttons"`
	Lighting    []zoneIn   `json:"lighting"`
	Still       *stillIn   `json:"still"`
	Idle        *idleTimes `json:"idle"`
}

func nameOf[K comparable](names map[K]string, name string) (K, bool) {
	for k, v := range names {
		if v == name {
			return k, true
		}
	}
	var zero K
	return zero, false
}

func (b buttonIn) binding(other g703.Binding) (g703.Binding, error) {
	switch b.Kind {
	case "mouse":
		if m, ok := nameOf(mouseButtonNames, b.Button); ok {
			return g703.Binding{Kind: g703.KindMouse, Button: m}, nil
		}
	case "key":
		k, err := action.ParseKey(b.Key)
		if err != nil || k == 0 || k >= 0x100 || (k >= action.LCtrl && k <= action.RWin) {
			return g703.Binding{}, fmt.Errorf("%w: a key the mouse cannot store", errValue)
		}
		var mods byte
		for _, m := range []struct {
			on  bool
			bit byte
		}{{b.Ctrl, g703.ModCtrl}, {b.Shift, g703.ModShift}, {b.Alt, g703.ModAlt}, {b.Win, g703.ModWin}} {
			if m.on {
				mods |= m.bit
			}
		}
		return g703.Binding{Kind: g703.KindKey, Mods: mods, Usage: byte(k)}, nil
	case "dpi":
		if f, ok := nameOf(dpiNames, b.DPI); ok {
			return g703.Binding{Kind: g703.KindDPI, DPI: f}, nil
		}
	case "none":
		return g703.Binding{Kind: g703.KindNone}, nil
	case "other":
		if other.Kind == g703.KindOther {
			return other, nil
		}
		return g703.Binding{}, fmt.Errorf("%w: kept a function the button does not have", errValue)
	}
	return g703.Binding{}, fmt.Errorf("%w: a binding of kind %q", errValue, b.Kind)
}

func (p profileIn) edit(base []byte) (mouse.Edit, error) {
	e := mouse.Edit{Base: base, DefaultStep: p.DefaultStep}
	if p.Sector <= 0 || p.Sector > 0xffff {
		return e, fmt.Errorf("%w: sector %d", errValue, p.Sector)
	}
	e.Sector = uint16(p.Sector)
	ms, ok := millis(p.ReportRate)
	if !ok {
		return e, fmt.Errorf("%w: a report rate of %d Hz", errValue, p.ReportRate)
	}
	e.RateMillis = ms
	if len(p.DPI) == 0 || len(p.DPI) > g703.DPISteps {
		return e, fmt.Errorf("%w: %d DPI steps", errValue, len(p.DPI))
	}
	for i, v := range p.DPI {
		if v <= 0 || v > 0xffff {
			return e, fmt.Errorf("%w: %d DPI", errValue, v)
		}
		e.DPI[i] = uint16(v)
	}
	if len(p.Buttons) != g703.Buttons {
		return e, fmt.Errorf("%w: %d buttons", errValue, len(p.Buttons))
	}
	var held [g703.Buttons]g703.Binding
	prof, err := g703.Parse(base)
	if err == nil {
		for i := range held {
			held[i] = prof.Button(i)
		}
	}
	for i, b := range p.Buttons {
		bind, err := b.binding(held[i])
		if err != nil {
			return e, fmt.Errorf("button %d: %w", i, err)
		}
		e.Buttons[i] = bind
	}
	lights, err := lighting(p.Lighting, prof)
	if err != nil {
		return e, err
	}
	e.Lighting = lights
	still, err := stillLighting(p.Still, prof)
	if err != nil {
		return e, err
	}
	e.Still = still
	times, err := idle(p.Idle)
	if err != nil {
		return e, err
	}
	e.Idle = times
	return e, nil
}

type mouseHere struct {
	owner    *mouse.Owner
	switches int
}

func (s *Service) mouseHere() mouseHere {
	s.mu.Lock()
	n := s.mouseSwitches
	s.mu.Unlock()
	return mouseHere{s.mouseOwner(), n}
}

func (s *Service) noteMouse(at mouseHere, found bool) (taken bool) {
	if at.owner != s.mouseOwner() {
		return false
	}
	refusal, undecided := device.Refusal{}, false
	if at.owner != nil {
		refusal, undecided = at.owner.Refusal(), at.owner.Undecided()
	}
	s.mu.Lock()
	if at.switches != s.mouseSwitches {
		s.mu.Unlock()
		return false
	}
	before := mouseKnown{s.mouseConnected, s.mouseSeen, s.mouseRefusal}
	s.mouseChecked = at.owner
	s.mouseConnected, s.mouseRefusal = found, refusal
	if found || refusal.Kind != device.NotRefused {
		s.mouseSeen = true
	}
	after := mouseKnown{s.mouseConnected, s.mouseSeen, s.mouseRefusal}
	s.mu.Unlock()
	if !reflect.DeepEqual(s.mouseEntry(before), s.mouseEntry(after)) {
		s.queueState()
	}
	if undecided {
		s.checkMouseAgain()
	}
	return true
}

type mouseKnown struct {
	connected, seen bool
	refusal         device.Refusal
}

func (s *Service) mouseNow() mouseKnown {
	s.mu.Lock()
	defer s.mu.Unlock()
	return mouseKnown{s.mouseConnected, s.mouseSeen, s.mouseRefusal}
}

func (s *Service) mouseEntry(is mouseKnown) deviceInfo {
	known := is.connected || is.seen || s.d.IsFolder(folder.Path(s.d.Dir, folder.G703.Dir()))
	n := s.deviceNaming(mouse.ID, mouseProduct)
	e := deviceInfo{ID: mouse.ID, Name: n.Name, Renamed: n.Given, Known: known, Connected: is.connected}
	if s.d.Modules != nil && s.d.Modules.Known(mouse.ID) {
		e.Status, e.Tone = "not connected", "warm"
		if e.Connected {
			e.Status, e.Tone = "connected", "ok"
		}
	}
	e.refuse(n, is.refusal)
	return e
}

func (s *Service) checkMouse() {
	at := s.mouseHere()
	if at.owner == nil {
		return
	}
	s.mu.Lock()
	if s.mouseChecking || s.closed {
		s.mu.Unlock()
		return
	}
	s.mouseChecking = true
	s.mu.Unlock()
	go func() {
		defer panics.Log()
		found := at.owner.Check()
		s.mu.Lock()
		s.mouseChecking = false
		s.mu.Unlock()
		if !s.noteMouse(at, found) {
			s.checkMouse()
		}
	}()
}

func (s *Service) mouseInfo(r mouse.Reading) mouseOut {
	out := mouseInfo(r)
	if !out.Found || out.Battery != nil || s.d.BatteryLevel == nil {
		return out
	}
	if l := s.d.BatteryLevel(mouse.ID); l.Known() && l.Charging {
		out.BatteryText = battery.LevelText(l)
	}
	return out
}

func (s *Service) readMouse(at mouseHere) *mouseOut {
	r, err := at.owner.Read()
	if err != nil {
		s.logf("mouse: %v", err)
		return nil
	}
	s.noteMouse(at, r.Found)
	out := s.mouseInfo(r)
	return &out
}

func (s *Service) after(at mouseHere, r mouse.Reading) *mouseOut {
	if !r.Found {
		return s.readMouse(at)
	}
	s.noteMouse(at, true)
	out := s.mouseInfo(r)
	return &out
}

func (s *Service) mouseCall(args json.RawMessage) (any, error) {
	if err := mouseDevice("mouse", args); err != nil {
		return nil, err
	}
	at := s.mouseHere()
	mo := at.owner
	if mo == nil {
		return notAvailable(), nil
	}
	r, err := mo.Read()
	if err != nil {
		return nil, fmt.Errorf("mouse: %w", err)
	}
	s.noteMouse(at, r.Found)
	return s.mouseInfo(r), nil
}

func (s *Service) refusal(call string, err error, texts func(module.DeviceName) map[string]string, m *mouseOut) map[string]any {
	return s.refusalOf(call, refusalCode(err), texts, m)
}

func (s *Service) refusalOf(call, code string, texts func(module.DeviceName) map[string]string, m *mouseOut) map[string]any {
	n := s.deviceNaming(mouse.ID, mouseProduct)
	text := mouseRefusals(n)[code]
	if texts != nil {
		if t, ok := texts(n)[code]; ok {
			text = t
		}
	}
	s.logf("%s refused (%s)", call, code)
	return map[string]any{"ok": false, "refused": code, "error": text, "mouse": m}
}

func (s *Service) saveMouse(args json.RawMessage) (any, error) {
	if err := mouseDevice("saveMouse", args); err != nil {
		return nil, err
	}
	at := s.mouseHere()
	mo := at.owner
	if mo == nil {
		return notAvailable(), nil
	}
	var a struct {
		Profile *profileIn `json:"profile"`
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, fmt.Errorf("saveMouse: bad arguments: %w", err)
	}
	if a.Profile == nil {
		return nil, errors.New("saveMouse: no profile")
	}
	base, err := hex.DecodeString(a.Profile.Base)
	if err != nil {
		return nil, fmt.Errorf("saveMouse: bad base: %w", err)
	}
	s.logf("saveMouse asked in the window")
	e, err := a.Profile.edit(base)
	if err != nil {
		return s.refusal("saveMouse", err, nil, s.readMouse(at)), nil
	}
	out, err := mo.Save(e)
	if err != nil {
		return s.refusalOf("saveMouse", refusedCode(mo, saveRefusalCode(err)), nil, s.after(at, out.Reading)), nil
	}
	return map[string]any{"ok": true, "written": out.Written, "defaultsSaved": out.DefaultsSaved, "mouse": s.after(at, out.Reading)}, nil
}

func (s *Service) restoreMouseDefaults(args json.RawMessage) (any, error) {
	if err := mouseDevice("restoreMouseDefaults", args); err != nil {
		return nil, err
	}
	at := s.mouseHere()
	mo := at.owner
	if mo == nil {
		return notAvailable(), nil
	}
	s.logf("restoreMouseDefaults asked in the window")
	res, err := mo.RestoreDefaults()
	if err != nil {
		return s.refusalOf("restoreMouseDefaults", refusedCode(mo, refusalCode(err)), restoreRefusals, s.after(at, res.Reading)), nil
	}
	written := make([]int, 0, len(res.Written))
	for _, n := range res.Written {
		written = append(written, int(n))
	}
	return map[string]any{"ok": true, "written": written, "directoryDiffers": res.DirectoryDiffers, "mouse": s.after(at, res.Reading)}, nil
}
