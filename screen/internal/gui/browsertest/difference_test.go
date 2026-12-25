// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"maps"
	"slices"
	"strings"
	"sync"
)

type difference struct {
	kind, what, first, detail string
	times                     int
	pictures                  *[2]look
}

type differences struct {
	mu    sync.Mutex
	list  []*difference
	known map[string]int
}

func (d *differences) add(kind, what, where, detail string, pictures *[2]look) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, one := range d.list {
		if one.kind == kind && one.what == what {
			one.times++
			return
		}
	}
	d.list = append(d.list, &difference{kind: kind, what: what, first: where, detail: detail, times: 1, pictures: pictures})
}

func (d *differences) addKnown(why string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.known[why]++
}

func (d *differences) shown() []*difference {
	return slices.DeleteFunc(slices.Clone(d.list), func(one *difference) bool {
		return one.kind == "place" && slices.ContainsFunc(d.list, func(other *difference) bool {
			return other.kind == "picture" && other.what == one.what
		})
	})
}

func (d *difference) String() string {
	out := fmt.Sprintf("%s: %s\n  seen %d times, first at %s", d.kind, d.what, d.times, d.first)
	if d.detail != "" {
		out += "\n  " + d.detail
	}
	return out
}

type part struct {
	Tag   string            `json:"tag"`
	Text  string            `json:"text"`
	Attrs map[string]string `json:"attrs"`
	Parts []*part           `json:"parts"`
	up    *part
	box   image.Rectangle
	order int
}

type view struct {
	Page  map[string]string `json:"page"`
	Body  *part             `json:"body"`
	Boxes [][4]int          `json:"boxes"`
	Focus string            `json:"focus"`
	all   []*part
}

func readView(raw json.RawMessage) (*view, error) {
	var v view
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, err
	}
	var walk func(e, up *part) error
	walk = func(e, up *part) error {
		e.up = up
		if e.Tag == "" {
			return nil
		}
		if e.order = len(v.all); e.order >= len(v.Boxes) {
			return fmt.Errorf("the page has more elements than boxes")
		}
		b := v.Boxes[e.order]
		e.box = image.Rect(b[0], b[1], b[2], b[3])
		v.all = append(v.all, e)
		for _, c := range e.Parts {
			if err := walk(c, e); err != nil {
				return err
			}
		}
		return nil
	}
	return &v, walk(v.Body, nil)
}

func (v *view) focused() *part {
	for _, e := range v.all {
		if fmt.Sprint(e.order) == v.Focus {
			return e
		}
	}
	return nil
}

func (v *view) number(e *part) int {
	n := 0
	for _, other := range v.all[:e.order+1] {
		if other.String() == e.String() {
			n++
		}
	}
	return n
}

func compareFocus(b, a *view, pairs map[*part]*part) string {
	was, is := b.focused(), a.focused()
	switch {
	case was == nil && is == nil:
		return ""
	case was == nil:
		return is.String() + " has it instead of nothing"
	case is == nil:
		return "nothing has it instead of " + was.String()
	case pairs[is] == was:
		return ""
	case is.String() != was.String():
		return is.String() + " has it instead of " + was.String()
	}
	stays := false
	for _, e := range pairs {
		stays = stays || e == was
	}
	if pairs[is] == nil && !stays {
		return ""
	}
	return fmt.Sprintf("another %s has it, number %d instead of number %d", is, a.number(is), b.number(was))
}

func outOfSight(a *view, pairs map[*part]*part) (out []string) {
	moved := func(e *part) bool { return e != nil && pairs[e] != nil && pairs[e].box != e.box }
	for _, e := range a.all {
		if moved(e) && !moved(e.up) {
			out = append(out, e.String())
		}
	}
	return out
}

func (e *part) marked() string {
	if id := e.Attrs["id"]; id != "" {
		return "#" + id
	}
	if key := e.Attrs["data-key"]; key != "" {
		return "[data-key=" + key + "]"
	}
	return ""
}

func (e *part) name() string {
	if m := e.marked(); m != "" {
		return e.Tag + m
	}
	return strings.Join(append([]string{e.Tag}, strings.Fields(e.Attrs["class"])...), ".")
}

func (e *part) String() string {
	for up := e.up; up != nil; up = up.up {
		if up.marked() != "" {
			return e.name() + " in " + up.name()
		}
	}
	return e.name()
}

func short(s string) string {
	if r := []rune(s); len(r) > 100 {
		s = string(r[:100]) + "..."
	}
	return fmt.Sprintf("%q", s)
}

type change func(kind, what string)

func (d *differences) compare(where string, was, now look) error {
	b, err := readView(was.view)
	if err != nil {
		return err
	}
	a, err := readView(now.view)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	report := func(kind, what, detail string) {
		if !seen[kind+what] {
			seen[kind+what] = true
			d.add(kind, what, where, detail, &[2]look{was, now})
		}
	}
	plain := func(kind, what string) { report(kind, what, "") }
	compareAttrs("the page", b.Page, a.Page, plain)
	pairs := map[*part]*part{}
	compareParts(b.Body, a.Body, pairs, plain)
	if what := compareFocus(b, a, pairs); what != "" {
		plain("focus", what)
	}
	if !bytes.Equal(was.picture, now.picture) {
		regions, err := changedRegions(was.picture, now.picture)
		if err != nil {
			return err
		}
		for _, r := range regions {
			report("picture", owner(r, b, a, pairs), fmt.Sprintf("%d by %d px at %d, %d", r.Dx(), r.Dy(), r.Min.X, r.Min.Y))
		}
	}
	if len(seen) == 0 {
		for _, what := range outOfSight(a, pairs) {
			report("place", what, "it moved or has another size, and the picture does not show it")
		}
	}
	return nil
}

func compareAttrs(of string, before, after map[string]string, report change) {
	names := maps.Clone(before)
	maps.Copy(names, after)
	for _, name := range slices.Sorted(maps.Keys(names)) {
		was, had := before[name]
		is, has := after[name]
		switch {
		case !had:
			report("elements", fmt.Sprintf("%s got %s=%s", of, name, short(is)))
		case !has:
			report("elements", fmt.Sprintf("%s lost %s=%s", of, name, short(was)))
		case was != is:
			report("elements", fmt.Sprintf("%s of %s was %s, is %s", name, of, short(was), short(is)))
		}
	}
}

func compareParts(b, a *part, pairs map[*part]*part, report change) {
	pairs[a] = b
	compareAttrs(a.String(), b.Attrs, a.Attrs, report)
	align(b.Parts, a.Parts, func(was, is *part) {
		switch {
		case was == nil:
			report("elements", is.described()+" is new in "+a.String())
		case is == nil:
			report("elements", was.described()+" is gone from "+a.String())
		case is.Tag != "":
			compareParts(was, is, pairs, report)
		case was.Text != is.Text:
			report("elements", fmt.Sprintf("the text of %s was %s, is %s", a.String(), short(was.Text), short(is.Text)))
		}
	})
}

func (e *part) described() string {
	if e.Tag == "" {
		return "the text " + short(e.Text)
	}
	return e.name()
}

func alike(b, a *part) bool { return b.Tag == a.Tag && b.marked() == a.marked() }

func align(b, a []*part, each func(b, a *part)) {
	if slices.EqualFunc(b, a, func(b, a *part) bool { return b.Tag == a.Tag }) && !sameMarksElsewhere(b, a) {
		for i := range b {
			each(b[i], a[i])
		}
		return
	}
	best := make([][]int, len(b)+1)
	for i := range best {
		best[i] = make([]int, len(a)+1)
	}
	for i := len(b) - 1; i >= 0; i-- {
		for j := len(a) - 1; j >= 0; j-- {
			if best[i][j] = max(best[i+1][j], best[i][j+1]); alike(b[i], a[j]) {
				best[i][j] = max(best[i][j], best[i+1][j+1]+1)
			}
		}
	}
	i, j := 0, 0
	for i < len(b) || j < len(a) {
		switch {
		case i < len(b) && j < len(a) && alike(b[i], a[j]) && best[i][j] == best[i+1][j+1]+1:
			each(b[i], a[j])
			i, j = i+1, j+1
		case j == len(a) || i < len(b) && best[i+1][j] >= best[i][j+1]:
			each(b[i], nil)
			i++
		default:
			each(nil, a[j])
			j++
		}
	}
}

func sameMarksElsewhere(b, a []*part) bool {
	places := map[string]int{}
	for i, e := range b {
		if m := e.marked(); m != "" {
			places[m] = i
		}
	}
	for i, e := range a {
		if at, ok := places[e.marked()]; ok && at != i {
			return true
		}
	}
	return false
}

func owner(r image.Rectangle, b, a *view, pairs map[*part]*part) string {
	paired := map[*part]bool{}
	moved := map[*part]bool{}
	boxes := map[*part]image.Rectangle{}
	parts := slices.Clone(a.all)
	for _, e := range a.all {
		boxes[e] = e.box
		if was := pairs[e]; was != nil {
			paired[was] = true
			moved[e] = was.box != e.box
			boxes[e] = e.box.Union(was.box)
		}
	}
	for _, e := range b.all {
		if !paired[e] {
			boxes[e] = e.box
			parts = append(parts, e)
		}
	}
	var inside *part
	for _, e := range parts {
		if _, open := e.Attrs["open"]; open && e.Tag == "dialog" && r.In(boxes[e]) {
			inside = e
		}
	}
	size := func(e *part) int { return boxes[e].Dx() * boxes[e].Dy() }
	smallest := func(is func(*part) bool) (found *part) {
		for _, e := range parts {
			if (inside == nil || e.within(inside)) && is(e) && (found == nil || size(e) <= size(found)) {
				found = e
			}
		}
		return found
	}
	found := smallest(func(e *part) bool { return r.In(boxes[e]) })
	if found == nil || !moved[found] {
		if near := smallest(func(e *part) bool { return moved[e] && !moved[e.up] && r.Overlaps(boxes[e]) }); near != nil {
			return near.String()
		}
	}
	if found == nil {
		return "the window"
	}
	for moved[found.up] {
		found = found.up
	}
	return found.String()
}

func (e *part) within(outer *part) bool {
	for ; e != nil; e = e.up {
		if e == outer {
			return true
		}
	}
	return false
}

const tile = 8

func changedRegions(before, after []byte) ([]image.Rectangle, error) {
	b, err := pixels(before)
	if err != nil {
		return nil, err
	}
	a, err := pixels(after)
	if err != nil {
		return nil, err
	}
	if b.Rect != a.Rect {
		return []image.Rectangle{b.Rect.Union(a.Rect)}, nil
	}
	changed := map[image.Point]image.Rectangle{}
	for y := range a.Rect.Dy() {
		from, to := y*a.Stride, y*a.Stride+4*a.Rect.Dx()
		if bytes.Equal(b.Pix[from:to], a.Pix[from:to]) {
			continue
		}
		for x := range a.Rect.Dx() {
			if at := from + 4*x; !bytes.Equal(b.Pix[at:at+4], a.Pix[at:at+4]) {
				t := image.Pt(x/tile, y/tile)
				changed[t] = changed[t].Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	var out []image.Rectangle
	for len(changed) > 0 {
		tiles := slices.SortedFunc(maps.Keys(changed), func(p, q image.Point) int {
			if p.Y != q.Y {
				return p.Y - q.Y
			}
			return p.X - q.X
		})
		region := image.Rectangle{}
		for next := tiles[:1]; len(next) > 0; {
			t := next[0]
			next = next[1:]
			box, ok := changed[t]
			if !ok {
				continue
			}
			delete(changed, t)
			region = region.Union(box)
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					next = append(next, t.Add(image.Pt(dx, dy)))
				}
			}
		}
		out = append(out, region)
	}
	return out, nil
}

func pixels(data []byte) (*image.RGBA, error) {
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if out, ok := img.(*image.RGBA); ok {
		return out, nil
	}
	out := image.NewRGBA(img.Bounds())
	draw.Draw(out, out.Rect, img, img.Bounds().Min, draw.Src)
	return out, nil
}

var knownCallOrder = []struct{ call, past, why string }{
	{"defaults", "gameProfile", "the KB7's page reads as a whole, so its Advanced tab asks for the default settings before the game profiles read"},
}

func compareCalls(before, after []made) (what string, known []string) {
	b, bh := withoutHeights(before)
	a, ah := withoutHeights(after)
	for len(b) > 0 && len(a) > 0 {
		if b[0] == a[0] {
			b, a = b[1:], a[1:]
			continue
		}
		n, why := movedEarlier(b, a)
		if n == 0 {
			return fmt.Sprintf("%s goes out instead of %s", short(a[0]), short(b[0])), known
		}
		known = append(known, why)
		b, a = b[n:], a[n:]
	}
	switch {
	case len(b) > 0:
		return short(b[0]) + " does not go out", known
	case len(a) > 0:
		return short(a[0]) + " goes out as well", known
	case bh != ah:
		return fmt.Sprintf("the last height asked was %s, is %s", bh, ah), known
	}
	return "", known
}

func movedEarlier(b, a []string) (int, string) {
	for _, k := range knownCallOrder {
		if name, _, _ := strings.Cut(a[0], " "); name != k.call {
			continue
		}
		at := slices.Index(b, a[0])
		if at < 1 || len(a) <= at || !slices.Equal(b[:at], a[1:at+1]) {
			continue
		}
		if slices.ContainsFunc(b[:at], func(c string) bool { return strings.HasPrefix(c, k.past+" ") }) {
			return at + 1, k.why
		}
	}
	return 0, ""
}

func withoutHeights(calls []made) (rest []string, height string) {
	height = "none"
	for _, c := range calls {
		if c.Call == "__height" {
			height = string(c.Args)
			continue
		}
		rest = append(rest, c.Call+" "+string(c.Args))
	}
	return rest, height
}
