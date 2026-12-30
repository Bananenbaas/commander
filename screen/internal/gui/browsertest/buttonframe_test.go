// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
	"testing"
)

func init() {
	comparedTests = append(comparedTests, TestFrameAroundTheChosenButton, TestFrameInTheDialogOfPlaces, TestLinesAroundAButtonStayApart, TestFrameByKeyboardInALowWindow, TestContrastOfTheFrame)
}

const (
	framed        = "..###...."
	framedFocused = "..###.**."
	framedBeside  = "..###.~~~"
	gapOfPlaces   = 8
)

func (p *page) around(selector string) string {
	p.t.Helper()
	p.drawn()
	img, err := pixels(p.capture())
	if err != nil {
		p.t.Fatal(err)
	}
	var colors map[string]string
	p.js(`(function (n) {
		var s = getComputedStyle(n);
		return { "#": s.getPropertyValue("--frame"), "k": s.getPropertyValue("--keyboard") || s.getPropertyValue("--focus"), "*": s.getPropertyValue("--focus"), "r": s.getPropertyValue("--bad"), ".": s.getPropertyValue(n.closest("dialog") ? "--bg-raised" : "--bg") };
	}(document.querySelector(`+text(p.t, selector)+`)))`, &colors)
	names := map[color.RGBA]string{}
	for _, name := range []string{"k", "*", "r", ".", "#"} {
		c := color.RGBA{A: 255}
		if _, err := fmt.Sscanf(strings.TrimSpace(colors[name]), "#%02x%02x%02x", &c.R, &c.G, &c.B); err != nil {
			p.t.Fatalf("the color of %q is %q: %v", name, colors[name], err)
		}
		names[c] = name
	}
	at := p.side(selector)
	box := image.Rect(int(math.Round(at.Left)), int(math.Round(at.Top)), int(math.Round(at.Right)), int(math.Round(at.Bottom)))
	var out strings.Builder
	for away := range gapOfPlaces + 1 {
		out.WriteString(ringOf(img, box.Inset(-away), names))
	}
	return out.String()
}

func ringOf(img *image.RGBA, r image.Rectangle, names map[color.RGBA]string) string {
	first := img.RGBAAt(r.Min.X, r.Min.Y)
	for x := r.Min.X; x < r.Max.X; x++ {
		if img.RGBAAt(x, r.Min.Y) != first || img.RGBAAt(x, r.Max.Y-1) != first {
			return "~"
		}
	}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		if img.RGBAAt(r.Min.X, y) != first || img.RGBAAt(r.Max.X-1, y) != first {
			return "~"
		}
	}
	if name := names[first]; name != "" {
		return name
	}
	return "-"
}

func (p *page) unfocused(selector string) {
	p.t.Helper()
	p.js(`document.querySelector(`+text(p.t, selector)+`).scrollIntoView({ block: "center" }), document.activeElement.blur(), 0`, nil)
}

func inTheme(theme, want string) string {
	if theme == "light" {
		return strings.ReplaceAll(want, "*", "#")
	}
	return strings.ReplaceAll(want, "k", "*")
}

var frameSizes = []struct{ width, height int }{{1150, 950}, {900, 600}}

func TestFrameAroundTheChosenButton(t *testing.T) {
	alongside(t)
	for _, theme := range themes {
		for _, on := range buttonPages {
			t.Run(on.name+" "+theme, func(t *testing.T) {
				t.Parallel()
				p := open(t, screen{theme: theme})
				p.buttonPage(on.name, on.page, on.tab)
				for _, size := range frameSizes {
					p.resize(size.width, size.height)
					for _, place := range []string{"place:0", on.full, on.empty, "place:11"} {
						p.choose(keyed(place))
						p.unfocused(keyed(place))
						p.pointAway()
						same(t, fmt.Sprintf("from the edge of %s outward, %d wide", place, size.width), p.around(keyed(place)), framed)
						p.hover(keyed(place))
						same(t, fmt.Sprintf("the same under the pointer, %s, %d wide", place, size.width), p.around(keyed(place)), framed)
					}
				}
			})
		}
	}
}

func TestFrameInTheDialogOfPlaces(t *testing.T) {
	alongside(t)
	for _, theme := range themes {
		for _, on := range buttonPages[:2] {
			for name, how := range byName(map[string]string{"copy": copyButton, "move": moveButton}) {
				t.Run(name+" "+on.name+" "+theme, func(t *testing.T) {
					t.Parallel()
					p := open(t, screen{theme: theme})
					p.buttonPage(on.name, on.page, on.tab)
					for _, place := range []int{0, 2} {
						clicking(at(place), how)(p)
						for _, size := range frameSizes {
							p.resize(size.width, size.height)
							p.pointAway()
							same(t, fmt.Sprintf("from the edge of place %d outward, %d wide", place, size.width), p.around(goal(place)), framed)
						}
						clicking(targetCancel)(p)
					}
				})
			}
		}
	}
}

func TestLinesAroundAButtonStayApart(t *testing.T) {
	alongside(t)
	fails := object{"file": "save.failed", "change": object{"errors": []object{{"page": 1, "position": 2, "field": "action", "step": 0, "message": "Add the keys for this step."}}}}
	flag := func(p *page) {
		p.deleteAt(1)
		p.next("saveDeviceProfile", fails)
		clicking(saveButton)(p)
		same(p.t, "the place with a mark", p.flagged(), "place:2")
	}
	during := func(from, to, look int, want string) func(*page, string) {
		return func(p *page, theme string) {
			p.dragAndDrop(at(from), at(to), func() {
				same(p.t, "from the edge outward during the drag", p.around(at(look)), inTheme(theme, want))
			})
		}
	}
	after := func(look int, want string, do func(*page)) func(*page, string) {
		return func(p *page, theme string) {
			do(p)
			p.pointAway()
			same(p.t, "from the edge outward", p.around(at(look)), inTheme(theme, want))
		}
	}
	cases := map[string]func(*page, string){
		"chosen with the focus":        after(1, framedFocused, func(p *page) { p.setFocus(at(0)); p.press("ArrowRight", 0) }),
		"the focus alone":              after(2, "-.kk.....", func(p *page) { p.press("Tab", 0); p.setFocus(at(2)) }),
		"the focus beside the chosen":  after(0, framedBeside, func(p *page) { p.press("Tab", 0); p.setFocus(at(1)) }),
		"flagged":                      after(2, "r........", func(p *page) { flag(p); clicking(at(0))(p) }),
		"flagged and chosen":           after(2, "r.###....", func(p *page) { flag(p); clicking(at(2))(p) }),
		"landed and chosen":            after(4, framedFocused, func(p *page) { p.dragAndDrop(at(0), at(4), still) }),
		"landed beside the chosen":     after(0, framedBeside, func(p *page) { p.deleteAt(1); clicking(at(0))(p); p.dragWith(withCtrl, at(2), at(1), still) }),
		"a drop target":                during(4, 2, 2, "~.~~....."),
		"a drop target that is chosen": during(4, 0, 0, "~.~~....."),
		"a drop target beside it":      during(4, 1, 0, framedBeside),
		"dragged and chosen":           during(0, 8, 0, "..---...."),
	}
	for name, check := range byName(cases) {
		for _, theme := range themes {
			for _, on := range buttonPages[:2] {
				t.Run(name+" "+on.name+" "+theme, func(t *testing.T) {
					t.Parallel()
					p := open(t, screen{theme: theme, width: 1150, height: 950})
					p.buttonPage(on.name, on.page, on.tab)
					clicking(at(0))(p)
					check(p, theme)
				})
			}
		}
	}
}

func TestFrameByKeyboardInALowWindow(t *testing.T) {
	alongside(t)
	for _, on := range buttonPages {
		t.Run(on.name, func(t *testing.T) {
			t.Parallel()
			p := open(t, screen{width: 900, height: 600})
			p.buttonPage(on.name, on.page, on.tab)
			for _, height := range []int{600, 540, 500, 460, 420} {
				p.resize(900, height)
				p.setFocus(at(0))
				for _, key := range []string{"ArrowDown", "ArrowDown", "ArrowDown", "ArrowUp", "ArrowUp", "ArrowUp"} {
					p.press(key, 0)
					now := keyed(p.seen().Focus)
					same(t, fmt.Sprintf("from the edge of %s outward, %d high", now, height), p.around(now), framedFocused)
				}
			}
		})
	}
}

func TestContrastOfTheFrame(t *testing.T) {
	alongside(t)
	for _, theme := range themes {
		t.Run(theme, func(t *testing.T) {
			p := open(t, screen{theme: theme, width: 1150, height: 950})
			p.contrastAround("the frame on the page", at(0), "--frame", "--bg")
			p.contrastAround("the focus on the page", at(0), "--focus", "--bg")
			p.contrastAround("the edge of an error on the page", at(0), "--bad", "--bg")
			clicking(moveButton)(p)
			p.contrastAround("the frame in the dialog", goal(0), "--frame", "--bg-raised")
			p.contrastAround("the focus in the dialog", goal(0), "--focus", "--bg-raised")
		})
	}
}

func (p *page) contrastAround(what, selector, front, back string) {
	p.t.Helper()
	var is float64
	p.js(`(function (s) {
		function light(name) {
			return s.getPropertyValue(name).trim().match(/[0-9a-f]{2}/gi).map(function (h) {
				var v = parseInt(h, 16) / 255;
				return v <= 0.04045 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4);
			}).reduce(function (sum, v, i) { return sum + v * [0.2126, 0.7152, 0.0722][i]; }, 0);
		}
		var a = light(`+text(p.t, front)+`), b = light(`+text(p.t, back)+`);
		return (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05);
	}(getComputedStyle(document.querySelector(`+text(p.t, selector)+`))))`, &is)
	p.t.Logf("%s: %.2f", what, is)
	if is < 3 {
		p.t.Errorf("%s has a contrast of %.2f, want 3", what, is)
	}
}
