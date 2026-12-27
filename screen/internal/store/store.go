// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"

	"github.com/Bananenbaas/commander/screen/internal/apply"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/ledger"
	"github.com/Bananenbaas/commander/screen/internal/light"
	"github.com/Bananenbaas/commander/screen/internal/picture"
)

type Change int

const (
	NoChange Change = iota
	Reload
	Apply
)

func (c Change) String() string {
	switch c {
	case NoChange:
		return "none"
	case Reload:
		return "reload"
	case Apply:
		return "apply"
	}
	return fmt.Sprintf("Change(%d)", int(c))
}

func Decide(old, new *layout.Profile) Change {
	if old == nil || new == nil {
		return Apply
	}
	if old.Name != new.Name || !reflect.DeepEqual(old.StoredLight, new.StoredLight) {
		return Apply
	}
	change := NoChange
	if old.SwitchWhenRunning != new.SwitchWhenRunning {
		change = Reload
	}
	if !reflect.DeepEqual(old.Light, new.Light) {
		if new.StoredLight == nil || new.StoredLight.Color.A == 0 {
			return Apply
		}
		change = Reload
	}
	if len(old.Buttons) != len(new.Buttons) {
		return Apply
	}
	before := map[[2]int]layout.Button{}
	for _, b := range old.Buttons {
		before[[2]int{b.Page, b.Position}] = b
	}
	for _, b := range new.Buttons {
		o, ok := before[[2]int{b.Page, b.Position}]
		if !ok {
			return Apply
		}
		if o.Label != b.Label || o.Picture != b.Picture || o.PictureText != b.PictureText || o.Crop != b.Crop {
			return Apply
		}
		if (o.Picture == "" || o.PictureText) && (o.Style(nil) != b.Style(nil) || o.Symbol != b.Symbol || !reflect.DeepEqual(o.Shows, b.Shows)) {
			return Apply
		}
		if o.Mode != b.Mode || o.State != b.State || o.Confirm != b.Confirm || !reflect.DeepEqual(o.ConfirmOff, b.ConfirmOff) || !reflect.DeepEqual(o.Action, b.Action) {
			change = Reload
		}
	}
	return change
}

type Result struct {
	Version   string
	Change    Change
	Backups   []string
	Moved     []string
	LeftAlone []error
	Migrated  bool
	Written   bool
	copied    map[string]bool
}

var ErrChanged = errors.New("the file was changed outside Commander")

type ButtonError struct {
	Page, Position int
	Err            *layout.FieldError
}

func (e *ButtonError) Error() string {
	return fmt.Sprintf("page %d position %d: %v", e.Page, e.Position, e.Err)
}

func (e *ButtonError) Unwrap() error { return e.Err }

type LightError struct {
	Layer   int
	Setting string
	Err     error
}

func (e *LightError) Error() string {
	if e.Layer == 0 {
		return e.Err.Error()
	}
	return fmt.Sprintf("light.layer %d: %v", e.Layer, e.Err)
}

func (e *LightError) Unwrap() error { return e.Err }

type Edit struct {
	Buttons     *[]layout.FileButton
	Light       **layout.FileLight
	StoredLight **layout.FileStored
}

func ButtonsVersion(rel string, f *layout.File) string {
	return sectionVersion(rel, &layout.File{Buttons: f.Buttons})
}

func LightVersion(rel string, f *layout.File) string {
	return sectionVersion(rel, &layout.File{Light: f.Light, StoredLight: f.StoredLight})
}

func sectionVersion(rel string, f *layout.File) string {
	data, err := f.Encode()
	if err != nil {
		data = []byte("unencodable: " + err.Error())
	}
	return Version(append([]byte(rel+"\n"), data...))
}

var saveMu sync.Mutex

var newSaveWriter = newWriter

func SaveButtons(dir string, slot byte, base string, buttons []layout.FileButton) (Result, error) {
	return SaveProfile(dir, slot, map[string]string{"buttons": base}, Edit{Buttons: &buttons})
}

func SaveProfile(dir string, slot byte, bases map[string]string, e Edit) (Result, error) {
	saveMu.Lock()
	defer saveMu.Unlock()
	v, err := openView(dir, viewOpts{rewrite: true})
	if err != nil {
		return Result{}, err
	}
	abs := v.abs
	saved, err := v.kb7File(slot)
	if err != nil {
		return Result{}, err
	}
	lighting := e.Light != nil || e.StoredLight != nil
	if e.Buttons != nil && ButtonsVersion(saved.rel, saved.file) != bases["buttons"] {
		return Result{}, ErrChanged
	}
	if lighting && LightVersion(saved.rel, saved.file) != bases["light"] {
		return Result{}, ErrChanged
	}

	edited := *saved.file
	if e.Buttons != nil {
		if err := checkButtons(saved.file.Buttons, *e.Buttons); err != nil {
			return Result{}, err
		}
		edited.Buttons = append([]layout.FileButton(nil), *e.Buttons...)
	}
	if e.Light != nil {
		edited.Light = *e.Light
	}
	if e.StoredLight != nil {
		edited.StoredLight = *e.StoredLight
	}
	buttons := edited.Buttons
	data, err := encodeKB7(saved.rel, &edited)
	if err != nil {
		return Result{}, err
	}
	writes := []Write{{Rel: saved.rel, Data: data, had: had(saved.data)}}
	cfg, err := layout.LoadWith(abs, v.files(writes))
	if err != nil {
		return Result{}, refusal(err, saved.rel, buttons)
	}

	n, err := apply.CheckPictures(cfg)
	if err != nil {
		return Result{}, refusal(err, saved.rel, buttons)
	}
	if n > ledger.MaxSlot {
		return Result{}, &PicturesError{Max: ledger.MaxSlot, Want: n}
	}
	final, err := layout.DecodeFile(data)
	if err != nil {
		return Result{}, err
	}
	version := ButtonsVersion(saved.rel, final)
	if lighting {
		version = LightVersion(saved.rel, final)
	}

	res := Result{Change: max(v.change(), Decide(profileOf(v.cfg, slot), profileOf(cfg, slot)))}
	if err := v.commit(writes, &res); err != nil {
		return res, err
	}
	res.Version = version
	return res, nil
}

func LayoutFile(dir string, slot byte) (rel string, data []byte, err error) {
	v, err := openView(dir, viewOpts{rewrite: true})
	if err != nil {
		return "", nil, err
	}
	l, err := v.kb7File(slot)
	if err != nil {
		return "", nil, err
	}
	return l.rel, l.data, nil
}

func pickLayout(abs string, layouts []layoutFile, slot byte) (*layoutFile, error) {
	for i := range layouts {
		if layouts[i].file != nil && layouts[i].file.Profile == int(slot) {
			return &layouts[i], nil
		}
	}
	if _, err := layout.Load(abs); err != nil {
		return nil, otherFile(err)
	}
	return nil, fmt.Errorf("There's no profile %d.", int(slot)+1)
}

type layoutFile struct {
	rel  string
	data []byte
	file *layout.File
}

func readLayouts(dir string) ([]layoutFile, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []layoutFile
	for _, e := range entries {
		if e.IsDir() || !layout.IsRootLayout(e.Name()) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		f, _ := layout.DecodeFile(data)
		out = append(out, layoutFile{rel: e.Name(), data: data, file: f})
	}
	return out, nil
}

func profileOf(cfg *layout.Config, slot byte) *layout.Profile {
	for i := range cfg.Profiles {
		if cfg.Profiles[i].Number == slot {
			return &cfg.Profiles[i]
		}
	}
	return nil
}

func checkPlaces(buttons []layout.FileButton) error {
	seen := map[[2]int]bool{}
	for _, b := range buttons {
		k := [2]int{b.Page, b.Position}
		if seen[k] {
			return &ButtonError{Page: b.Page, Position: b.Position,
				Err: &layout.FieldError{Field: "position", Step: -1, Err: errors.New("duplicate button")}}
		}
		seen[k] = true
	}
	return nil
}

func checkButtons(had, buttons []layout.FileButton) error {
	if err := checkPlaces(buttons); err != nil {
		return err
	}
	for _, b := range buttons {
		if err := layout.CheckFiles(b, had...); err != nil {
			return buttonError(b, err)
		}
	}
	return nil
}

func buttonError(b layout.FileButton, err error) error {
	var fe *layout.FieldError
	if errors.As(err, &fe) {
		return &ButtonError{Page: b.Page, Position: b.Position, Err: fe}
	}
	return err
}

func refusal(err error, saved string, buttons []layout.FileButton) error {
	rest, ok := strings.CutPrefix(err.Error(), saved+": ")
	if ok {
		var le *light.LayerError
		if layer, setting, isLight := layout.LightError(err); isLight && errors.As(err, &le) {
			return &LightError{Layer: layer, Setting: setting, Err: le.Err}
		}
		if strings.HasPrefix(rest, "light: ") || strings.HasPrefix(rest, "stored_light: ") {
			return &LightError{Err: errors.New(rest)}
		}
	}
	var page, pos int
	if ok {
		if _, serr := fmt.Sscanf(rest, "page %d position %d:", &page, &pos); serr != nil {
			ok = false
		}
	}
	if !ok {
		return otherFile(err)
	}
	var fe *layout.FieldError
	if errors.As(err, &fe) {
		return &ButtonError{Page: page, Position: pos, Err: fe}
	}
	field := "symbol"
	for _, b := range buttons {
		if b.Page == page && b.Position == pos && b.Picture != "" {
			field = "picture"
		}
	}
	if errors.Is(err, picture.ErrTitleTooLong) {
		field = "title"
	}
	inner := errors.Unwrap(err)
	if inner == nil {
		inner = err
	}
	return &ButtonError{Page: page, Position: pos, Err: &layout.FieldError{Field: field, Step: -1, Err: inner}}
}

func otherFile(err error) error {
	if fileInUse(err) {
		return err
	}
	msg := err.Error()
	return fmt.Errorf("%s has an error, fix it first: %s", fileNamed(msg), msg)
}

func fileNamed(msg string) string {
	isFile := func(s string) bool { return strings.HasSuffix(strings.ToLower(s), ".toml") }
	if i := strings.Index(msg, ": "); i > 0 && isFile(msg[:i]) {
		return msg[:i]
	}
	for _, w := range strings.Fields(msg) {
		if w = strings.TrimRight(w, ":,;"); isFile(w) {
			return w
		}
	}
	return "The configuration folder"
}

func layoutLossless(data []byte) bool {
	f, err := layout.DecodeFile(data)
	if err != nil {
		return false
	}
	out, err := f.Encode()
	return err == nil && string(out) == string(data)
}

func profileLossless(data []byte) bool {
	f, err := layout.DecodeProfileFile(data)
	if err != nil {
		return false
	}
	out, err := f.Encode()
	return err == nil && string(out) == string(data)
}

func gameLossless(data []byte) bool {
	g, err := layout.DecodeGameFile(data)
	if err != nil {
		return false
	}
	out, err := g.Encode()
	return err == nil && string(out) == string(data)
}
