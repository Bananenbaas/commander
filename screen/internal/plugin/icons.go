// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"errors"
	"fmt"
	"image"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/picture"
)

const (
	IconSymbol  = "symbol"
	IconPicture = "picture"
)

const (
	symbolsFolder  = "symbols"
	picturesFolder = "pictures"

	maxIconSize = 1 << 20
	maxIconSide = 1024
)

var (
	ErrNoIcon  = errors.New("the plugin has no such icon")
	ErrBadIcon = errors.New("the icon can't be used")

	errUnreadIcon = fmt.Errorf("%w: its file can't be read", ErrBadIcon)
)

type Icon struct {
	Data  []byte
	Image image.Image
}

type iconSet struct {
	symbols, pictures map[string]bool
	usableSymbols     map[string]bool
}

func (s *iconSet) mark(h *helloIn) {
	for _, list := range [][]Named{h.Values, h.Actions, h.Signals} {
		for i := range list {
			list[i].Symbol = s.symbols[list[i].ID]
		}
	}
	for i := range h.Actions {
		h.Actions[i].Picture = s.pictures[h.Actions[i].ID]
	}
}

func (m *Manager) iconsOf(p *plug) *iconSet {
	if p.icons != nil {
		return p.icons
	}
	symbols, hasSymbols := m.iconsIn(p, symbolsFolder)
	pictures, hasPictures := m.iconsIn(p, picturesFolder)
	icons := &iconSet{symbols: symbols, pictures: pictures, usableSymbols: map[string]bool{}}
	if hasSymbols && hasPictures {
		p.icons = icons
	}
	return icons
}

func (m *Manager) iconsIn(p *plug, folder string) (found map[string]bool, isRead bool) {
	found = map[string]bool{}
	root, err := os.OpenRoot(p.man.Dir)
	if err != nil {
		return found, false
	}
	defer root.Close()
	dir, err := root.Open(folder)
	if errors.Is(err, fs.ErrNotExist) {
		return found, true
	}
	if err != nil {
		m.logOnce(p, "icons "+folder, fmt.Sprintf("its folder %s cannot be read; its icons are left out: %v", folder, err))
		return found, false
	}
	defer dir.Close()
	entries, _ := dir.ReadDir(MaxPluginFiles)
	for _, e := range entries {
		id, isPNG := strings.CutSuffix(e.Name(), ".png")
		if !isPNG || !action.ValidID(id) {
			continue
		}
		name := folder + "/" + e.Name()
		fi, err := root.Stat(name)
		switch {
		case err != nil:
			m.badIcon(p, name, "cannot be read")
			found[id] = false
		case !fi.Mode().IsRegular():
		case fi.Size() > maxIconSize:
			m.badIcon(p, name, "is larger than 1 MiB")
		default:
			found[id] = true
		}
	}
	return found, true
}

func pluginSymbol(path, plugin string) bool {
	stem, png := strings.CutSuffix(strings.ToLower(filepath.Base(path)), ".png")
	id, matches := strings.CutPrefix(stem, strings.ToLower(plugin)+"-")
	if !png || !matches {
		return false
	}
	if action.ValidID(id) {
		return true
	}
	at := strings.LastIndexByte(id, '-')
	if at < 0 {
		return false
	}
	n, err := strconv.Atoi(id[at+1:])
	return err == nil && n >= 2 && action.ValidID(id[:at])
}

func (r reader) symbol(dir string) string {
	if !r.f.given("symbol") {
		return ""
	}
	var id string
	if r.f.into("symbol", &id) != nil {
		r.skip("symbol", errNotText.Error())
		return ""
	}
	if !action.ValidID(id) {
		r.m.badIcon(r.p, symbolsFolder+"/"+short(id)+".png", "has an invalid id")
		return ""
	}
	name := symbolsFolder + "/" + id + ".png"
	icons := r.m.iconsOf(r.p)
	if _, isThere := icons.symbols[id]; !isThere {
		r.m.badIcon(r.p, name, "cannot be read")
		return ""
	}
	ok, checked := icons.usableSymbols[id]
	if !checked {
		_, err := r.m.loadIcon(r.p, dir, name)
		ok = err == nil
		if !errors.Is(err, errUnreadIcon) {
			icons.usableSymbols[id] = ok
		}
	}
	if !ok {
		return ""
	}
	return id
}

func (m *Manager) badIcon(p *plug, name, why string) {
	m.logOnce(p, "icon "+name, fmt.Sprintf("%s %s; the icon is left out", name, why))
}

func (m *Manager) Icon(plugin, id, kind string) (Icon, error) {
	m.mu.Lock()
	p := m.plugins[plugin]
	there := p != nil && p.offers != nil && p.offers.hasIcon(id, kind)
	dir := ""
	if there {
		dir = p.man.Dir
	}
	m.mu.Unlock()
	if !there {
		return Icon{}, ErrNoIcon
	}
	folder := symbolsFolder
	if kind == IconPicture {
		folder = picturesFolder
	}
	return m.loadIcon(p, dir, folder+"/"+id+".png")
}

func usableIcon(data []byte) bool {
	if len(data) > maxIconSize {
		return false
	}
	_, err := picture.DecodePNGWithin(data, maxIconSide)
	return err == nil
}

func (m *Manager) loadIcon(p *plug, dir, name string) (Icon, error) {
	dir = m.updateStore().IconDir(filepath.Base(dir), name, dir)
	data, err := readIcon(dir, name)
	if err != nil {
		m.badIcon(p, name, "cannot be read")
		return Icon{}, errUnreadIcon
	}
	if len(data) > maxIconSize {
		m.badIcon(p, name, "is larger than 1 MiB")
		return Icon{}, ErrBadIcon
	}
	img, err := picture.DecodePNGWithin(data, maxIconSide)
	switch {
	case errors.Is(err, picture.ErrTooLarge):
		m.badIcon(p, name, fmt.Sprintf("is larger than %d by %d pixels", maxIconSide, maxIconSide))
		return Icon{}, ErrBadIcon
	case err != nil:
		m.badIcon(p, name, "cannot be read as a PNG")
		return Icon{}, ErrBadIcon
	}
	return Icon{Data: data, Image: img}, nil
}

func (h *helloIn) hasIcon(id, kind string) bool {
	has := func(list []Named, is func(Named) bool) bool {
		for _, n := range list {
			if n.ID == id && is(n) {
				return true
			}
		}
		return false
	}
	switch kind {
	case IconPicture:
		return has(h.Actions, func(n Named) bool { return n.Picture })
	case IconSymbol:
		symbol := func(n Named) bool { return n.Symbol }
		return has(h.Values, symbol) || has(h.Actions, symbol) || has(h.Signals, symbol)
	}
	return false
}

func readIcon(dir, name string) ([]byte, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	fi, err := root.Stat(name)
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, fs.ErrInvalid
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, maxIconSize+1))
}
