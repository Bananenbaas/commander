// SPDX-License-Identifier: GPL-2.0-or-later

package standards

import (
	"fmt"
	"maps"
	"math"
	"strconv"
	"strings"
)

type rgba [4]float64

type theme struct {
	name string
	vars map[string]string
}

type pair struct {
	text  string
	least float64
	on    [][]string
}

const (
	textLeast = 4.5
	markLeast = 3
	selected  = "color-mix(in srgb, var(--bg-sunk) 88%, var(--accent))"
)

func onto(names ...string) [][]string {
	var out [][]string
	for _, name := range names {
		out = append(out, []string{"var(" + name + ")"})
	}
	return out
}

var (
	pages  = onto("--bg", "--bg-raised", "--bg-sunk")
	onGlow = [][]string{{"var(--bg)", "var(--glow)"}, {"var(--bg-raised)", "var(--glow)"}, {"var(--bg-sunk)", "var(--glow)"}}
	onWarm = [][]string{{"var(--bg)", "color-mix(in srgb, var(--warm) 12%, transparent)"}}
)

var pairs = []pair{
	{"--text", textLeast, pages},
	{"--text", textLeast, onGlow},
	{"--text", textLeast, onWarm},
	{"--text", textLeast, [][]string{{"var(--line)"}, {selected}}},
	{"--text-muted", textLeast, pages},
	{"--link", textLeast, pages},
	{"--link-on-glow", textLeast, onGlow},
	{"--link-on-glow", textLeast, [][]string{{selected}}},
	{"--warm", textLeast, onto("--bg", "--bg-raised")},
	{"--warm-on-glow", textLeast, onGlow},
	{"--warm-on-glow", textLeast, onWarm},
	{"--bad-text", textLeast, pages},
	{"--bad-text", textLeast, onto("--line")},
	{"--bad", markLeast, pages},
	{"--bad-on-glow", markLeast, onGlow},
	{"--ok", markLeast, pages},
	{"--accent", textLeast, [][]string{{"var(--bg-sunk)"}, {selected}}},
	{"--accent-ink", textLeast, onto("--accent")},
	{"--accent-ink", textLeast, [][]string{{"color-mix(in srgb, var(--accent), var(--accent-ink) var(--step-press))"}}},
	{"--bg", textLeast, onto("--bad-text")},
	{"--bg", textLeast, [][]string{{"color-mix(in srgb, var(--bad-text), var(--accent-ink) var(--step-hover))"}}},
}

func (t theme) with(own map[string]string) map[string]string {
	vars := maps.Clone(t.vars)
	maps.Copy(vars, own)
	return vars
}

func themesOf(css []declaration) []theme {
	dark, light, system := map[string]string{}, map[string]string{}, map[string]string{}
	for _, d := range css {
		if !strings.HasPrefix(d.name, "--") {
			continue
		}
		switch {
		case d.media == "" && d.selector == ":root":
			dark[d.name] = d.value
		case d.media == "" && d.selector == `:root[data-theme="light"]`:
			light[d.name] = d.value
		case strings.Contains(d.media, "prefers-color-scheme: light"):
			system[d.name] = d.value
		}
	}
	base := theme{"dark", dark}
	themes := []theme{base, {"light", base.with(light)}}
	if !maps.Equal(light, system) {
		themes = append(themes, theme{"light as Windows sets it", base.with(system)})
	}
	return themes
}

func contrastFindings(name string, vars map[string]string) []Finding {
	var out []Finding
	for _, p := range pairs {
		for _, under := range p.on {
			on := underName(under)
			f := Finding{
				Rule: 12, Place: styleFile, What: fmt.Sprintf("contrast of %s on %s, theme %s", p.text, on, name),
				Fix: "Give the text another variable, or change the color in that theme.",
			}
			ratio, err := contrast(vars, "var("+p.text+")", under)
			if err != nil {
				f.Number, f.Says = p.least, fmt.Sprintf("%s on %s cannot be measured in the theme %s: %v", p.text, on, name, err)
				out = append(out, f)
				continue
			}
			f.Number = math.Ceil((p.least-ratio)*100) / 100
			f.Says = fmt.Sprintf("%s on %s is %.2f:1 in the theme %s, %s short of %s:1", p.text, on, ratio, name, number(f.Number), number(p.least))
			out = append(out, f)
		}
	}
	return out
}

func underName(under []string) string {
	name := strings.Join(under, " under ")
	for _, r := range [][2]string{{selected, "the selected fill"}, {"color-mix(in srgb, ", "a mix of "}, {"var(", ""}, {")", ""}, {",", ""}} {
		name = strings.ReplaceAll(name, r[0], r[1])
	}
	return name
}

func contrast(vars map[string]string, text string, under []string) (float64, error) {
	var ground rgba
	for _, layer := range under {
		c, err := colorOf(vars, layer)
		if err != nil {
			return 0, err
		}
		ground = c.over(ground)
	}
	ink, err := colorOf(vars, text)
	if err != nil {
		return 0, err
	}
	a, b := ink.over(ground).luminance(), ground.luminance()
	return (max(a, b) + 0.05) / (min(a, b) + 0.05), nil
}

func (c rgba) over(ground rgba) rgba {
	a := c[3] + ground[3]*(1-c[3])
	if a == 0 {
		return rgba{}
	}
	out := rgba{3: a}
	for i := range 3 {
		out[i] = (c[i]*c[3] + ground[i]*ground[3]*(1-c[3])) / a
	}
	return out
}

func (c rgba) luminance() float64 {
	sum := 0.0
	for i, share := range []float64{0.2126, 0.7152, 0.0722} {
		v := c[i]
		if v <= 0.04045 {
			v /= 12.92
		} else {
			v = math.Pow((v+0.055)/1.055, 2.4)
		}
		sum += share * v
	}
	return sum
}

func colorOf(vars map[string]string, value string) (rgba, error) {
	value, err := expand(vars, value, 0)
	if err != nil {
		return rgba{}, err
	}
	return parseColor(value)
}

func expand(vars map[string]string, value string, depth int) (string, error) {
	for {
		before, args, after, ok := callIn(value, "var")
		if !ok {
			return value, nil
		}
		name, fallback, has := strings.Cut(args, ",")
		v, known := vars[strings.TrimSpace(name)]
		if !known && !has || depth > 20 {
			return "", fmt.Errorf("%s has no value", name)
		}
		if !known {
			v = strings.TrimSpace(fallback)
		}
		v, err := expand(vars, v, depth+1)
		if err != nil {
			return "", err
		}
		value = before + v + after
	}
}

func parseColor(s string) (rgba, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "transparent" {
		return rgba{}, nil
	}
	if hex, ok := strings.CutPrefix(s, "#"); ok {
		return parseHex(hex)
	}
	if before, args, after, ok := callIn(s, "color-mix"); ok && before == "" && after == "" {
		return parseMix(args)
	}
	for _, name := range []string{"rgba", "rgb"} {
		if before, args, after, ok := callIn(s, name); ok && before == "" && after == "" {
			return parseRGB(args)
		}
	}
	return rgba{}, fmt.Errorf("%q is no color this check can read", s)
}

func parseHex(hex string) (rgba, error) {
	if len(hex) == 3 || len(hex) == 4 {
		long := ""
		for _, c := range hex {
			long += string(c) + string(c)
		}
		hex = long
	}
	if len(hex) == 6 {
		hex += "ff"
	}
	n, err := strconv.ParseUint(hex, 16, 32)
	if err != nil || len(hex) != 8 {
		return rgba{}, fmt.Errorf("\"#%s\" is no color", hex)
	}
	return rgba{float64(n>>24) / 255, float64(n>>16&255) / 255, float64(n>>8&255) / 255, float64(n&255) / 255}, nil
}

func parseRGB(args string) (rgba, error) {
	parts := splitList(args)
	if len(parts) != 3 && len(parts) != 4 {
		return rgba{}, fmt.Errorf("\"rgb(%s)\" is no color this check can read", args)
	}
	out := rgba{3: 1}
	for i, p := range parts {
		n, err := strconv.ParseFloat(p, 64)
		if err != nil {
			return rgba{}, err
		}
		if i < 3 {
			n /= 255
		}
		out[i] = n
	}
	return out, nil
}

func parseMix(args string) (rgba, error) {
	parts := splitList(args)
	if len(parts) != 3 || parts[0] != "in srgb" {
		return rgba{}, fmt.Errorf("\"color-mix(%s)\" is no mix this check can read", args)
	}
	var colors [2]rgba
	share := [2]float64{-1, -1}
	for i, p := range parts[1:] {
		if at := strings.LastIndex(p, " "); at > 0 && strings.HasSuffix(p, "%") {
			n, err := strconv.ParseFloat(strings.TrimSuffix(p[at+1:], "%"), 64)
			if err != nil {
				return rgba{}, err
			}
			share[i], p = n/100, p[:at]
		}
		c, err := parseColor(p)
		if err != nil {
			return rgba{}, err
		}
		colors[i] = c
	}
	switch {
	case share[0] < 0 && share[1] < 0:
		share = [2]float64{0.5, 0.5}
	case share[0] < 0:
		share[0] = 1 - share[1]
	case share[1] < 0:
		share[1] = 1 - share[0]
	}
	out := rgba{3: colors[0][3]*share[0] + colors[1][3]*share[1]}
	for i := range 3 {
		if out[3] > 0 {
			out[i] = (colors[0][i]*colors[0][3]*share[0] + colors[1][i]*colors[1][3]*share[1]) / out[3]
		}
	}
	return out, nil
}
