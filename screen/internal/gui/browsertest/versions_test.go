// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"slices"
	"strings"
	"testing"
	"time"
)

func appended(rule string) func(string) string {
	return func(css string) string { return css + "\n" + rule + "\n" }
}

func replaced(old, with string) func(string) string {
	return func(s string) string { return strings.ReplaceAll(s, old, with) }
}

func (d *differences) lines() (out []string) {
	for _, one := range d.shown() {
		out = append(out, one.kind+": "+one.what)
	}
	slices.Sort(out)
	return out
}

func TestTwoVersionsAreCompared(t *testing.T) {
	const label = `aria-label="Pages"`
	is := working(t)
	each(t, map[string]struct {
		changes map[string]func(string) string
		want    []string
	}{
		"the same twice": {nil, nil},
		"an edge and a label": {map[string]func(string) string{
			"app.css":    appended(".foot-version { position: relative; left: 1px; }"),
			"index.html": replaced(label, `aria-label="All pages"`),
		}, []string{
			"elements: aria-label of nav#nav was \"Pages\", is \"All pages\"",
			"picture: span.foot-version in div#foot",
		}},
		"below the picture": {map[string]func(string) string{
			"app.css": appended(".gacts { position: relative; left: 1px; }"),
		}, []string{"picture: div.row.gacts in main#main"}},
	}, func(t *testing.T, c struct {
		changes map[string]func(string) string
		want    []string
	}) {
		both := newComparison(t, is, is.with(c.changes))
		both.run(t, func(t *testing.T) {
			p := open(t, screen{width: 1440, height: 500})
			p.visitTab(aGame, "")
			p.lookAtAll()
			p.visitTab("settings", "Settings:devices")
			p.click(keyed("device:kb7"))
			p.forward(time.Second)
		})
		same(t, "the differences", both.found.lines(), c.want)
		if shown := both.found.shown(); len(c.want) == 1 && len(shown) == 1 {
			same(t, "the times it was seen", shown[0].times, 1)
		}
	})
}

func TestCallsAreCompared(t *testing.T) {
	list := func(calls ...string) (out []made) {
		for _, c := range calls {
			name, args, _ := strings.Cut(c, " ")
			out = append(out, made{Call: name, Args: json.RawMessage(args)})
		}
		return out
	}
	why := knownCallOrder[0].why
	for name, c := range byName(map[string]struct {
		before, after []made
		want          string
		known         []string
	}{
		"the same":           {list("state 1", "settings 2"), list("state 1", "settings 2"), "", nil},
		"another content":    {list("state 1"), list("state 2"), `"state 2" goes out instead of "state 1"`, nil},
		"another order":      {list("state 1", "settings 2"), list("settings 2", "state 1"), `"settings 2" goes out instead of "state 1"`, nil},
		"one less":           {list("state 1", "settings 2"), list("state 1"), `"settings 2" does not go out`, nil},
		"one more":           {list("state 1"), list("state 1", "settings 2"), `"settings 2" goes out as well`, nil},
		"fewer heights":      {list("__height 5", "state 1", "__height 7"), list("state 1", "__height 7"), "", nil},
		"another height":     {list("state 1", "__height 7"), list("state 1", "__height 8"), "the last height asked was 7, is 8", nil},
		"the known order":    {list("a 1", "gameProfile 1", "b 1", "defaults 1", "c 1"), list("a 1", "defaults 1", "gameProfile 1", "b 1", "c 1"), "", []string{why}},
		"known, then a loss": {list("gameProfile 1", "defaults 1", "c 1"), list("defaults 1", "gameProfile 1"), `"c 1" does not go out`, []string{why}},
		"the other way":      {list("defaults 1", "gameProfile 1"), list("gameProfile 1", "defaults 1"), `"gameProfile 1" goes out instead of "defaults 1"`, nil},
		"past another call":  {list("b 1", "defaults 1"), list("defaults 1", "b 1"), `"defaults 1" goes out instead of "b 1"`, nil},
	}) {
		t.Run(name, func(t *testing.T) {
			what, known := compareCalls(c.before, c.after)
			same(t, "the difference", what, c.want)
			same(t, "what is known", known, c.known)
		})
	}
}

func lookOf(t *testing.T, focus string, body *part) look {
	t.Helper()
	var boxes [][4]int
	var count func(e *part)
	count = func(e *part) {
		if e.Tag != "" {
			boxes = append(boxes, [4]int{e.box.Min.X, e.box.Min.Y, e.box.Max.X, e.box.Max.Y})
		}
		for _, c := range e.Parts {
			count(c)
		}
	}
	count(body)
	return look{view: json.RawMessage(text(t, view{Page: map[string]string{"lang": "en"}, Body: body, Boxes: boxes, Focus: focus}))}
}

func element(tag, id, label string, parts ...*part) *part {
	attrs := map[string]string{}
	if id != "" {
		attrs["id"] = id
	}
	if label != "" {
		attrs["aria-label"] = label
	}
	return &part{Tag: tag, Attrs: attrs, Parts: parts}
}

func TestElementsAreCompared(t *testing.T) {
	words := func(s string) *part { return &part{Text: s} }
	save, discard := element("button", "save", ""), element("button", "discard", "")
	before := lookOf(t, "1", element("body", "", "", save, discard, element("p", "", "", words("Saved"))))
	for name, c := range byName(map[string]struct {
		focus string
		parts []*part
		want  []string
	}{
		"the same":      {"1", []*part{save, discard, element("p", "", "", words("Saved"))}, nil},
		"another focus": {"2", []*part{save, discard, element("p", "", "", words("Saved"))}, []string{"focus: button#discard has it instead of button#save"}},
		"another text":  {"1", []*part{save, discard, element("p", "", "", words("Kept"))}, []string{`elements: the text of p was "Saved", is "Kept"`}},
		"a label":       {"1", []*part{element("button", "save", "Save"), discard, element("p", "", "", words("Saved"))}, []string{`elements: button#save got aria-label="Save"`}},
		"another id":    {"1", []*part{save, element("button", "drop", ""), element("p", "", "", words("Saved"))}, []string{`elements: id of button#drop was "discard", is "drop"`}},
		"one gone":      {"1", []*part{save, element("p", "", "", words("Saved"))}, []string{"elements: button#discard is gone from body"}},
		"one new":       {"1", []*part{save, element("span", "", ""), discard, element("p", "", "", words("Saved"))}, []string{"elements: span is new in body"}},
		"another order": {"2", []*part{discard, save, element("p", "", "", words("Saved"))}, []string{"elements: button#save is gone from body", "elements: button#save is new in body"}},
	}) {
		t.Run(name, func(t *testing.T) {
			d := &differences{}
			for range 2 {
				if err := d.compare("here", before, lookOf(t, c.focus, element("body", "", "", c.parts...))); err != nil {
					t.Fatal(err)
				}
			}
			same(t, "the differences", d.lines(), c.want)
			for _, one := range d.list {
				same(t, "the times of "+one.what, one.times, 2)
			}
		})
	}
}

func TestFocusIsCompared(t *testing.T) {
	place := func() *part { return &part{Tag: "button", Attrs: map[string]string{"class": "bplace"}} }
	panel := func(places ...*part) *part { return element("body", "", "", element("div", "tabpanel", "", places...)) }
	for name, c := range byName(map[string]struct {
		was, is       string
		before, after *part
		want          []string
	}{
		"the same":           {"3", "3", panel(place(), place()), panel(place(), place()), nil},
		"another one alike":  {"2", "3", panel(place(), place()), panel(place(), place()), []string{"focus: another button.bplace in div#tabpanel has it, number 2 instead of number 1"}},
		"nothing anymore":    {"2", "", panel(place()), panel(place()), []string{"focus: nothing has it instead of button.bplace in div#tabpanel"}},
		"nothing before":     {"", "2", panel(place()), panel(place()), []string{"focus: button.bplace in div#tabpanel has it instead of nothing"}},
		"moved by a new one": {"2", "3", panel(place()), panel(element("p", "", ""), place()), []string{"elements: p is new in div#tabpanel"}},
		"another id": {"2", "2", panel(element("button", "save", "")), panel(element("button", "keep", "")),
			[]string{`elements: id of button#keep in div#tabpanel was "save", is "keep"`}},
	}) {
		t.Run(name, func(t *testing.T) {
			d := &differences{}
			if err := d.compare("here", lookOf(t, c.was, c.before), lookOf(t, c.is, c.after)); err != nil {
				t.Fatal(err)
			}
			same(t, "the differences", d.lines(), c.want)
		})
	}
}

func TestFocusOnAnotherPlaceIsSeen(t *testing.T) {
	is := working(t)
	both := newComparison(t, is, is.with(map[string]func(string) string{"app.js": appended(`
document.addEventListener("click", function (e) {
  var place = e.target.closest(".bplace");
  if (place) {
    var all = Array.from(document.querySelectorAll(".bplace:not(.empty)"));
    all[all.indexOf(place) + 1].focus();
  }
});`)}))
	both.run(t, func(t *testing.T) {
		p := open(t, screen{})
		p.click(".bplace:not(.empty)")
		p.forward(time.Second)
	})
	same(t, "the differences", both.found.lines(), []string{"focus: button[data-key=place:1] in div#tabpanel has it instead of button[data-key=place:0] in div#tabpanel"})
}

func TestPlacesOutOfSightAreCompared(t *testing.T) {
	at := func(x int) *part {
		inner, outer := element("p", "", ""), element("div", "list", "")
		inner.box, outer.box = image.Rect(x, 0, x+10, 10), image.Rect(x, 0, x+20, 20)
		outer.Parts = []*part{inner}
		return element("body", "", "", outer)
	}
	d := &differences{}
	if err := d.compare("here", lookOf(t, "", at(0)), lookOf(t, "", at(1))); err != nil {
		t.Fatal(err)
	}
	same(t, "the differences", d.lines(), []string{"place: div#list"})
	d.add("picture", "div#list", "there", "", nil)
	same(t, "the differences once a picture shows it", d.lines(), []string{"picture: div#list"})
}

func TestPicturesAreCompared(t *testing.T) {
	picture := func(width int, dots ...image.Point) []byte {
		img := image.NewRGBA(image.Rect(0, 0, width, 40))
		draw.Draw(img, img.Rect, image.White, image.Point{}, draw.Src)
		for _, at := range dots {
			img.Set(at.X, at.Y, color.Black)
		}
		var out bytes.Buffer
		if err := png.Encode(&out, img); err != nil {
			t.Fatal(err)
		}
		return out.Bytes()
	}
	for name, c := range byName(map[string]struct {
		after []byte
		want  []image.Rectangle
	}{
		"the same":     {picture(100), nil},
		"one pixel":    {picture(100, image.Pt(99, 39)), []image.Rectangle{image.Rect(99, 39, 100, 40)}},
		"close by":     {picture(100, image.Pt(7, 7), image.Pt(8, 8)), []image.Rectangle{image.Rect(7, 7, 9, 9)}},
		"far apart":    {picture(100, image.Pt(0, 0), image.Pt(50, 0)), []image.Rectangle{image.Rect(0, 0, 1, 1), image.Rect(50, 0, 51, 1)}},
		"another size": {picture(120), []image.Rectangle{image.Rect(0, 0, 120, 40)}},
	}) {
		t.Run(name, func(t *testing.T) {
			got, err := changedRegions(picture(100), c.after)
			if err != nil {
				t.Fatal(err)
			}
			same(t, "the regions", got, c.want)
		})
	}
}
