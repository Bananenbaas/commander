// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/apply"
	"github.com/Bananenbaas/commander/screen/internal/displaypad"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/picture"
	"github.com/Bananenbaas/commander/screen/internal/store"
)

const pictureSlots = 15

type stepJSON struct {
	Keys   []string `json:"keys"`
	WaitMs *int64   `json:"waitMs"`
	Run    *string  `json:"run"`
	Args   []string `json:"args"`
	Open   *string  `json:"open"`
	Plugin *string  `json:"plugin"`
	Action string   `json:"action"`
	Game   *string  `json:"game"`
}

func (s stepJSON) MarshalJSON() ([]byte, error) {
	switch {
	case s.Keys != nil:
		return json.Marshal(map[string]any{"keys": s.Keys})
	case s.WaitMs != nil:
		return json.Marshal(map[string]any{"waitMs": *s.WaitMs})
	case s.Run != nil:
		args := s.Args
		if args == nil {
			args = []string{}
		}
		return json.Marshal(map[string]any{"run": *s.Run, "args": args})
	case s.Open != nil:
		return json.Marshal(map[string]any{"open": *s.Open})
	case s.Plugin != nil:
		return json.Marshal(map[string]any{"plugin": *s.Plugin, "action": s.Action})
	case s.Game != nil:
		return json.Marshal(map[string]any{"game": *s.Game})
	}
	return []byte("{}"), nil
}

type buttonJSON struct {
	Frame       *bool      `json:"frame"`
	HideTitle   bool       `json:"hideTitle"`
	SymbolSize  *int       `json:"symbolSize"`
	TitleColor  *string    `json:"titleColor"`
	TitleOnKey  bool       `json:"titleOnKey"`
	Page        int        `json:"page"`
	Position    int        `json:"position"`
	Title       string     `json:"title"`
	TitleX      *float64   `json:"titleX"`
	TitleY      *float64   `json:"titleY"`
	TitleSize   string     `json:"titleSize"`
	Font        string     `json:"font"`
	Label       string     `json:"label"`
	Color       string     `json:"color"`
	Symbol      string     `json:"symbol"`
	Picture     string     `json:"picture"`
	PictureText bool       `json:"pictureText,omitempty"`
	PictureZoom *float64   `json:"pictureZoom"`
	PictureX    *float64   `json:"pictureX"`
	PictureY    *float64   `json:"pictureY"`
	Steps       []stepJSON `json:"steps"`
	Hold        bool       `json:"hold"`
	ConfirmMs   int64      `json:"confirmMs"`
	State       string     `json:"state"`
	Plugin      string     `json:"plugin"`
	PluginValue string     `json:"pluginValue"`
	PluginText  string     `json:"pluginText"`

	ConfirmOff *confirmOffJSON `json:"confirmOff,omitempty"`
}

func toStep(s stepJSON) (string, error) {
	var st action.Step
	set := 0
	if s.Keys != nil {
		set++
		keys := make([]action.Key, 0, len(s.Keys))
		for _, n := range s.Keys {
			k, err := action.ParseKey(n)
			if err != nil {
				return "", err
			}
			keys = append(keys, k)
		}
		st = action.Chord{Keys: keys}
	}
	if s.WaitMs != nil {
		set++
		st = action.Wait{D: time.Duration(*s.WaitMs) * time.Millisecond}
	}
	if s.Run != nil {
		set++
		st = action.Run{Program: *s.Run, Args: s.Args}
	}
	if s.Open != nil {
		set++
		st = action.Open{Target: *s.Open}
	}
	if s.Plugin != nil {
		set++
		st = action.Plugin{Plugin: *s.Plugin, Action: s.Action}
	}
	if s.Game != nil {
		set++
		st = action.SwitchGame{Name: *s.Game}
	}
	if set != 1 {
		return "", errors.New("a step is either keys, a wait, a program, something to open, a plugin action or a game profile")
	}
	return action.FormatStep(st)
}

func textToFile(b buttonJSON) *string {
	if b.Plugin == "" && b.PluginText == "" {
		return nil
	}
	return &b.PluginText
}

func textFromFile(fb layout.FileButton) string {
	if fb.PluginText != nil {
		return *fb.PluginText
	}
	if fb.Plugin == "" {
		return ""
	}
	return layout.ValueMark
}

func toFile(b buttonJSON) (layout.FileButton, error) {
	fb := layout.FileButton{
		Page: b.Page, Position: b.Position, Title: b.Title,
		TitleX: b.TitleX, TitleY: b.TitleY, TitleOnKey: b.TitleOnKey, TitleSize: b.TitleSize, Font: b.Font, Label: b.Label,
		Frame: b.Frame, HideTitle: b.HideTitle, SymbolSize: b.SymbolSize, TitleColor: b.TitleColor,
		Color: b.Color, Symbol: b.Symbol, Picture: b.Picture, State: b.State,
		PictureText: b.PictureText, PictureZoom: b.PictureZoom, PictureX: b.PictureX, PictureY: b.PictureY,
		Plugin: b.Plugin, PluginValue: b.PluginValue, PluginText: textToFile(b),
	}

	fb = fb.ForSave()
	for i, s := range b.Steps {
		text, err := toStep(s)
		if err != nil {
			return fb, &layout.FieldError{Field: "action", Step: i, Err: err}
		}
		fb.Action = append(fb.Action, text)
	}
	if b.Hold {
		fb.Mode = "hold"
	}
	if b.ConfirmMs > 0 {
		fb.Confirm = fmt.Sprintf("hold %dms", b.ConfirmMs)
	}
	fb.ConfirmOff = confirmOffOf(b, fb.Action)
	return fb, nil
}

func fromFile(fb layout.FileButton) (buttonJSON, error) {
	fb = fb.ForSave()
	b := buttonJSON{
		Frame: new(fb.Frame == nil || *fb.Frame), HideTitle: fb.HideTitle, SymbolSize: fb.SymbolSize, TitleColor: new("#FFFFFF"),
		Page: fb.Page, Position: fb.Position, Title: fb.Title,
		TitleX: fb.TitleX, TitleY: fb.TitleY, TitleOnKey: fb.TitleOnKey, TitleSize: fb.TitleSize, Font: fb.Font, Label: fb.Label,
		Color: strings.ToUpper(fb.Color), Symbol: fb.Symbol, Picture: fb.Picture,
		PictureText: fb.PictureText, PictureZoom: fb.PictureZoom, PictureX: fb.PictureX, PictureY: fb.PictureY,
		Steps: []stepJSON{}, Hold: fb.Mode == "hold", State: fb.State,
		Plugin: fb.Plugin, PluginValue: fb.PluginValue, PluginText: textFromFile(fb),
	}
	if fb.TitleColor != nil {
		b.TitleColor = new(strings.ToUpper(*fb.TitleColor))
	}
	for i, text := range fb.Action {
		st, err := action.ParseStep(text)
		if err != nil {
			return b, &layout.FieldError{Field: "action", Step: i, Err: fmt.Errorf("action %q: %w", text, err)}
		}
		switch v := st.(type) {
		case action.Chord:
			keys := make([]string, 0, len(v.Keys))
			for _, k := range v.Keys {
				keys = append(keys, action.KeyName(k))
			}
			b.Steps = append(b.Steps, stepJSON{Keys: keys})
		case action.Wait:
			ms := v.D.Milliseconds()
			b.Steps = append(b.Steps, stepJSON{WaitMs: &ms})
		case action.Run:
			p := v.Program
			b.Steps = append(b.Steps, stepJSON{Run: &p, Args: append([]string{}, v.Args...)})
		case action.Open:
			t := v.Target
			b.Steps = append(b.Steps, stepJSON{Open: &t})
		case action.Plugin:
			p := v.Plugin
			b.Steps = append(b.Steps, stepJSON{Plugin: &p, Action: v.Action})
		case action.SwitchGame:
			n := v.Name
			b.Steps = append(b.Steps, stepJSON{Game: &n})
		default:
			return b, &layout.FieldError{Field: "action", Step: i, Err: fmt.Errorf("unknown step %q", text)}
		}
	}
	if fb.Confirm != "" {
		rest, ok := strings.CutPrefix(fb.Confirm, "hold ")
		d, err := time.ParseDuration(rest)
		if !ok || err != nil {
			return b, &layout.FieldError{Field: "confirm", Step: -1, Err: fmt.Errorf("confirm must be \"hold <duration>\", got %q", fb.Confirm)}
		}
		b.ConfirmMs = d.Milliseconds()
	}
	b.ConfirmOff = confirmOffFrom(fb)
	return b, nil
}

func kb7Slot(device string, profile int) (byte, error) {
	if device != "kb7" {
		return 0, errors.New("unknown device")
	}
	if profile < 0 || profile > 4 {
		return 0, fmt.Errorf("unknown profile %d", profile)
	}
	return byte(profile), nil
}

func layoutOf(dir string, slot byte) (string, *layout.File, error) {
	rel, data, err := store.LayoutFile(dir, slot)
	if err != nil {
		return "", nil, err
	}
	f, err := layout.DecodeFile(data)
	if err != nil {
		return "", nil, err
	}
	return rel, f, nil
}

type deviceProfileOut struct {
	Device       string       `json:"device"`
	Profile      int          `json:"profile"`
	File         string       `json:"file"`
	Name         string       `json:"name"`
	Version      string       `json:"version"`
	Buttons      []buttonJSON `json:"buttons"`
	States       []string     `json:"states"`
	PicturesUsed int          `json:"picturesUsed"`
	PictureSlots int          `json:"pictureSlots"`
}

func (s *Service) deviceProfile(args json.RawMessage) (any, error) {
	var a struct {
		Device  string `json:"device"`
		Profile int    `json:"profile"`
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, fmt.Errorf("deviceProfile: bad arguments: %w", err)
	}
	slot, err := kb7Slot(a.Device, a.Profile)
	if err != nil {
		return nil, fmt.Errorf("deviceProfile: %w", err)
	}
	rel, f, err := layoutOf(s.d.Dir, slot)
	if err != nil {
		return nil, fmt.Errorf("deviceProfile: %w", err)
	}
	out := deviceProfileOut{
		Device: "kb7", Profile: int(slot), File: rel, Version: store.ButtonsVersion(rel, f),
		Buttons: []buttonJSON{}, States: []string{}, PictureSlots: pictureSlots,
	}
	for _, fb := range f.Buttons {
		b, err := fromFile(fb)
		if err != nil {
			return nil, fmt.Errorf("deviceProfile: page %d position %d: %w", fb.Page, fb.Position, err)
		}
		out.Buttons = append(out.Buttons, b)
	}
	if cfg, err := s.load(); err == nil {
		out.Name = profileNameOf(cfg, slot)
		for _, p := range cfg.Profiles {
			if p.Number != slot {
				continue
			}
			if p.Light != nil {
				for _, d := range p.Light.States() {
					out.States = append(out.States, d.Name)
				}
			}
		}
		if n, err := apply.CheckPictures(cfg); err == nil {
			out.PicturesUsed = n
		}
	}
	return out, nil
}

type buttonErrorOut struct {
	Page     int    `json:"page"`
	Position int    `json:"position"`
	Field    string `json:"field"`
	Step     int    `json:"step"`
	Message  string `json:"message"`
}

func (s *Service) saveDeviceProfile(args json.RawMessage) (any, error) {
	var a struct {
		Device  string       `json:"device"`
		Profile int          `json:"profile"`
		Version string       `json:"version"`
		Buttons []buttonJSON `json:"buttons"`
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, fmt.Errorf("saveDeviceProfile: bad arguments: %w", err)
	}
	slot, err := kb7Slot(a.Device, a.Profile)
	if err != nil {
		return nil, fmt.Errorf("saveDeviceProfile: %w", err)
	}
	files := make([]layout.FileButton, 0, len(a.Buttons))
	var bad []buttonErrorOut
	for _, b := range a.Buttons {
		fb, err := toFile(b)
		var fe *layout.FieldError
		if errors.As(err, &fe) {
			bad = append(bad, errorAt(b.Page, b.Position, fe))
			continue
		}
		files = append(files, fb)
	}
	if len(bad) > 0 {
		return map[string]any{"ok": false, "errors": bad}, nil
	}

	res, err := saveButtons(s.d.Dir, slot, a.Version, files)
	return s.saveAnswer("saveDeviceProfile", "This profile was changed outside Commander since you opened it.", res, err,
		func(err error) map[string]any {
			var be *store.ButtonError
			if errors.As(err, &be) {
				return map[string]any{"ok": false, "errors": []buttonErrorOut{errorAt(be.Page, be.Position, be.Err)}}
			}
			return nil
		}), nil
}

func (s *Service) saveAnswer(call, changed string, res store.Result, err error, refused func(error) map[string]any) map[string]any {
	if err != nil && res.Written {
		s.changed(store.Reload)
	}
	if errors.Is(err, store.ErrChanged) {
		return map[string]any{"ok": false, "changed": true, "error": changed}
	}
	if err != nil {
		if out := refused(err); out != nil {
			return out
		}
		s.logf("control: %s: %v", call, err)
		return map[string]any{"ok": false, "error": s.storeErrorText(err)}
	}
	s.changed(res.Change)
	backups := res.Backups
	if backups == nil {
		backups = []string{}
	}
	return map[string]any{"ok": true, "version": res.Version, "change": res.Change.String(), "backups": backups, "migrated": res.Migrated}
}

func (s *Service) renderButton(args json.RawMessage) (any, error) {
	var a struct {
		Button buttonJSON `json:"button"`
		Device string     `json:"device"`
		Large  bool       `json:"large"`
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, fmt.Errorf("renderButton: bad arguments: %w", err)
	}
	onPad := a.Device == devicePad
	if onPad {
		a.Button.Page = 1
	}
	fb, err := toFile(a.Button)
	if err != nil {
		return nil, fmt.Errorf("renderButton: %w", err)
	}
	b, err := layout.PreviewButton(s.d.Dir, fb)
	if err != nil {
		var gone *layout.MissingFile
		var fe *layout.FieldError
		if errors.As(err, &gone) {
			err = s.unreadable(gone.What, gone.Rel, err)
		} else if errors.As(err, &fe) {
			err = fmt.Errorf("%s: %w", fe.Field, err)
		}
		return nil, fmt.Errorf("renderButton: %w", err)
	}
	cut := false
	ownPicture := b.Picture
	if onPad && s.d.Plugins != nil {
		cut = a.Large && s.d.Plugins.Cuts(b)
		b = s.d.Plugins.Fill(b)
	}
	if a.Large {
		cut = cutToFit(&b, onPad) || cut
	}
	field, wide, high := "symbol", picture.W, picture.H
	if b.Picture != "" {
		field = "picture"
	}
	if onPad {
		wide, high = displaypad.Inner, displaypad.Inner
	}
	out, err := s.drawButton(b, onPad, a.Large)
	if errors.Is(err, picture.ErrBadFont) {
		return nil, fmt.Errorf("renderButton: %w", err)
	}
	if errors.Is(err, picture.ErrTitleTooLong) {
		return nil, fmt.Errorf("renderButton: %w", errTitleTooLong)
	}
	if err != nil {
		return nil, fmt.Errorf("renderButton: %w", s.unreadable(field, a.Button.Symbol+a.Button.Picture, err))
	}
	if !a.Button.PictureText {
		ownPicture = b.Picture
	}
	if ownPicture != "" {
		if out["picture"], err = frameOf(ownPicture, wide, high); err != nil {
			return nil, fmt.Errorf("renderButton: %w", s.unreadable(field, ownPicture, err))
		}
	}
	if cut {
		out["cut"] = true
	}
	return out, nil
}

func (s *Service) drawButton(b layout.Button, onPad, large bool) (map[string]any, error) {
	if onPad {
		return s.renderPadButton(b, large)
	}
	render := apply.RenderButton
	if large {
		render = apply.RenderLargeButton
	}
	img, err := render(b)
	if err != nil {
		return nil, err
	}
	out, err := pngAnswer(img)
	if err == nil && large && b.PictureText {
		if at, ok := picture.TextPlace(b.Style(nil)); ok {
			out["text"] = previewText(at)
		}
	}
	return out, err
}

func previewText(at picture.TextBox) map[string]float64 {
	return map[string]float64{
		"x": thousandths(at.X), "y": thousandths(at.Y),
		"w": thousandths(at.W), "h": thousandths(at.H),
	}
}

func (s *Service) importPicture(args json.RawMessage) (any, error) {
	var a struct {
		Path   string `json:"path"`
		Kind   string `json:"kind"`
		Plugin string `json:"plugin"`
		ID     string `json:"id"`
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, fmt.Errorf("importPicture: bad arguments: %w", err)
	}
	if a.Plugin != "" {
		rel, err := s.importIcon(a.Plugin, a.ID, a.Kind)
		if err != nil {
			return nil, fmt.Errorf("importPicture: %w", err)
		}
		return map[string]string{"path": rel}, nil
	}
	rel, err := store.ImportPicture(s.d.Dir, a.Path, a.Kind)
	if err != nil {
		return nil, fmt.Errorf("importPicture: %w", err)
	}
	return map[string]string{"path": rel}, nil
}

func (s *Service) importFont(args json.RawMessage) (any, error) {
	var a struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, fmt.Errorf("importFont: bad arguments: %w", err)
	}
	rel, err := store.ImportFont(s.d.Dir, a.Path)
	if err != nil {
		return nil, fmt.Errorf("importFont: %w", err)
	}
	return map[string]string{"path": rel}, nil
}

var saveButtons = store.SaveButtons
