// SPDX-License-Identifier: GPL-2.0-or-later

package layout

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/Bananenbaas/commander/screen/internal/action"
	paths "github.com/Bananenbaas/commander/screen/internal/folder"
	"github.com/Bananenbaas/commander/screen/internal/light"
	"github.com/Bananenbaas/commander/screen/internal/picture"
	"github.com/Bananenbaas/commander/screen/internal/proto"
)

type Mode int

const (
	Tap Mode = iota
	Hold
)

type Button struct {
	Page, Position int
	Title, Label   string
	TitleAt        picture.Place
	TitleSize      string
	Font           string
	Symbol         string
	Picture        string
	Crop           picture.Crop
	Color          color.NRGBA
	Mode           Mode
	Action         []action.Step
	State          string
	Confirm        time.Duration
	ConfirmOff     []action.Plugin
	Shows          *PluginValue
}

type PluginValue struct {
	Plugin string
	Value  string
	Text   string
}

const ValueMark = "{value}"

const maxPluginText = 64

func (b Button) Style(sym image.Image) picture.Style {
	return picture.Style{
		Color: b.Color, Symbol: sym, Title: b.Title,
		TitleAt: b.TitleAt, TitleSize: b.TitleSize, Font: b.Font,
	}
}

type Profile struct {
	Number            byte
	File              string
	Name              string
	SwitchWhenRunning string
	Buttons           []Button
	Light             *light.Stack
	StoredLight       *StoredLight
}

type StoredLight struct {
	Color      color.NRGBA
	Brightness int
}

type Config struct {
	Dir      string
	Profiles []Profile
	Games    []Game
	Desktop  *Game
	KB7      KB7Settings
	Legacy   bool
}

type rawFile struct {
	Profile           *int        `toml:"profile"`
	Name              *string     `toml:"name"`
	SwitchWhenRunning string      `toml:"switch_when_running"`
	Light             *rawLight   `toml:"light"`
	StoredLight       *rawStored  `toml:"stored_light"`
	Buttons           []rawButton `toml:"button"`
}

type rawLight struct {
	FPS    int64            `toml:"fps"`
	Layers []map[string]any `toml:"layer"`
}

type rawStored struct {
	Color      string `toml:"color"`
	Brightness *int64 `toml:"brightness"`
}

type rawButton struct {
	Page        *int     `toml:"page"`
	Position    *int     `toml:"position"`
	Title       string   `toml:"title"`
	TitleX      *float64 `toml:"title_x"`
	TitleY      *float64 `toml:"title_y"`
	TitleSize   string   `toml:"title_size"`
	Font        string   `toml:"font"`
	Label       string   `toml:"label"`
	Color       string   `toml:"color"`
	Symbol      string   `toml:"symbol"`
	Picture     string   `toml:"picture"`
	PictureZoom *float64 `toml:"picture_zoom"`
	PictureX    *float64 `toml:"picture_x"`
	PictureY    *float64 `toml:"picture_y"`
	Action      []string `toml:"action"`
	Mode        string   `toml:"mode"`
	State       string   `toml:"state"`
	Confirm     string   `toml:"confirm"`
	ConfirmOff  []string `toml:"confirm_off"`

	Plugin      string `toml:"plugin"`
	PluginValue string `toml:"plugin_value"`
	PluginText  string `toml:"plugin_text"`
}

func rawOf(b FileButton) rawButton {
	page, pos := b.Page, b.Position
	return rawButton{
		Page: &page, Position: &pos, Title: b.Title,
		TitleX: b.TitleX, TitleY: b.TitleY, TitleSize: b.TitleSize, Font: b.Font,
		Label: b.Label, Color: b.Color, Symbol: b.Symbol, Picture: b.Picture,
		PictureZoom: b.PictureZoom, PictureX: b.PictureX, PictureY: b.PictureY,
		Action: b.Action, Mode: b.Mode, State: b.State, Confirm: b.Confirm, ConfirmOff: b.ConfirmOff,
		Plugin: b.Plugin, PluginValue: b.PluginValue, PluginText: b.PluginText,
	}
}

func pluginValue(rb rawButton) (*PluginValue, error) {
	if rb.Plugin == "" && rb.PluginValue == "" && rb.PluginText == "" {
		return nil, nil
	}
	if !action.ValidID(rb.Plugin) {
		return nil, fieldErr("plugin", fmt.Errorf("plugin %q: a plugin is named by its folder: letters, digits, - and _", rb.Plugin))
	}
	if !action.ValidID(rb.PluginValue) {
		return nil, fieldErr("plugin", fmt.Errorf("plugin_value %q: a value id is letters, digits, - and _", rb.PluginValue))
	}
	text := rb.PluginText
	if text == "" {
		text = ValueMark
	}
	if n := len([]rune(text)); n > maxPluginText {
		return nil, fieldErr("plugin", fmt.Errorf("plugin_text must be at most %d characters, got %d", maxPluginText, n))
	}
	return &PluginValue{Plugin: rb.Plugin, Value: rb.PluginValue, Text: text}, nil
}

var defaultColor = color.NRGBA{R: 0x00, G: 0xAA, B: 0xFF, A: 0xFF}

const maxProfile = 4

func Load(dir string) (*Config, error) {
	return LoadWith(dir, nil)
}

func LoadLayouts(dir string) (*Config, error) {
	cfg, err := Load(dir)
	if err != nil {
		return nil, err
	}
	if len(cfg.Profiles) == 0 {
		return nil, fmt.Errorf("no *.toml layout files in %s", cfg.Dir)
	}
	return cfg, nil
}

func LoadWith(dir string, files map[string][]byte) (*Config, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(abs)
	if err != nil {
		return nil, err
	}
	var names []string
	seen := map[string]bool{}
	for _, e := range entries {
		if !e.IsDir() && IsRootLayout(e.Name()) {
			seen[e.Name()] = true
			if b, ok := files[e.Name()]; ok && b == nil {
				continue
			}
			names = append(names, e.Name())
		}
	}
	for n, b := range files {
		if b != nil && IsRootLayout(n) && !seen[n] {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	cfg := &Config{Dir: abs}
	byProfile, err := hasProfilesFolder(abs, files)
	if err != nil {
		return nil, err
	}
	cfg.Legacy = len(names) > 0 && !byProfile
	if cfg.Legacy {
		owner := map[byte]string{}
		for _, name := range names {
			data, err := fileBytes(abs, name, files)
			if err != nil {
				return nil, err
			}
			p, err := loadFile(abs, filepath.Join(abs, name), name, data, nil)
			if err != nil {
				return nil, err
			}
			if prev, ok := owner[p.Number]; ok {
				return nil, fmt.Errorf("%s and %s both define profile %d", prev, name, p.Number)
			}
			owner[p.Number] = name
			cfg.Profiles = append(cfg.Profiles, *p)
		}
		cfg.Games, cfg.Desktop, err = loadGames(abs, cfg.Profiles, files)
		if err != nil {
			return nil, err
		}
	} else {
		if err := checkLeftovers(abs, names, files); err != nil {
			return nil, err
		}
		cfg.Games, cfg.Desktop, err = loadGames(abs, nil, files)
		if err != nil {
			return nil, err
		}
		if cfg.Profiles, err = loadProfiles(abs, cfg.Games, cfg.Desktop, files); err != nil {
			return nil, err
		}
	}
	if cfg.Desktop == nil && len(cfg.claimed()) == maxProfile+1 {
		return nil, fmt.Errorf("every profile 0 to %d is the kb7 profile of a game (switch_when_running or %s/), so no profile is left for the desktop; free one or add %s", maxProfile, paths.Profiles, paths.DesktopFile)
	}
	cfg.KB7, err = loadKB7(abs, files)
	if err != nil {
		return nil, err
	}
	return cfg, nil
}

func IsRootLayout(name string) bool {
	return !strings.Contains(name, "/") && strings.EqualFold(filepath.Ext(name), ".toml") && !strings.EqualFold(name, paths.SettingsFile)
}

func fileBytes(dir, rel string, files map[string][]byte) ([]byte, error) {
	if b, ok := files[rel]; ok {
		return b, nil
	}
	return os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
}

func loadFile(dir, path, name string, data []byte, number *byte) (*Profile, error) {
	var raw rawFile
	md, err := toml.Decode(string(data), &raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	if un := md.Undecoded(); len(un) > 0 {
		keys := make([]string, len(un))
		for i, k := range un {
			keys[i] = k.String()
		}
		return nil, fmt.Errorf("%s: unknown key(s): %s", name, strings.Join(keys, ", "))
	}
	if number != nil {
		var keys []string
		if raw.Profile != nil {
			keys = append(keys, "profile")
		}
		if raw.Name != nil {
			keys = append(keys, "name")
		}
		if raw.SwitchWhenRunning != "" {
			keys = append(keys, "switch_when_running")
		}
		if len(keys) > 0 {
			return nil, fmt.Errorf("%s: unknown key(s): %s", name, strings.Join(keys, ", "))
		}
		n := int(*number)
		raw.Profile = &n
	}
	if raw.Profile == nil {
		return nil, fmt.Errorf("%s: profile is required", name)
	}
	if *raw.Profile < 0 || *raw.Profile > maxProfile {
		return nil, fmt.Errorf("%s: profile must be 0 to %d, got %d", name, maxProfile, *raw.Profile)
	}
	p := &Profile{Number: byte(*raw.Profile), File: path, SwitchWhenRunning: raw.SwitchWhenRunning}
	if raw.Name != nil {
		if err := proto.CheckName(*raw.Name); err != nil {
			return nil, fmt.Errorf("%s: name: %w", name, err)
		}
		p.Name = *raw.Name
	}
	if raw.Light != nil {
		stack, err := buildLight(raw.Light)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		p.Light = stack
	}
	if raw.StoredLight != nil {
		sl, err := buildStored(raw.StoredLight)
		if err != nil {
			return nil, fmt.Errorf("%s: stored_light: %w", name, err)
		}
		p.StoredLight = sl
	}
	seen := map[[2]int]bool{}
	for i, rb := range raw.Buttons {
		if rb.Page == nil || rb.Position == nil {
			return nil, fmt.Errorf("%s: button %d: page and position are required", name, i+1)
		}
		where := fmt.Sprintf("%s: page %d position %d", name, *rb.Page, *rb.Position)
		b, err := buildButton(dir, rb, false, false)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", where, err)
		}
		key := [2]int{b.Page, b.Position}
		if seen[key] {
			return nil, fmt.Errorf("%s: duplicate button", where)
		}
		seen[key] = true
		if b.State != "" {
			if err := checkState(stateNames(p.Light), b.State); err != nil {
				return nil, fmt.Errorf("%s: %w", where, err)
			}
		}
		p.Buttons = append(p.Buttons, b)
	}
	return p, nil
}

func stateNames(st *light.Stack) []string {
	if st == nil {
		return nil
	}
	names := []string{}
	for _, d := range st.States() {
		names = append(names, d.Name)
	}
	return names
}

type layerError struct{ le *light.LayerError }

func (e *layerError) Error() string { return "light." + e.le.Error() }
func (e *layerError) Unwrap() error { return e.le }

func LightError(err error) (layer int, setting string, ok bool) {
	var le *light.LayerError
	if !errors.As(err, &le) {
		return 0, "", false
	}
	return le.Layer, le.Setting, true
}

func BuildLight(l *FileLight) (*light.Stack, error) {
	if l == nil {
		return nil, nil
	}
	data, err := (&File{Light: l}).Encode()
	if err != nil {
		return nil, err
	}
	var raw rawFile
	if _, err := toml.Decode(string(data), &raw); err != nil {
		return nil, err
	}
	if raw.Light == nil {
		raw.Light = &rawLight{}
	}
	return buildLight(raw.Light)
}

var declaredBy = regexp.MustCompile(`is already declared by layer (\d+)$`)

func buildLight(rl *rawLight) (*light.Stack, error) {
	cfg := light.Config{FPS: int(rl.FPS)}
	if rl.FPS != int64(cfg.FPS) {
		return nil, fmt.Errorf("light: fps %d is out of range", rl.FPS)
	}
	var fileNo []int
	fail := func(n int, setting, format string, args ...any) error {
		return &layerError{&light.LayerError{Layer: n, Setting: setting, Err: fmt.Errorf(format, args...)}}
	}
	for i, m := range rl.Layers {
		n := i + 1
		lc := light.LayerConfig{Settings: map[string]any{}}
		off := false
		for k, v := range m {
			switch k {
			case "enabled":
				on, ok := v.(bool)
				if !ok {
					return nil, fail(n, k, "enabled must be true or false")
				}
				off = !on
			case "effect":
				e, ok := v.(string)
				if !ok {
					return nil, fail(n, k, "effect must be a string")
				}
				lc.Effect = e
			case "keys":
				list, ok := v.([]any)
				if !ok {
					return nil, fail(n, k, "keys must be a list of key names")
				}
				for _, x := range list {
					ks, ok := x.(string)
					if !ok {
						return nil, fail(n, k, "keys must be a list of key names")
					}
					lc.Keys = append(lc.Keys, ks)
				}
			default:
				lc.Settings[k] = v
			}
		}
		if lc.Effect == "" {
			return nil, fail(n, "effect", "effect is required")
		}
		if off {
			continue
		}
		cfg.Layers = append(cfg.Layers, lc)
		fileNo = append(fileNo, n)
	}
	if len(rl.Layers) > 0 && len(cfg.Layers) == 0 {
		return nil, fmt.Errorf("light: every lighting layer is off; turn one on or remove the lighting")
	}
	stack, err := light.Build(cfg)
	if err != nil {
		var le *light.LayerError
		if errors.As(err, &le) && le.Layer >= 1 && le.Layer <= len(fileNo) {
			out := *le
			out.Layer = fileNo[le.Layer-1]
			if m := declaredBy.FindStringSubmatch(le.Err.Error()); m != nil {
				if k, _ := strconv.Atoi(m[1]); k >= 1 && k <= len(fileNo) {
					text := le.Err.Error()
					out.Err = errors.New(text[:len(text)-len(m[1])] + strconv.Itoa(fileNo[k-1]))
				}
			}
			return nil, &layerError{&out}
		}
		return nil, fmt.Errorf("light: %s", err.Error())
	}
	return stack, nil
}

func buildStored(rs *rawStored) (*StoredLight, error) {
	sl := &StoredLight{Brightness: -1}
	if rs.Color == "" && rs.Brightness == nil {
		return nil, fmt.Errorf("give a color, a brightness or both")
	}
	if rs.Color != "" {
		c, err := parseColor(rs.Color)
		if err != nil {
			return nil, err
		}
		if c.A != 0xFF {
			return nil, fmt.Errorf("color must be opaque, got %q", rs.Color)
		}
		sl.Color = c
	}
	if rs.Brightness != nil {
		if *rs.Brightness < 0 || *rs.Brightness > 100 {
			return nil, fmt.Errorf("brightness must be 0 to 100, got %d", *rs.Brightness)
		}
		sl.Brightness = int(*rs.Brightness)
	}
	return sl, nil
}

func checkState(states []string, name string) error {
	if states == nil {
		return fieldErr("state", fmt.Errorf("status light %q: the layout has no [light]", name))
	}
	for _, d := range states {
		if d == name {
			return nil
		}
	}
	return fieldErr("state", fmt.Errorf("status light %q is not declared by any light layer of this layout", name))
}

var errKB7Value = errors.New("a KB7 button can't show a plugin value")

func buildButton(dir string, rb rawButton, preview, values bool) (Button, error) {
	b := Button{Page: *rb.Page, Position: *rb.Position, Title: rb.Title, Label: rb.Label, Color: defaultColor, State: rb.State}
	if b.Page < 1 || b.Page > 3 {
		return b, fieldErr("position", fmt.Errorf("page must be 1 to 3"))
	}
	if b.Position < 0 || b.Position > 11 {
		return b, fieldErr("position", fmt.Errorf("position must be 0 to 11"))
	}
	if b.Page == 3 && b.Position == 11 {
		return b, fieldErr("position", fmt.Errorf("page 3 has positions 0 to 10 only"))
	}
	if len(b.Label) > 11 {
		return b, fieldErr("label", fmt.Errorf("label must be at most 11 characters"))
	}
	for _, r := range b.Label {
		if r < 0x20 || r > 0x7e {
			return b, fieldErr("label", fmt.Errorf("label must be printable ASCII"))
		}
	}
	if rb.Color != "" {
		c, err := parseColor(rb.Color)
		if err != nil {
			return b, fieldErr("color", err)
		}
		b.Color = c
	}
	if err := titleLook(dir, rb, &b); err != nil {
		return b, err
	}
	if !values && (rb.Plugin != "" || rb.PluginValue != "" || rb.PluginText != "") {
		return b, fieldErr("plugin", errKB7Value)
	}
	shows, err := pluginValue(rb)
	if err != nil {
		return b, err
	}
	b.Shows = shows
	if rb.Symbol != "" && rb.Picture != "" {
		return b, fieldErr("picture", fmt.Errorf("symbol and picture can't both be set"))
	}
	if rb.Symbol != "" {
		if b.Symbol, err = resolveFile(dir, "symbol", rb.Symbol); err != nil {
			return b, fieldErr("symbol", err)
		}
	}
	if rb.Picture != "" {
		if b.Picture, err = resolveFile(dir, "picture", rb.Picture); err != nil {
			return b, fieldErr("picture", err)
		}
	}
	if b.Crop, err = CheckCrop("picture", rb.PictureZoom, rb.PictureX, rb.PictureY, rb.Picture != ""); err != nil {
		return b, fieldErr("picture", err)
	}
	if preview {
		return b, nil
	}
	if len(rb.Action) == 0 && rb.State == "" && b.Shows == nil {
		return b, fieldErr("action", fmt.Errorf("action must hold at least one step"))
	}
	for i, s := range rb.Action {
		st, err := action.ParseStep(s)
		if err != nil {
			return b, &FieldError{Field: "action", Step: i, Err: fmt.Errorf("action %q: %w", s, err)}
		}
		b.Action = append(b.Action, st)
	}
	switch rb.Mode {
	case "", "tap":
		b.Mode = Tap
	case "hold":
		b.Mode = Hold
		if len(b.Action) == 0 {
			return b, fieldErr("mode", fmt.Errorf("hold needs an action; a button with only a status light is a tap"))
		}
		if _, ok := b.Action[0].(action.Chord); len(b.Action) != 1 || !ok {
			return b, fieldErr("mode", fmt.Errorf("hold needs exactly one step and it must be a key chord"))
		}
	default:
		return b, fieldErr("mode", fmt.Errorf("mode must be \"tap\" or \"hold\", got %q", rb.Mode))
	}
	if rb.Confirm != "" {
		if b.Mode == Hold {
			return b, fieldErr("confirm", fmt.Errorf("confirm can't be used with mode \"hold\""))
		}
		if len(b.Action) == 0 {
			return b, fieldErr("confirm", fmt.Errorf("confirm needs an action; a button with only a status light has nothing to confirm"))
		}
		if b.Confirm, err = parseConfirm(rb.Confirm); err != nil {
			return b, fieldErr("confirm", err)
		}
	}
	b.ConfirmOff = confirmOff(rb, b.Action)
	return b, nil
}

func titleLook(dir string, rb rawButton, b *Button) error {
	if (rb.TitleX == nil) != (rb.TitleY == nil) {
		return fieldErr("title", fmt.Errorf("title_x and title_y go together: set both or neither"))
	}
	if rb.TitleX != nil {
		for _, v := range []struct {
			key string
			v   float64
		}{{"title_x", *rb.TitleX}, {"title_y", *rb.TitleY}} {
			if math.IsNaN(v.v) || v.v < 0 || v.v > 1 {
				return fieldErr("title", fmt.Errorf("%s must be 0 to 1, got %v", v.key, v.v))
			}
		}
		b.TitleAt = picture.Place{X: *rb.TitleX, Y: *rb.TitleY, Set: true}
	}
	if !picture.ValidSize(rb.TitleSize) {
		return fieldErr("title", fmt.Errorf("title_size must be \"small\", \"medium\" or \"large\", got %q", rb.TitleSize))
	}
	b.TitleSize = rb.TitleSize
	switch {
	case rb.Font == "", picture.IsBuiltinFont(rb.Font):
		b.Font = rb.Font
	default:
		p, err := resolveFile(dir, "font", rb.Font)
		if err != nil {
			return fieldErr("font", err)
		}
		if _, err := picture.LoadFont(p); err != nil {
			return fieldErr("font", err)
		}
		b.Font = p
	}
	return nil
}

func CheckCrop(prefix string, zoom, x, y *float64, hasPicture bool) (picture.Crop, error) {
	var c picture.Crop
	if zoom == nil && x == nil && y == nil {
		return c, nil
	}
	if !hasPicture {
		return c, fmt.Errorf("%s_zoom, %s_x and %s_y need a %s", prefix, prefix, prefix, strings.ReplaceAll(prefix, "_", " "))
	}
	if zoom != nil {
		if v := *zoom; math.IsNaN(v) || v < 1 || v > picture.MaxZoom {
			return c, fmt.Errorf("%s_zoom must be 1 to %d, got %v", prefix, picture.MaxZoom, v)
		}
		c.Zoom = *zoom
	}
	if (x == nil) != (y == nil) {
		return c, fmt.Errorf("%s_x and %s_y go together: set both or neither", prefix, prefix)
	}
	if x != nil {
		for _, v := range []struct {
			key string
			v   float64
		}{{prefix + "_x", *x}, {prefix + "_y", *y}} {
			if math.IsNaN(v.v) || v.v < 0 || v.v > 1 {
				return c, fmt.Errorf("%s must be 0 to 1, got %v", v.key, v.v)
			}
		}
		c.At = picture.Place{X: *x, Y: *y, Set: true}
	}
	return c, nil
}

type FieldError struct {
	Field string
	Step  int
	Err   error
}

func (e *FieldError) Error() string { return e.Err.Error() }
func (e *FieldError) Unwrap() error { return e.Err }

func fieldErr(field string, err error) *FieldError {
	return &FieldError{Field: field, Step: -1, Err: err}
}

func CheckInside(what, rel string) error {
	if rel == "" || paths.IsInside(rel) {
		return nil
	}
	return fmt.Errorf("%s file %q is outside the configuration folder", what, rel)
}

func filesOf(b FileButton) [][2]string {
	font := b.Font
	if picture.IsBuiltinFont(font) {
		font = ""
	}
	return [][2]string{{"font", font}, {"symbol", b.Symbol}, {"picture", b.Picture}}
}

func CheckFiles(b FileButton, had ...FileButton) error {
	for _, f := range filesOf(b) {
		err := CheckInside(f[0], f[1])
		if err != nil && !slices.ContainsFunc(had, func(h FileButton) bool { return slices.Contains(filesOf(h), f) }) {
			return fieldErr(f[0], err)
		}
	}
	return nil
}

func PreviewButton(dir string, b FileButton, had ...FileButton) (Button, error) {
	if err := CheckFiles(b, had...); err != nil {
		return Button{}, err
	}
	rb := rawOf(b)
	rb.Action, rb.Mode, rb.State, rb.Confirm = nil, "", "", ""
	return buildButton(dir, rb, true, true)
}

func CheckButton(dir string, b FileButton, states []string) error {
	return checkButton(dir, b, states, false)
}

func checkButton(dir string, b FileButton, states []string, values bool) error {
	built, err := buildButton(dir, rawOf(b), false, values)
	if err != nil {
		return err
	}
	if built.State != "" {
		if err := checkState(states, built.State); err != nil {
			return err
		}
	}
	return nil
}

func resolveFile(dir, what, rel string) (string, error) {
	p := paths.Find(dir, rel)
	fi, err := os.Stat(p)
	if err != nil || fi.IsDir() {
		return "", fmt.Errorf("%s file %q does not exist", what, rel)
	}
	return p, nil
}

func parseColor(s string) (color.NRGBA, error) {
	h, ok := strings.CutPrefix(s, "#")
	if !ok || (len(h) != 6 && len(h) != 8) {
		return color.NRGBA{}, fmt.Errorf("color must be #RRGGBB or #RRGGBBAA, got %q", s)
	}
	v, err := strconv.ParseUint(h, 16, 32)
	if err != nil {
		return color.NRGBA{}, fmt.Errorf("color must be #RRGGBB or #RRGGBBAA, got %q", s)
	}
	if len(h) == 6 {
		v = v<<8 | 0xFF
	}
	return color.NRGBA{R: byte(v >> 24), G: byte(v >> 16), B: byte(v >> 8), A: byte(v)}, nil
}

func (c *Config) claimed() map[byte]bool {
	m := map[byte]bool{}
	for _, p := range c.Profiles {
		if p.SwitchWhenRunning != "" {
			m[p.Number] = true
		}
	}
	for _, g := range c.Games {
		if g.KB7 != nil {
			m[*g.KB7] = true
		}
	}
	return m
}

func (c *Config) DesktopProfile() byte {
	if c.Desktop != nil {
		return *c.Desktop.KB7
	}
	claimed := c.claimed()
	best := -1
	for _, p := range c.Profiles {
		if !claimed[p.Number] && (best < 0 || int(p.Number) < best) {
			best = int(p.Number)
		}
	}
	if best >= 0 {
		return byte(best)
	}
	for n := byte(0); n <= maxProfile; n++ {
		if !claimed[n] {
			return n
		}
	}
	return 0
}
