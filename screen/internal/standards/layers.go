// SPDX-License-Identifier: GPL-2.0-or-later

package standards

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	modulePath = "github.com/Bananenbaas/commander/screen/"
	scriptDir  = "internal/gui/web"
)

type home struct{ layer, group string }

type layers struct {
	uses    map[string][]string
	homes   map[string]home
	devices []string
	free    []string
}

var layerLine = regexp.MustCompile(`^( *)- \*\*([^*]+)\*\*(?: \(uses ([^)]*)\))?:(.*)$`)

func parseLayers(text string) (layers, error) {
	l := layers{uses: map[string][]string{}, homes: map[string]home{}}
	layer := ""
	var modules []string
	for i, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		m := layerLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		group, names := "", listOf(m[4])
		switch {
		case m[2] == "Device ids":
			l.devices = names
			continue
		case m[2] == "May name every device":
			l.free = names
			continue
		case m[1] == "":
			layer = m[2]
			l.uses[layer] = listOf(m[3])
		default:
			group = m[2]
		}
		for _, name := range names {
			if h, twice := l.homes[name]; twice {
				return l, fmt.Errorf("layers.md:%d: %s stands in %s too; keep one", i+1, name, h.layer)
			}
			l.homes[name] = home{layer, group}
			if strings.HasPrefix(name, "modules/") {
				modules = append(modules, group)
			}
		}
	}
	for _, group := range modules {
		if !slices.ContainsFunc(l.devices, func(device string) bool { return strings.EqualFold(device, group) }) {
			return l, fmt.Errorf("layers.md: %s has a module and no id in Device ids; add the id, and give the group that name", cmp.Or(group, "a layer without groups"))
		}
	}
	for layer, uses := range l.uses {
		for _, u := range uses {
			if _, ok := l.uses[u]; !ok && !strings.HasSuffix(u, "/...") && u != "everything" && u != "nothing" {
				return l, fmt.Errorf("layers.md: %s uses %s, which is no layer; correct the name", layer, u)
			}
		}
	}
	return l, nil
}

func listOf(s string) []string {
	var out []string
	for _, name := range strings.Split(s, ",") {
		if name = strings.TrimSpace(name); name != "" {
			out = append(out, name)
		}
	}
	return out
}

func memberName(dir string) string { return strings.TrimPrefix(dir, "internal/") }

func (l layers) nameOf(f *file) string {
	if f.inWindow() {
		return f.scriptName()
	}
	if name := memberName(f.rel); l.homes[name] != (home{}) {
		return name
	}
	return memberName(f.dir())
}

func placeOf(f *file) string {
	if f.inWindow() {
		return f.rel
	}
	return f.dir()
}

func (l layers) allows(from, to string) bool {
	a, b := l.homes[from], l.homes[to]
	if a.layer == b.layer && a.group == b.group {
		return true
	}
	return slices.ContainsFunc(l.uses[a.layer], func(u string) bool {
		return u == "everything" || u == b.layer && a.layer != b.layer || strings.HasSuffix(u, "/...") && strings.HasPrefix(to, strings.TrimSuffix(u, "..."))
	})
}

func checkLayers(t *tree) []Finding {
	l, err := parseLayers(t.layers)
	if err != nil {
		return []Finding{{Rule: 4, Place: "internal/standards/layers.md", What: "form", Number: 1, Always: true, Says: err.Error(), Fix: "Correct the line."}}
	}
	c := newCounter(4)
	var mistakes []Finding
	homeless := map[string]bool{}
	makers := scriptMakers(t)
	known := deviceConstants(t, l.devices)
	for _, f := range t.files {
		if !f.isProduct() || f.ext() != ".go" && f.ext() != ".js" {
			continue
		}
		name := l.nameOf(f)
		if l.homes[name] == (home{}) {
			if place := placeOf(f); !homeless[place] {
				homeless[place] = true
				mistakes = append(mistakes, Finding{
					Rule: 4, Place: place, What: "no layer", Number: 1, At: f.rel + ":1", Always: true, Says: name + " stands in no layer", Fix: "Add it to its layer in layers.md.",
				})
			}
			continue
		}
		for _, use := range usesOf(f, makers) {
			if !l.allows(name, use.name) {
				c.once(f, use.line, "uses "+use.name, name+" uses "+use.name+", which is not in a layer below it", "Move what they share to a lower layer.")
			}
		}
		if !slices.Contains(l.free, name) {
			namedDevices(l, f, name, known, c)
		}
	}
	return append(mistakes, c.findings...)
}

type use struct {
	name string
	line int
}

func usesOf(f *file, makers map[string][]string) []use {
	var out []use
	if f.parsed != nil {
		for _, imp := range f.parsed.Imports {
			p, _ := strconv.Unquote(imp.Path.Value)
			if rest, ours := strings.CutPrefix(p, modulePath); ours {
				out = append(out, use{memberName(rest), f.lineAt(imp.Pos())})
			}
		}
		return out
	}
	self, tokens := f.scriptName(), f.words()
	for i, tok := range tokens {
		if tok.kind != jsWord || slices.Contains(makers[tok.text], self) || !fromWindow(tokens, i) {
			continue
		}
		for _, maker := range makers[tok.text] {
			out = append(out, use{maker, tok.line})
		}
	}
	return out
}

func fromWindow(tokens []jsToken, i int) bool {
	if i == 0 || !tokens[i-1].is(".") {
		return strings.HasPrefix(tokens[i].text, "Commander")
	}
	return i > 1 && tokens[i-2].is("window")
}

func scriptMakers(t *tree) map[string][]string {
	makers := map[string][]string{}
	for _, f := range t.files {
		for i := 3; i < len(f.tokens); i++ {
			if f.tokens[i].is("=") && f.tokens[i-1].kind == jsWord && f.tokens[i-2].is(".") && f.tokens[i-3].is("window") && !f.tokens[min(i+1, len(f.tokens)-1)].is("=") {
				name, self := f.tokens[i-1].text, f.scriptName()
				if !slices.Contains(makers[name], self) {
					makers[name] = append(makers[name], self)
				}
			}
		}
	}
	return makers
}
