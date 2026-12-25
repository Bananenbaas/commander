// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
	paths "github.com/Bananenbaas/commander/screen/internal/folder"
	"github.com/Bananenbaas/commander/screen/internal/gameswitch"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/proto"
)

type GameEdit struct {
	Name      string
	ShortName string
	Program   string
	KB7       *byte
	NoLayout  bool
	NoPad     bool
}

const (
	desktopID    = "desktop"
	layoutPrefix = "layout:"
	desktopRel   = paths.DesktopFile
)

type GameFieldError struct {
	Field string
	Msg   string
}

func (e *GameFieldError) Error() string { return e.Msg }

var (
	shortTooLong = fmt.Sprintf("A name on the keyboard can have up to %d characters.", proto.MaxNameLen)
	shortPlain   = "The keyboard can only show plain letters, digits, and symbols (no accents or emoji)."
)

func SaveGame(dir, id, base string, g GameEdit) (file string, r Result, err error) {
	name, short, program, err := checkGame(id == desktopID, g)
	if err != nil {
		if id == desktopID {
			cfg, _ := layout.Load(dir)
			err = defaultText(err, cfg)
		}
		return "", Result{}, err
	}
	if id == "" && program == "" {
		return "", Result{}, &GameFieldError{"program", "Choose a program for this game profile."}
	}

	saveMu.Lock()
	defer saveMu.Unlock()
	t, err := findGame(dir, id, base, viewOpts{rewrite: !g.NoLayout, pin: true})
	if err != nil {
		return "", Result{}, err
	}
	v := t.v
	if t.desktop {
		if _, _, _, err := checkGame(true, g); err != nil {
			return "", Result{}, defaultText(err, v.cfg)
		}
	}
	if !t.desktop && program == "" && (t.old == nil || t.old.Program != "") {
		return "", Result{}, &GameFieldError{"program", "Choose a program for this game profile."}
	}
	if g.KB7 != nil && !v.cfg.Legacy {
		if o := owner(v.cfg, *g.KB7); o != nil && (t.rel == "" || o.File != filepath.Join(v.abs, filepath.FromSlash(t.rel))) {
			return "", Result{}, fmt.Errorf("%s uses this profile; choose another profile there first.", o.Name)
		}
	}
	rel := t.rel
	if rel == "" {
		taken := map[string]bool{"desktop": true}
		if err := takenFiles(v.abs, taken); err != nil {
			return "", Result{}, err
		}
		for r := range v.files(nil) {
			if n, ok := strings.CutPrefix(r, paths.Profiles+"/"); ok {
				taken[strings.ToLower(strings.TrimSuffix(n, ".toml"))] = true
			}
		}
		rel = paths.Profiles + "/" + unique(slug(name), "-", taken) + ".toml"
	}

	gf := layout.GameFile{Name: name, ShortName: short, Devices: map[string]any{}}
	if !t.desktop {
		gf.Program = program
	}
	if t.old != nil {
		gf.Order = t.old.Order
		for k, val := range t.old.Devices {
			gf.Devices[k] = val
		}
	} else if id == "" {
		for _, other := range v.cfg.Games {
			gf.Order = max(gf.Order, int64(other.Order))
		}
		gf.Order = min(gf.Order+1, layout.MaxGameOrder)
	}
	putOnKB7(gf.Devices, g.KB7)
	data, err := gf.Encode()
	if err != nil {
		return "", Result{}, err
	}
	var writes []Write
	abs := filepath.Join(v.abs, filepath.FromSlash(rel))
	if g.KB7 != nil && !g.NoLayout && !v.cfg.Legacy {
		kb7rel := layout.KB7FileOf(&layout.Game{File: abs})
		if _, err := v.read(kb7rel); errors.Is(err, os.ErrNotExist) {
			data, err := (&layout.ProfileFile{}).Encode()
			if err != nil {
				return "", Result{}, err
			}
			if data, err = v.defaultKB7(data); err != nil {
				return "", Result{}, err
			}
			writes = append(writes, Write{Rel: kb7rel, Data: data, had: had(nil)})
		} else if err != nil {
			return "", Result{}, err
		}
	}
	writes = append(writes, Write{Rel: rel, Data: data, had: had(t.data)})
	if t.oldName != "" && t.oldName != name {
		steps, err := renameSteps(v, t.oldName, name, !g.NoLayout && !v.cfg.Legacy, !g.NoPad)
		if err != nil {
			return "", Result{}, err
		}
		writes = append(writes, steps...)
	}
	all := v.files(writes)
	cfg, err := layout.LoadWith(v.abs, all)
	if err != nil {
		return "", Result{}, gameRefusal(err, rel, v.cfg)
	}
	if _, err := layout.LoadPad(v.abs, all); err != nil {
		return "", Result{}, otherFile(err)
	}

	res := Result{Change: max(Reload, v.change(), changeOf(v.cfg, cfg, true))}
	if err := v.commit(writes, &res); err != nil {
		return rel, res, err
	}
	res.Version = Version(data)
	return rel, res, nil
}

func renameSteps(v *view, from, to string, kb7, pad bool) ([]Write, error) {
	rename := func(steps []string) ([]string, bool) {
		changed := false
		out := append([]string(nil), steps...)
		for i, s := range out {
			st, err := action.ParseStep(s)
			if err != nil {
				continue
			}
			if sg, ok := st.(action.SwitchGame); ok && strings.EqualFold(sg.Name, from) {
				if text, err := action.FormatStep(action.SwitchGame{Name: to}); err == nil {
					out[i], changed = text, true
				}
			}
		}
		return out, changed
	}
	var writes []Write
	files := func(folder string) ([]string, error) {
		seen := map[string]bool{}
		entries, err := os.ReadDir(filepath.Join(v.abs, filepath.FromSlash(folder)))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		for _, e := range entries {
			if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".toml") {
				seen[folder+"/"+e.Name()] = true
			}
		}
		for rel, b := range v.files(nil) {
			if strings.HasPrefix(rel, folder+"/") && !strings.Contains(strings.TrimPrefix(rel, folder+"/"), "/") {
				seen[rel] = b != nil
			}
		}
		var out []string
		for rel, there := range seen {
			if there {
				out = append(out, rel)
			}
		}
		return out, nil
	}
	if kb7 {
		rels, err := files(layout.KB7ProfilesFolder)
		if err != nil {
			return nil, err
		}
		for _, rel := range rels {
			data, err := v.read(rel)
			if err != nil {
				return nil, err
			}
			f, err := layout.DecodeProfileFile(data)
			if err != nil {
				return nil, otherFile(fmt.Errorf("%s: %w", rel, err))
			}
			changed := false
			for i := range f.Buttons {
				if out, ok := rename(f.Buttons[i].Action); ok {
					f.Buttons[i].Action, changed = out, true
				}
			}
			if changed {
				out, err := f.Encode()
				if err != nil {
					return nil, err
				}
				writes = append(writes, Write{Rel: rel, Data: out, had: had(data)})
			}
		}
	}
	if pad {
		rels, err := files(layout.PadProfilesFolder)
		if err != nil {
			return nil, err
		}
		for _, rel := range rels {
			data, err := v.read(rel)
			if err != nil {
				return nil, err
			}
			f, err := layout.DecodePadFile(data)
			if err != nil {
				return nil, otherFile(fmt.Errorf("%s: %w", rel, err))
			}
			changed := false
			for i := range f.Buttons {
				if out, ok := rename(f.Buttons[i].Action); ok {
					f.Buttons[i].Action, changed = out, true
				}
			}
			if changed {
				out, err := f.Encode()
				if err != nil {
					return nil, err
				}
				writes = append(writes, Write{Rel: rel, Data: out, had: had(data)})
			}
		}
	}
	return writes, nil
}

func isDefault(cfg *layout.Config, id string) bool {
	if id == desktopID {
		return true
	}
	if cfg.Desktop == nil {
		return strings.EqualFold(id, desktopRel)
	}
	r, err := filepath.Rel(cfg.Dir, cfg.Desktop.File)
	return err == nil && strings.EqualFold(id, filepath.ToSlash(r))
}

const noDeleteDefault = "Desktop can't be deleted."

func defaultText(err error, cfg *layout.Config) error {
	if cfg == nil {
		return err
	}
	name := gameswitch.DesktopName(cfg.Desktop)
	if name == "Desktop" {
		return err
	}
	var fe *GameFieldError
	if errors.As(err, &fe) {
		return &GameFieldError{fe.Field, strings.ReplaceAll(fe.Msg, "Desktop", name)}
	}
	return errors.New(strings.ReplaceAll(err.Error(), "Desktop", name))
}

func checkGame(def bool, g GameEdit) (name, short, program string, err error) {
	name, short, program = strings.TrimSpace(g.Name), strings.TrimSpace(g.ShortName), strings.TrimSpace(g.Program)
	if def {
		if program != "" {
			return "", "", "", errors.New("Desktop can't have a linked program.")
		}
		if g.KB7 == nil {
			return "", "", "", errors.New("Desktop needs a KB7 profile.")
		}
	}
	if name == "" {
		return "", "", "", &GameFieldError{"name", "Give the game profile a name."}
	}
	if short != "" {
		if len(short) > proto.MaxNameLen {
			return "", "", "", &GameFieldError{"shortName", shortTooLong}
		}
		if proto.CheckName(short) != nil {
			return "", "", "", &GameFieldError{"shortName", shortPlain}
		}
	}
	return name, short, program, nil
}

func DeleteGame(dir, id, base string, o DeleteOpts) (Result, error) {
	if id == "" {
		return Result{}, errors.New("store: no game to delete")
	}
	if id == desktopID {
		cfg, _ := layout.Load(dir)
		return Result{}, defaultText(errors.New(noDeleteDefault), cfg)
	}

	saveMu.Lock()
	defer saveMu.Unlock()
	t, err := findGame(dir, id, base, viewOpts{rewrite: !o.NoLayout, pin: true})
	if err != nil {
		return Result{}, err
	}
	if t.desktop {
		return Result{}, defaultText(errors.New(noDeleteDefault), t.v.cfg)
	}
	v := t.v
	var g *layout.Game
	for i := range v.cfg.Games {
		if r, err := filepath.Rel(v.abs, v.cfg.Games[i].File); err == nil && filepath.ToSlash(r) == t.rel {
			g = &v.cfg.Games[i]
		}
	}
	if g == nil {
		return Result{}, ErrChanged
	}
	f, err := filesOf(v, t.rel, g, o)
	if err != nil {
		return Result{}, err
	}
	gone := v.files(nil)
	gone[t.rel] = nil
	if f.kb7 != "" {
		gone[f.kb7] = nil
	}
	cfg, err := layout.LoadWith(v.abs, gone)
	if err != nil {
		return Result{}, otherFile(err)
	}

	res := Result{Change: max(Reload, v.change(), changeOf(v.cfg, cfg, true))}
	if err := v.commit(nil, &res); err != nil {
		return res, err
	}
	if err := removeGame(v.abs, f, o, &res); err != nil {
		return res, err
	}
	return res, nil
}

func SetDefault(dir, id, base string, noLayout bool) (Result, error) {
	if id == "" {
		return Result{}, errors.New("store: no game to make the default profile")
	}
	if id == desktopID {
		return Result{Change: NoChange}, nil
	}
	saveMu.Lock()
	defer saveMu.Unlock()
	t, err := findGame(dir, id, base, viewOpts{rewrite: !noLayout, pin: true})
	if err != nil {
		return Result{}, err
	}
	if t.desktop {
		return Result{Change: NoChange}, nil
	}
	v := t.v
	if t.rel == "" || t.old == nil {
		return Result{}, errors.New("store: the game profile has no file to make the default profile")
	}
	if _, ok := t.old.Devices["kb7"]; !ok {
		return Result{}, errors.New("store: the default profile needs a KB7 profile")
	}
	choice, err := (&layout.ProfilesFile{Default: t.rel}).Encode()
	if err != nil {
		return Result{}, err
	}
	writes := []Write{{Rel: layout.ProfilesSettingsFile, Data: choice}}
	gf := *t.old
	gameData := t.data
	if gf.Program != "" {
		gf.Program = ""
		if gameData, err = gf.Encode(); err != nil {
			return Result{}, err
		}
		writes = append(writes, Write{Rel: t.rel, Data: gameData, had: had(t.data)})
	}
	cfg, err := layout.LoadWith(v.abs, v.files(writes))
	if err != nil {
		return Result{}, otherFile(err)
	}
	if cfg.Desktop == nil || !isDefault(cfg, t.rel) {
		return Result{}, fmt.Errorf("store: %s is not the default profile after the save", t.rel)
	}
	if _, err := layout.LoadPad(v.abs, v.files(writes)); err != nil {
		return Result{}, otherFile(err)
	}

	res := Result{Change: max(Reload, v.change(), changeOf(v.cfg, cfg, true))}
	if err := v.commit(writes, &res); err != nil {
		return res, err
	}
	res.Version = Version(gameData)
	return res, nil
}

type gameTarget struct {
	v       *view
	rel     string
	desktop bool
	old     *layout.GameFile
	oldName string
	data    []byte
}

func findGame(dir, id, base string, o viewOpts) (*gameTarget, error) {
	v, err := openView(dir, o)
	if err != nil {
		return nil, err
	}
	cfg := v.cfg
	t := &gameTarget{v: v}
	relOf := func(file string) string {
		r, err := filepath.Rel(v.abs, file)
		if err != nil {
			return ""
		}
		return filepath.ToSlash(r)
	}
	inFile := true
	switch {
	case isDefault(cfg, id):
		t.desktop = true
		t.oldName = gameswitch.DesktopName(cfg.Desktop)
		if cfg.Desktop != nil {
			t.rel = relOf(cfg.Desktop.File)
		} else {
			t.rel, inFile = desktopRel, false
		}
	case strings.HasPrefix(id, layoutPrefix):
		program := strings.TrimPrefix(id, layoutPrefix)
		inFile = false
		found := false
		for _, g := range v.disk.Games {
			if g.Program == program && !strings.HasPrefix(relOf(g.File), paths.Profiles+"/") {
				found = true
			}
		}
		if !found {
			return nil, ErrChanged
		}
		found = false
		for _, g := range cfg.Games {
			if g.Program == program {
				found, t.rel, t.oldName = true, relOf(g.File), g.Name
			}
		}
		if !found {
			return nil, ErrChanged
		}
		if !strings.HasPrefix(t.rel, paths.Profiles+"/") {
			t.rel = ""
		}
	case id == "":
		inFile = false
	default:
		for _, g := range cfg.Games {
			if relOf(g.File) == id && strings.HasPrefix(id, paths.Profiles+"/") {
				t.rel, t.oldName = id, g.Name
			}
		}
		if t.rel == "" {
			if strings.HasPrefix(id, paths.Profiles+"/") {
				return nil, ErrChanged
			}
			return nil, fmt.Errorf("store: unknown game id %q", id)
		}
	}
	if t.rel != "" {
		data, err := v.read(t.rel)
		switch {
		case err == nil:
			t.data = data
			if inFile && Version(data) != base && !(t.desktop && v.disk.Desktop == nil && base == "") {
				return nil, ErrChanged
			}
			if t.old, err = layout.DecodeGameFile(data); err != nil {
				return nil, err
			}
		case errors.Is(err, os.ErrNotExist) && !inFile:
		default:
			return nil, err
		}
	}
	if !inFile && base != "" {
		return nil, ErrChanged
	}
	if strings.HasPrefix(id, layoutPrefix) && t.rel == "" {
		return nil, errors.New("store: a game built from a layout is saved after the migration")
	}
	return t, nil
}

var clash = regexp.MustCompile(`^(` + regexp.QuoteMeta(paths.Profiles) + `/.+?) and (` + regexp.QuoteMeta(paths.Profiles) + `/.+?) both (use the name|name the program) `)

func gameRefusal(err error, rel string, before *layout.Config) error {
	m := clash.FindStringSubmatch(err.Error())
	if m == nil || (m[1] != rel && m[2] != rel) {
		return otherFile(err)
	}
	other := m[1]
	if other == rel {
		other = m[2]
	}
	games := append([]layout.Game(nil), before.Games...)
	if before.Desktop != nil {
		games = append(games, *before.Desktop)
	}
	for _, g := range games {
		r, rerr := filepath.Rel(before.Dir, g.File)
		if rerr != nil || filepath.ToSlash(r) != other {
			continue
		}
		if m[3] == "use the name" {
			return &GameFieldError{"name", fmt.Sprintf("There's already a game profile called %s.", g.Name)}
		}
		return &GameFieldError{"program", fmt.Sprintf("%s is already linked to %s.", g.Program, g.Name)}
	}
	return otherFile(err)
}

func profilesLossless(data []byte) bool {
	f, err := layout.DecodeProfilesFile(data)
	if err != nil {
		return false
	}
	out, err := f.Encode()
	return err == nil && string(out) == string(data)
}

func commit(abs string, writes []Write, res *Result) error {
	return commitAll(abs, writes, res)
}

func commitOne(w *writer, wr Write, res *Result) error {
	if wr.Data == nil {
		return moveToBackup(w, wr.Rel, res)
	}
	lossless := layoutLossless
	switch {
	case layout.IsProfileFile(wr.Rel):
		lossless = profileLossless
	case strings.HasPrefix(wr.Rel, paths.Profiles+"/"):
		lossless = gameLossless
	case wr.Rel == layout.KB7SettingsFile:
		lossless = kb7Lossless
	case wr.Rel == layout.ProfilesSettingsFile:
		lossless = profilesLossless
	case wr.Rel == layout.PadSettingsFile:
		lossless = padSettingsLossless
	case wr.Rel == layout.MotherboardSettingsFile:
		lossless = motherboardLossless
	case strings.HasPrefix(wr.Rel, layout.PadProfilesFolder+"/"):
		lossless = padLossless
	}
	b, err := w.backup(wr.Rel, lossless)
	if err != nil {
		return err
	}
	if b != "" {
		res.Backups = append(res.Backups, b)
		if res.copied == nil {
			res.copied = map[string]bool{}
		}
		res.copied[wr.Rel] = true
	}
	if err := w.replace(wr.Rel, wr.Data, time.Time{}, wr.had); err != nil {
		return err
	}
	res.Written = true
	return nil
}
