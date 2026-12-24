// SPDX-License-Identifier: GPL-2.0-or-later

package standards

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/image/colornames"
)

const (
	styleFile = scriptDir + "/app.css"
	markWidth = 44
	mixIn     = "the mix in "
	widthFix  = "Use max-width, a share of the row or minmax(), so a long text or another font fits."
)

var (
	hexColor   = regexp.MustCompile(`#(?:[0-9a-fA-F]{8}|[0-9a-fA-F]{6}|[0-9a-fA-F]{3,4})(?:[^-\w]|$)`)
	colorCall  = regexp.MustCompile(`\b(?:rgba?|hsla?|hwb|lab|lch|oklab|oklch)\(`)
	plainWord  = regexp.MustCompile(`[-\w]+`)
	pixels     = regexp.MustCompile(`(\d+(?:\.\d+)?)px\b`)
	follows    = regexp.MustCompile(`\d(?:%|fr\b|[dls]?v(?:w|h|i|b|min|max)\b|cq(?:w|h|i|b|min|max)\b)|\b(?:auto|(?:min|max|fit)-content)\b`)
	variable   = regexp.MustCompile(`var\((--[-\w]+)`)
	colorParts = []string{"color", "background", "border", "outline", "fill", "stroke", "shadow"}
)

func checkColors(t *tree) []Finding {
	var out []Finding
	var styles []*file
	for _, f := range t.files {
		if !f.inWindow() {
			continue
		}
		switch f.ext() {
		case ".js":
			out = append(out, looseInScript(f)...)
		case ".css":
			out = append(out, looseStyles(f)...)
			styles = append(styles, f)
		}
	}
	return append(out, checkContrast(styles)...)
}

func checkContrast(styles []*file) []Finding {
	var out []Finding
	var all []declaration
	root := map[string]string{}
	parsed := map[*file][]declaration{}
	for _, f := range styles {
		parsed[f] = parseCSS(f.code)
		all = append(all, parsed[f]...)
		if f.rel != styleFile {
			continue
		}
		themes := themesOf(parsed[f])
		root = themes[0].vars
		for _, th := range themes {
			out = append(out, contrastFindings(th.name, th.vars)...)
		}
	}
	for _, f := range styles {
		c := newCounter(12)
		c.perFile = true
		texts := unpaired(root, all, parsed[f])
		for _, name := range slices.Sorted(maps.Keys(texts)) {
			fix := "Add it with its backgrounds to pairs in contrast.go."
			if strings.HasPrefix(name, mixIn) {
				fix = "Give the mix a variable of :root, and add that with its backgrounds to pairs in contrast.go."
			}
			c.add(f, texts[name], "text color "+name, name+" colors text and its contrast is not measured", fix)
		}
		out = append(out, c.findings...)
	}
	return out
}

func isRoot(d declaration) bool {
	return strings.HasPrefix(d.selector, ":root") && !strings.Contains(d.selector, " ") && strings.HasPrefix(d.name, "--")
}

func looseStyles(f *file) []Finding {
	c := newCounter(12)
	c.perFile = true
	for _, d := range parseCSS(f.code) {
		if (f.rel != styleFile || !isRoot(d)) && hasColor(d) {
			c.add(f, d.line, "color of "+d.selector, d.selector+" has a color of its own", "Use a variable of :root.")
		}
		if hasFixedWidth(d) {
			c.add(f, d.line, "width of "+d.selector, d.selector+" has a fixed width in px", widthFix)
		}
	}
	return c.findings
}

func hasColor(d declaration) bool {
	value := withoutText(d.value)
	if isColor(value) {
		return true
	}
	if !strings.HasPrefix(d.name, "--") && !colorsPart(d.name) {
		return false
	}
	return slices.ContainsFunc(plainWord.FindAllString(value, -1), func(w string) bool {
		_, named := colornames.Map[strings.ToLower(w)]
		return named
	})
}

func isColor(value string) bool { return hexColor.MatchString(value) || colorCall.MatchString(value) }

func withoutText(value string) string {
	value = withoutURLs(value)
	for {
		i := strings.IndexAny(value, `"'`)
		if i < 0 {
			return value
		}
		value = value[:i] + " " + value[stringEnd(value, i):]
	}
}

func withoutURLs(value string) string {
	for {
		before, _, after, ok := callIn(value, "url")
		if !ok {
			return value
		}
		value = before + " " + after
	}
}

func hasFixedWidth(d declaration) bool {
	switch d.name {
	case "width", "inline-size":
		return isFixed(d.value)
	case "grid-template":
		_, columns, _ := strings.Cut(d.value, "/")
		return hasFixedColumn(columns)
	case "grid-template-columns", "grid-auto-columns":
		return hasFixedColumn(d.value)
	}
	return false
}

func hasFixedColumn(columns string) bool {
	return slices.ContainsFunc(splitAt(columns, ' '), func(column string) bool {
		if _, args, _, ok := callIn(column, "repeat"); ok {
			_, columns, _ := strings.Cut(args, ",")
			return hasFixedColumn(columns)
		}
		if _, args, _, ok := callIn(column, "minmax"); ok {
			sizes := splitList(args)
			return len(sizes) == 2 && sizes[0] == sizes[1] && isFixed(sizes[0])
		}
		return isFixed(column)
	})
}

func isFixed(size string) bool {
	return !follows.MatchString(size) && slices.ContainsFunc(pixels.FindAllStringSubmatch(size, -1), func(m []string) bool {
		n, err := strconv.ParseFloat(m[1], 64)
		return err == nil && n > markWidth
	})
}

func looseInScript(f *file) []Finding {
	c := newCounter(12)
	for _, s := range scriptStyles(f) {
		if slices.ContainsFunc(s.styles, hasColor) || !s.selects && isColor(withoutURLs(s.text)) {
			c.add(f, s.line, "colors", f.scriptName()+" has a color of its own", "Read a variable of app.css, or let the color come from the device's settings.")
		}
		if slices.ContainsFunc(s.styles, hasFixedWidth) {
			c.add(f, s.line, "widths", f.scriptName()+" sets a fixed width in px", widthFix)
		}
	}
	return c.findings
}

func unpaired(root map[string]string, css, own []declaration) map[string]int {
	out := map[string]int{}
	seen := map[string]bool{}
	var follow func(d declaration)
	follow = func(d declaration) {
		if _, _, _, mixed := callIn(d.value, "color-mix"); mixed && out[mixIn+d.selector] == 0 {
			out[mixIn+d.selector] = d.line
		}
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
	for _, d := range own {
		if d.name == "color" {
			follow(d)
		}
	}
	return out
}
