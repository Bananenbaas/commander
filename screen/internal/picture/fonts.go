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

// The built-in fonts, each under the SIL Open Font License with its text
// next to it in fonts/ (Barlow Condensed's is OFL.txt).
//
//go:embed fonts/*.ttf
var fontFiles embed.FS

// DefaultFont is the font of a title that names none.
const DefaultFont = "Barlow Condensed SemiBold"

// builtins are the built-in fonts by name, in the order the editor lists
// them. Orbitron is a variable font; its default instance is drawn.
var builtins = []struct{ name, file string }{
	{DefaultFont, "fonts/BarlowCondensed-SemiBold.ttf"},
	{"Orbitron", "fonts/Orbitron[wght].ttf"},
	{"Rajdhani SemiBold", "fonts/Rajdhani-SemiBold.ttf"},
	{"Share Tech Mono", "fonts/ShareTechMono-Regular.ttf"},
}

// Fonts returns the names of the built-in fonts, DefaultFont first.
func Fonts() []string {
	out := make([]string, len(builtins))
	for i, b := range builtins {
		out[i] = b.name
	}
	return out
}

// IsBuiltinFont reports whether name is the name of a built-in font.
func IsBuiltinFont(name string) bool {
	for _, b := range builtins {
		if b.name == name {
			return true
		}
	}
	return false
}

// ErrBadFont is the error for a font file that cannot be drawn with. Its
// text is the one the player reads.
var ErrBadFont = errors.New("Could not use this font file.")

// MaxFontSize is the largest font file Commander takes.
const MaxFontSize = 20 << 20

var (
	fontMu    sync.Mutex
	builtinOf = map[string]*opentype.Font{}
	fileFonts = map[string]fileFont{}
)

// fileFont is a font file as it was when it was read.
type fileFont struct {
	size int64
	mod  time.Time
	f    *opentype.Font
}

// LoadFont returns the font spec names: a built-in font's name, the
// absolute path of a font file, or "" for DefaultFont. A font file is read
// again when its size or time changed. A file that is not there, too large
// or not a font Commander can draw with gives ErrBadFont.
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
	data, err := os.ReadFile(spec)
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

// ParseFont reads the bytes of a font file (TrueType or OpenType) and makes
// sure a title can be drawn with it; anything else gives ErrBadFont.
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
