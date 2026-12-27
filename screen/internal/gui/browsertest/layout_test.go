// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"encoding/base64"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

var pictures = flag.String("pictures", "", "the folder to write a picture of every layout case to")

type fault struct {
	Kind string  `json:"kind"`
	What string  `json:"what"`
	Text string  `json:"text"`
	By   float64 `json:"by"`
}

func (f fault) String() string {
	return fmt.Sprintf("%s: %s by %v px, %q", f.Kind, f.What, f.By, f.Text)
}

func (p *page) resize(width, height int) {
	p.t.Helper()
	p.size(width, height)
	p.forward(time.Second)
}

func (p *page) size(width, height int) {
	p.t.Helper()
	p.do("Emulation.setDeviceMetricsOverride", object{"width": width, "height": height, "deviceScaleFactor": 1, "mobile": false})
	p.drawn()
}

func (p *page) lookAtAll() {
	p.t.Helper()
	var is struct{ Width, Height, More int }
	p.js(`({ width: innerWidth, height: innerHeight, more: Math.max.apply(null, ["main", "nav"].map(function (id) {
		var n = document.getElementById(id);
		return n.scrollHeight - n.clientHeight;
	})) })`, &is)
	if is.More > 0 {
		p.resize(is.Width, is.Height+is.More)
		p.size(is.Width, is.Height)
	}
}

func (p *page) drawn() {
	p.t.Helper()
	p.js(`document.fonts.ready.then(function () {
		return new Promise(function (r) { requestAnimationFrame(function () { requestAnimationFrame(function () { r(0); }); }); });
	})`, nil)
}

func (p *page) layout(t *testing.T, name string) {
	t.Helper()
	p.drawn()
	var got struct {
		Items  int     `json:"items"`
		Faults []fault `json:"faults"`
		Marked []any   `json:"marked"`
	}
	p.js("testLayout.faults()", &got)
	if got.Items < 4 {
		t.Errorf("only %d texts and controls were measured", got.Items)
	}
	kind := " known"
	for _, f := range got.Faults {
		if !isKnown(name, f) {
			kind = " fault"
			t.Errorf("%s", f)
		}
	}
	if p.track != nil {
		p.lookAtAll()
		return
	}
	if *pictures == "" {
		return
	}
	p.picture(t, name)
	if len(got.Faults) > 0 {
		p.js("testLayout.show("+text(t, got.Marked)+")", nil)
		p.picture(t, name+kind)
		p.js("testLayout.unshow()", nil)
	}
}

var notInAName = regexp.MustCompile(`[^A-Za-z0-9]+`)

func (p *page) capture() []byte {
	p.t.Helper()
	var shot struct {
		Data string `json:"data"`
	}
	if err := p.pipe.call(p.session, "Page.captureScreenshot", object{"format": "png"}, &shot); err != nil {
		p.t.Fatal(err)
	}
	data, err := base64.StdEncoding.DecodeString(shot.Data)
	if err != nil {
		p.t.Fatal(err)
	}
	return data
}

func (p *page) picture(t *testing.T, name string) {
	t.Helper()
	data := p.capture()
	if err := os.MkdirAll(*pictures, 0o755); err != nil {
		t.Fatal(err)
	}
	file := strings.Trim(notInAName.ReplaceAllString(name, "-"), "-") + ".png"
	if err := os.WriteFile(filepath.Join(*pictures, file), data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func (p *page) layoutInEverySize(name string) {
	p.t.Helper()
	for _, size := range sizes {
		p.run(fmt.Sprint(size.width), func(t *testing.T) {
			p.resize(size.width, size.height)
			p.layout(t, fmt.Sprintf("%s %d", name, size.width))
		})
	}
}

func TestLayoutOfEveryPageAndTab(t *testing.T) {
	alongside(t)
	for _, theme := range themes {
		t.Run(theme, func(t *testing.T) {
			p := open(t, screen{theme: theme, named: true, setup: changes(t, "status words")})
			for _, at := range window {
				p.run(at.page, func(t *testing.T) {
					p.visitTab(at.page, "")
					if len(at.tabs) == 0 {
						p.layoutInEverySize(at.page + " " + theme)
					}
					for _, tab := range at.tabs {
						p.click(keyed("tab:" + tab))
						p.forward(time.Second)
						p.layoutInEverySize(at.page + " " + tab + " " + theme)
					}
				})
			}
		})
	}
}

func TestLayoutFaultsAreSeen(t *testing.T) {
	const (
		card    = `document.querySelector("#main .section")`
		heading = `document.querySelector("#main .section > h2")`
		list    = `document.querySelector("#gp-program")`
		noHover = `window.addEventListener("mouseover", function (e) { e.stopImmediatePropagation(); }, true), `
	)
	each(t, map[string]struct{ script, want string }{
		"nothing":            {`0`, ""},
		"a long word":        {heading + `.style.whiteSpace = "nowrap", ` + heading + `.textContent = "W".repeat(90)`, "sticks out: "},
		"a fixed width":      {heading + `.style.width = "900px"`, ""},
		"a wide control":     {`document.querySelector("#gp-name").style.cssText = "width: 1200px; max-width: none"`, "sticks out: "},
		"a low box":          {card + `.style.height = "40px"`, "sticks out below: "},
		"cut":                {heading + `.style.cssText = "overflow: hidden; white-space: nowrap; width: 20px"`, "is cut: "},
		"cut with an ending": {heading + `.style.cssText = "overflow: hidden; white-space: nowrap; width: 20px; text-overflow: ellipsis"`, "is cut without its text on hover: "},
		"cut and on hover":   {heading + `.style.cssText = "overflow: hidden; white-space: nowrap; width: 20px; text-overflow: ellipsis", ` + heading + `.title = ` + heading + `.textContent`, ""},
		"cut below":          {card + `.style.cssText = "height: 40px; overflow: hidden"`, "is cut below: "},
		"text over a field":  {heading + `.style.cssText = "margin-bottom: -40px"`, "overlaps: "},
		"beyond the page":    {card + `.style.cssText = "max-width: none; width: 1400px"`, "is too wide: "},
		"magnified":          {heading + `.style.cssText = "transform: scale(1.5, 3); transform-origin: 0 0"`, ""},
		"over the sidebar":   {card + `.style.cssText = "margin-left: -200px"`, "sticks out: "},
		"list cut":           {list + `.style.cssText = "max-width: 60px; text-overflow: clip"`, "is cut: "},
		"list and on hover":  {list + `.style.cssText = "max-width: 60px"`, ""},
		"list not on hover":  {noHover + list + `.style.cssText = "max-width: 60px"`, "is cut without its text on hover: "},
		"list cut below":     {list + `.style.cssText = "min-height: 0; height: 12px"`, "is cut below: "},
	}, func(t *testing.T, c struct{ script, want string }) {
		p := open(t, screen{})
		p.visitTab("game:profiles/space-trader.toml", "")
		p.js(c.script+", 0", nil)
		p.drawn()
		var got struct{ Faults []fault }
		p.js("testLayout.faults()", &got)
		all := fmt.Sprint(got.Faults)
		if c.want == "" && len(got.Faults) > 0 || !strings.Contains(all, c.want) {
			t.Errorf("found %s, want %q", all, c.want)
		}
	})
}
