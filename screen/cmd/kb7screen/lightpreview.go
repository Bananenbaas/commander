// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"fmt"
	"image"
	"image/color"
	"image/color/palette"
	"image/gif"
	"io"
	"math"
	"os"
	"path/filepath"

	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/light"
	"github.com/Bananenbaas/commander/screen/internal/proto"
)

const (
	lightDelay  = 5
	lightCell   = 40
	lightSquare = 34
	lightRound  = 3
	lightMargin = 30
)

var lightBoard = color.RGBA{R: 0x1A, G: 0x1A, B: 0x1A, A: 0xFF}

type lightCanvas struct {
	minX, minY float64
	w, h       int
}

func newLightCanvas() lightCanvas {
	first := true
	var minX, minY, maxX, maxY float64
	for i := 0; i < light.NumLEDs; i++ {
		pt, ok := light.Pos(i)
		if !ok {
			continue
		}
		if first {
			minX, minY, maxX, maxY = pt.X, pt.Y, pt.X, pt.Y
			first = false
		}
		minX, maxX = math.Min(minX, pt.X), math.Max(maxX, pt.X)
		minY, maxY = math.Min(minY, pt.Y), math.Max(maxY, pt.Y)
	}
	return lightCanvas{
		minX: minX, minY: minY,
		w: int(math.Ceil((maxX-minX)*lightCell)) + 2*lightMargin,
		h: int(math.Ceil((maxY-minY)*lightCell)) + 2*lightMargin,
	}
}

func (c lightCanvas) pixel(pt light.Point) (x, y int) {
	return lightMargin + int(math.Round((pt.X-c.minX)*lightCell)),
		lightMargin + int(math.Round((pt.Y-c.minY)*lightCell))
}

func doLightPreview(c command, stdout io.Writer) error {
	cfg, err := layout.LoadLayouts(c.config)
	if err != nil {
		return err
	}
	var stack *light.Stack
	for _, p := range cfg.Profiles {
		if int(p.Number) == c.profile {
			stack = p.Light
			break
		}
	}
	if stack == nil {
		return fmt.Errorf("profile %d has no [light] part in %s", c.profile, cfg.Dir)
	}
	out := c.out
	if out == "" {
		out = filepath.Join(cfg.Dir, "previews", fmt.Sprintf("light-%d.gif", c.profile))
	}
	g := renderLightGIF(byte(c.profile), stack)
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	if err := writeGIF(out, g); err != nil {
		return err
	}
	fmt.Fprintln(stdout, out)
	return nil
}

func renderLightGIF(p byte, stack *light.Stack) *gif.GIF {
	frames := light.Frames(stack)

	var leds []int
	for i := 0; i < light.NumLEDs; i++ {
		if _, ok := light.Pos(i); ok {
			leds = append(leds, i)
		}
	}
	cv := newLightCanvas()
	w, h := cv.w, cv.h

	var colors [][]color.RGBA
	for _, pl := range frames {
		cols := make([]color.RGBA, len(leds))
		for n, i := range leds {
			r, gr, b := ledColor(pl, i)
			cols[n] = color.RGBA{R: r, G: gr, B: b, A: 0xFF}
		}
		colors = append(colors, cols)
	}

	pal, index := lightPalette(colors)
	g := &gif.GIF{}
	for _, cols := range colors {
		frame := image.NewPaletted(image.Rect(0, 0, w, h), pal)
		bg := index(lightBoard)
		for k := range frame.Pix {
			frame.Pix[k] = bg
		}
		for n, i := range leds {
			pt, _ := light.Pos(i)
			cx, cy := cv.pixel(pt)
			fillSquare(frame, cx, cy, index(cols[n]))
		}
		g.Image = append(g.Image, frame)
		g.Delay = append(g.Delay, lightDelay)
	}
	return g
}

func lightPalette(frames [][]color.RGBA) (color.Palette, func(color.RGBA) uint8) {
	board := lightBoard
	seen := map[color.RGBA]uint8{board: 0}
	pal := color.Palette{board}
	exact := true
	for _, f := range frames {
		for _, c := range f {
			if _, ok := seen[c]; ok {
				continue
			}
			if len(pal) == 256 {
				exact = false
				break
			}
			seen[c] = uint8(len(pal))
			pal = append(pal, c)
		}
		if !exact {
			break
		}
	}
	if exact {
		return pal, func(c color.RGBA) uint8 { return seen[c] }
	}
	plan9 := color.Palette(palette.Plan9)
	cache := map[color.RGBA]uint8{}
	return plan9, func(c color.RGBA) uint8 {
		if i, ok := cache[c]; ok {
			return i
		}
		i := uint8(plan9.Index(c))
		cache[c] = i
		return i
	}
}

func ledColor(pl *proto.LightPayload, i int) (r, g, b byte) {
	base := i/16*48 + i%16
	return pl[base], pl[base+16], pl[base+32]
}

func fillSquare(img *image.Paletted, cx, cy int, c uint8) {
	half := lightSquare / 2
	for y := 0; y < lightSquare; y++ {
		for x := 0; x < lightSquare; x++ {
			dx := max(lightRound-x, x-(lightSquare-1-lightRound), 0)
			dy := max(lightRound-y, y-(lightSquare-1-lightRound), 0)
			if dx*dx+dy*dy > lightRound*lightRound {
				continue
			}
			img.SetColorIndex(cx-half+x, cy-half+y, c)
		}
	}
}

func writeGIF(path string, g *gif.GIF) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".light-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	err = gif.EncodeAll(f, g)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}
