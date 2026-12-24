// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Bananenbaas/commander/screen/internal/action"
	paths "github.com/Bananenbaas/commander/screen/internal/folder"
	"github.com/Bananenbaas/commander/screen/internal/gameswitch"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/proto"
)

// GameEdit is a game profile as the window edits it.
type GameEdit struct {
	Name string
	// ShortName is the name for devices with a small screen; "" for none,
	// when they show Name.
	ShortName string
	Program   string // "" for the default profile, and for a game profile that has none
	KB7       *byte  // nil = not on the KB7 (not allowed for the default profile)
	// NoLayout: no file of the KB7 is written. It is set while the KB7 is
	// switched off or was never seen: the game profile keeps the profile it
	// names, no KB7 file is made for it, and the folder is not rewritten
	// into settings per game profile.
	NoLayout bool
	// NoPad: no file of the DisplayPad is written (the DisplayPad is
	// switched off), so a rename leaves its "Switch game profile" steps.
	NoPad bool
}

// Game ids: "desktop", the game's file relative to the folder
// ("profiles/x.toml"), "layout:<program>" for a game still built from a
// layout's switch_when_running, or "" for a new game.
const (
	desktopID    = "desktop"
	layoutPrefix = "layout:"
	desktopRel   = paths.DesktopFile
)

// GameFieldError is a refusal of a game profile that concerns one of its
// fields: "name", "shortName" or "program". Its text is a sentence for the
// user.
type GameFieldError struct {
	Field string
	Msg   string
}

func (e *GameFieldError) Error() string { return e.Msg }

// The refusals of a short name, as those of a name on the keyboard were.
var (
	shortTooLong = fmt.Sprintf("A name on the keyboard is at most %d characters.", proto.MaxNameLen)
	shortPlain   = "The keyboard can only show plain letters, digits and symbols (no accents or emoji)."
)

// SaveGame saves the game id names ("desktop", "profiles/x.toml",
// "layout:<program>", or "" for a new one) after checking base (the
// Version of its file as GameData gives it with rewrite set to !g.NoLayout;
// "" for a new game or a game not in a file yet). It returns the game's file
// afterward. The folder is migrated and rewritten first as a view says; a
// new game's file is profiles/<slug of its name>.toml and a saved game keeps
// its file. A new game is placed after the games there are (its order).
//
// On the KB7 a game profile's settings move with it: a game profile put on
// another profile takes its KB7 file along, and one taken off the KB7 (KB7
// nil) keeps it, unused, until it is put on again. A game profile put on the
// KB7 without a KB7 file gets a copy of the default profile's, unless
// g.NoLayout. The default profile cannot be taken off. A rename changes
// every "Switch game profile" step that names the old name to the new one,
// in the KB7's files (unless g.NoLayout) and the DisplayPad's (unless
// g.NoPad). The change is an Apply when a KB7 profile changes, its name on
// the keyboard included, else a Reload. Nothing is written unless the
// folder with every new file loads.
func SaveGame(dir, id, base string, g GameEdit) (file string, r Result, err error) {
	name, short, program, err := checkGame(id == desktopID, g)
	if err != nil {
		if id == desktopID {
			cfg, _ := layout.Load(dir) // only for the default profile's name
			err = defaultText(err, cfg)
		}
		return "", Result{}, err
	}
	if id == "" && program == "" {
		return "", Result{}, &GameFieldError{"program", "Choose the program that starts it."}
	}

	saveMu.Lock()
	defer saveMu.Unlock()
	t, err := findGame(dir, id, base, viewOpts{rewrite: !g.NoLayout, pin: true})
	if err != nil {
		return "", Result{}, err
	}
	v := t.v
	if t.desktop {
		// What the default profile needs is checked once the folder says which
		// game profile that is.
		if _, _, _, err := checkGame(true, g); err != nil {
			return "", Result{}, defaultText(err, v.cfg)
		}
	}
	if !t.desktop && program == "" && (t.old == nil || t.old.Program != "") {
		return "", Result{}, &GameFieldError{"program", "Choose the program that starts it."}
	}
	// A KB7 profile belongs to one game profile.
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
		gf.Order++
	}
	delete(gf.Devices, "kb7")
	if g.KB7 != nil {
		gf.Devices["kb7"] = int64(*g.KB7)
	}
	data, err := gf.Encode()
	if err != nil {
		return "", Result{}, err
	}
	var writes []Write
	// A game profile put on the KB7 without a KB7 file gets one, written
	// first: should the save stop after it, it is a file that no game
	// profile uses, which is kept and not used. It is a copy of the default
	// profile's (empty when that has none), for a new game profile and for
	// one put on the KB7 without settings kept from before. A game profile
	// taken off the KB7 keeps its file, so putting it on again brings its
	// settings back as they were.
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
			writes = append(writes, Write{Rel: kb7rel, Data: data})
		} else if err != nil {
			return "", Result{}, err
		}
	}
	writes = append(writes, Write{Rel: rel, Data: data})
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

// renameSteps changes the "Switch game profile" steps that name from (in any
// letters) to name to, in the KB7 files of the game profiles when kb7 is
// set and in the files of devices/displaypad/profiles/ when pad is set. It
// returns the files that change.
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
				data, err := f.Encode()
				if err != nil {
					return nil, err
				}
				writes = append(writes, Write{Rel: rel, Data: data})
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
				data, err := f.Encode()
				if err != nil {
					return nil, err
				}
				writes = append(writes, Write{Rel: rel, Data: data})
			}
		}
	}
	return writes, nil
}

// isDefault reports whether id names the default profile of cfg: "desktop", or the
// default profile's file (profiles/desktop.toml while cfg has no default
// profile's file).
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

// noDeleteDefault refuses to delete the default profile; defaultText puts in its
// name.
const noDeleteDefault = "Desktop can't be deleted."

// defaultText puts the name of the default profile of cfg into a refusal that
// speaks of Desktop, as the window does with its texts. A default profile
// called Desktop, or a cfg of nil, leaves it as it is.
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

// checkGame checks an edit and returns its name, short name and program
// without surrounding spaces. Every game profile needs a name; a file of
// profiles/desktop.toml without one still loads as Desktop. With def set it
// checks what the default profile needs besides: no program and a KB7
// profile. Whether another game profile needs a program depends on the game
// profile saved (see SaveGame).
func checkGame(def bool, g GameEdit) (name, short, program string, err error) {
	name, short, program = strings.TrimSpace(g.Name), strings.TrimSpace(g.ShortName), strings.TrimSpace(g.Program)
	if def {
		if program != "" {
			return "", "", "", errors.New("Desktop has no program.")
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

// DeleteGame removes the game id names (as SaveGame) after checking base.
// The game profile leaves the folder with its KB7 file and its DisplayPad
// file. Without o.Files they are kept in layout.KeptFolder (see
// keepFiles); with it the game file is backed up when it is hand-written
// and removed, and the other two are moved to backup/changed/. Its KB7 file
// stays where it is when o.NoLayout (the KB7 is switched off), and its
// DisplayPad file when o.NoPad: then each is a file that no game profile
// uses. The folder is migrated and rewritten first as SaveGame does; a
// game still built from a layout is then left out of the migration. The
// default profile cannot be deleted.
func DeleteGame(dir, id, base string, o DeleteOpts) (Result, error) {
	if id == "" {
		return Result{}, errors.New("store: no game to delete")
	}
	if id == desktopID {
		cfg, _ := layout.Load(dir) // only for the default profile's name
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
	if err := removeGame(v.abs, f, o, true, &res); err != nil {
		return res, err
	}
	return res, nil
}

// SetDefault makes the game id names (as SaveGame; not a new one) the default
// profile, after checking base as SaveGame does. The game profile must be
// on the KB7: the default profile has a KB7 profile. The default profile has no
// program, so its program goes. The default profile of before becomes an
// ordinary game profile without a program, which can be deleted and given
// a program. The folder is migrated and rewritten first as SaveGame does
// (not when noLayout). Making the default profile the default profile again
// changes nothing.
//
// The choice is written to layout.ProfilesSettingsFile first, then the
// game file without its program: a default profile's program is not used, so
// the folder means the same should the save stop between the two. The
// change is a Reload: what the devices show when no game runs, and the
// DisplayPad's buttons for a game profile without its own, follow the default
// profile.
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
	gameData, err := v.read(t.rel)
	if err != nil {
		return Result{}, err
	}
	if gf.Program != "" {
		gf.Program = ""
		if gameData, err = gf.Encode(); err != nil {
			return Result{}, err
		}
		writes = append(writes, Write{Rel: t.rel, Data: gameData})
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

// gameTarget is the game a save or delete works on.
type gameTarget struct {
	v       *view
	rel     string           // the game's file (after the writes that come first); "" for a new game
	desktop bool             // the game is the default profile
	old     *layout.GameFile // the game's file after the writes that come first, nil when there is none
	oldName string           // the game profile's name as the sidebar shows it; "" for a new one
}

// findGame opens the view, finds the game id in it and checks its base
// version against the game file's bytes there (ErrChanged when the game is
// gone or its file has another version).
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
	inFile := true // the game has a file whose version base is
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
		// After the migration the game has a file of its own.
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
			t.rel = "" // still built from a layout: no migration ran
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
			// Desktop without a file on disk is saved from "" too: the
			// file the pin writes is not there yet.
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

// clash matches the load errors of two game files with the same name or
// program.
var clash = regexp.MustCompile(`^(` + regexp.QuoteMeta(paths.Profiles) + `/.+?) and (` + regexp.QuoteMeta(paths.Profiles) + `/.+?) both (use the name|name the program) `)

// gameRefusal turns a load error of the folder with the game file rel saved
// into the sentence for the user: a clash names the other game of before
// by its name, any other error names its file.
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
			return &GameFieldError{"name", fmt.Sprintf("Another game profile is called %s.", g.Name)}
		}
		return &GameFieldError{"program", fmt.Sprintf("%s already switches on %s.", g.Name, g.Program)}
	}
	return otherFile(err)
}

// profilesLossless is layoutLossless for layout.ProfilesSettingsFile.
func profilesLossless(data []byte) bool {
	f, err := layout.DecodeProfilesFile(data)
	if err != nil {
		return false
	}
	out, err := f.Encode()
	return err == nil && string(out) == string(data)
}

// commit backs up and writes writes in order; res records the backups and
// whether anything was written. A Write without Data moves its file to
// backup/changed/ and removes it.
func commit(abs string, writes []Write, res *Result) error {
	w := newSaveWriter(abs)
	for _, wr := range writes {
		if err := commitOne(w, wr, res); err != nil {
			return err
		}
	}
	return nil
}

// commitOne backs up and writes one file with w. A Write without Data moves
// its file to backup/changed/ and removes it.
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
	}
	if err := w.put(wr.Rel, wr.Data); err != nil {
		return err
	}
	res.Written = true
	return nil
}
