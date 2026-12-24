// SPDX-License-Identifier: GPL-2.0-or-later

package standards

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/image/colornames"
)

const (
	styleFile = scriptDir + "/app.css"
	markWidth = 44
)

var (
	hexColor   = regexp.MustCompile(`#[0-9a-fA-F]{3,8}\b`)
	onlyHex    = regexp.MustCompile(`^#(?:[0-9a-fA-F]{3,4}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$`)
	colorCall  = regexp.MustCompile(`\b(?:rgba?|hsla?|hwb|lab|lch|oklab|oklch)\(`)
	plainWord  = regexp.MustCompile(`[-\w]+`)
	pixels     = regexp.MustCompile(`(\d+(?:\.\d+)?)px\b`)
	variable   = regexp.MustCompile(`var\((--[-\w]+)`)
	colorParts = []string{"color", "background", "border", "outline", "fill", "stroke", "shadow"}
)

func checkColors(t *tree) []Finding {
	var out []Finding
	for _, f := range t.files {
		if f.dir() != scriptDir {
			continue
		}
		switch f.ext() {
		case ".js":
			out = append(out, looseInScript(f)...)
		case ".css":
			out = append(out, looseStyles(f)...)
		}
		if f.rel == styleFile {
			out = append(out, checkContrast(f)...)
		}
	}
	return out
}

func checkContrast(f *file) []Finding {
	css := parseCSS(f.code)
	var out []Finding
	for _, th := range themesOf(css) {
		out = append(out, contrastFindings(th.name, th.vars)...)
	}
	c := newCounter(12)
	c.perFile = true
	for name, line := range unpaired(css) {
		c.add(f, line, "text color "+name, name+" colors text and its contrast is not measured", "Add it with its backgrounds to pairs in contrast.go.")
	}
	return append(out, c.findings...)
}

func isRoot(d declaration) bool {
	return strings.HasPrefix(d.selector, ":root") && !strings.Contains(d.selector, " ") && strings.HasPrefix(d.name, "--")
}

func looseStyles(f *file) []Finding {
	c := newCounter(12)
	c.perFile = true
	for _, d := range parseCSS(f.code) {
		if !isRoot(d) && hasColor(d) {
			c.add(f, d.line, "color of "+d.selector, d.selector+" has a color of its own", "Use a variable of :root.")
		}
		if hasFixedWidth(d) {
			c.add(f, d.line, "width of "+d.selector, d.selector+" has a fixed width in px", "Use max-width, a share of the row or minmax(), so a long text or another font fits.")
		}
	}
	return c.findings
}

func hasColor(d declaration) bool {
	value := withoutText(d.value)
	if hexColor.MatchString(value) || colorCall.MatchString(value) {
		return true
	}
	if !strings.HasPrefix(d.name, "--") && !slices.ContainsFunc(colorParts, func(p string) bool { return strings.Contains(d.name, p) }) {
		return false
	}
	return slices.ContainsFunc(plainWord.FindAllString(value, -1), func(w string) bool {
		_, named := colornames.Map[strings.ToLower(w)]
		return named
	})
}

func withoutText(value string) string {
	for {
		before, _, after, ok := callIn(value, "url")
		if !ok {
			break
		}
		value = before + " " + after
	}
	for {
		i := strings.IndexAny(value, `"'`)
		if i < 0 {
			return value
		}
		value = value[:i] + " " + value[stringEnd(value, i):]
	}
}

func hasFixedWidth(d declaration) bool {
	value := d.value
	switch d.name {
	case "width":
	case "grid-template-columns", "grid-template":
		for {
			before, _, after, ok := callIn(value, "minmax")
			if !ok {
				break
			}
			value = before + after
		}
	default:
		return false
	}
	return slices.ContainsFunc(pixels.FindAllStringSubmatch(value, -1), func(m []string) bool {
		n, err := strconv.ParseFloat(m[1], 64)
		return err == nil && n > markWidth
	})
}

func looseInScript(f *file) []Finding {
	c := newCounter(12)
	name := path.Base(f.rel)
	for _, s := range textsOf(f) {
		if onlyHex.MatchString(s.text) || colorCall.MatchString(s.text) {
			c.add(f, s.line, "colors", name+" has a color of its own", "Read a variable of app.css, or let the color come from the device's settings.")
		}
	}
	return c.findings
}

func unpaired(css []declaration) map[string]int {
	root := themesOf(css)[0].vars
	out := map[string]int{}
	seen := map[string]bool{}
	var follow func(d declaration)
	follow = func(d declaration) {
		for _, m := range variable.FindAllStringSubmatch(d.value, -1) {
			name := m[1]
			if _, ok := root[name]; ok {
				_, err := colorOf(root, fmt.Sprintf("var(%s)", name))
				if err == nil && out[name] == 0 && !slices.ContainsFunc(pairs, func(p pair) bool { return p.text == name }) {
					out[name] = d.line
				}
				continue
			}
			if seen[name] {
				continue
			}
			seen[name] = true
			for _, local := range css {
				if local.name == name {
					follow(local)
				}
			}
		}
	}
	for _, d := range css {
		if d.name == "color" {
			follow(d)
		}
	}
	return out
}
