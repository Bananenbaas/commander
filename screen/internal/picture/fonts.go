// SPDX-License-Identifier: GPL-2.0-or-later

package picture

import (
	"embed"
	"errors"
	"os"
	"sync"
	"time"

	"golang.org/x/image/font/opentype"
)

// Source: Barlow Condensed, Orbitron, Rajdhani and Share Tech Mono (SIL Open Font License, texts in fonts/)
//
//go:embed fonts/*.ttf
var fontFiles embed.FS

const DefaultFont = "Barlow Condensed SemiBold"

var builtins = []struct{ name, file string }{
	{DefaultFont, "fonts/BarlowCondensed-SemiBold.ttf"},
	{"Orbitron", "fonts/Orbitron[wght].ttf"},
	{"Rajdhani SemiBold", "fonts/Rajdhani-SemiBold.ttf"},
	{"Share Tech Mono", "fonts/ShareTechMono-Regular.ttf"},
}

func Fonts() []string {
	out := make([]string, len(builtins))
	for i, b := range builtins {
		out[i] = b.name
	}
	return out
}

func IsBuiltinFont(name string) bool {
	for _, b := range builtins {
		if b.name == name {
			return true
		}
	}
	return false
}

var ErrBadFont = errors.New("Could not use this font file.")

const MaxFontSize = 20 << 20

var (
	fontMu    sync.Mutex
	builtinOf = map[string]*opentype.Font{}
	fileFonts = map[string]fileFont{}
)

type fileFont struct {
	size int64
	mod  time.Time
	f    *opentype.Font
}

func LoadFont(spec string) (*opentype.Font, error) {
	if spec == "" {
		spec = DefaultFont
	}
	fontMu.Lock()
	defer fontMu.Unlock()
	for _, b := range builtins {
		if b.name != spec {
			continue
		}
		if f, ok := builtinOf[spec]; ok {
			return f, nil
		}
		data, err := fontFiles.ReadFile(b.file)
		if err != nil {
			return nil, err
		}
		f, err := opentype.Parse(data)
		if err != nil {
			return nil, err
		}
		builtinOf[spec] = f
		return f, nil
	}
	fi, err := os.Stat(spec)
	if err != nil || fi.IsDir() || fi.Size() > MaxFontSize {
		return nil, ErrBadFont
	}
	if c, ok := fileFonts[spec]; ok && c.size == fi.Size() && c.mod.Equal(fi.ModTime()) {
		return c.f, nil
	}
	data, err := ReadFile(spec, MaxFontSize)
	if err != nil {
		return nil, ErrBadFont
	}
	f, err := ParseFont(data)
	if err != nil {
		return nil, err
	}
	fileFonts[spec] = fileFont{size: fi.Size(), mod: fi.ModTime(), f: f}
	return f, nil
}

func ParseFont(data []byte) (*opentype.Font, error) {
	if len(data) > MaxFontSize {
		return nil, ErrBadFont
	}
	f, err := opentype.Parse(data)
	if err != nil {
		return nil, ErrBadFont
	}
	face, err := newFace(f, maxTitle)
	if err != nil {
		return nil, ErrBadFont
	}
	defer face.Close()
	if face.Metrics().Height <= 0 {
		return nil, ErrBadFont
	}
	return f, nil
}
