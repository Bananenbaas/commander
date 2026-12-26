// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"encoding/json"
	"fmt"
	"image/color"
	"regexp"
	"strconv"
)

const Protocol = 1

const MaxLine = 64 * 1024

const maxText = 64

const maxLogLine = 200

type signalIn struct {
	ID string `json:"id"`
	On bool   `json:"on"`
}

type Value struct {
	Text    string
	Symbol  string
	Picture string
	Color   *color.NRGBA
	Scale
}

type Scale struct {
	Number *float64 `json:"number,omitempty"`
	Unit   string   `json:"unit,omitempty"`
	Min    *float64 `json:"min,omitempty"`
	Max    *float64 `json:"max,omitempty"`
}

type Live struct {
	Text    string `json:"text"`
	Symbol  string `json:"symbol,omitempty"`
	Picture bool   `json:"picture,omitempty"`
	Drawing uint32 `json:"drawing,omitempty"`
	Color   string `json:"color,omitempty"`
	Scale
}

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func parseColor(s string) (color.NRGBA, error) {
	if !hexColor.MatchString(s) {
		return color.NRGBA{}, fmt.Errorf("color %q is not #rrggbb", short(s))
	}
	v, _ := strconv.ParseUint(s[1:], 16, 32)
	return color.NRGBA{R: byte(v >> 16), G: byte(v >> 8), B: byte(v), A: 0xFF}, nil
}

func helloOut(version string) []byte {
	return line(map[string]any{"hello": map[string]any{"commander": version, "protocol": Protocol, "features": []string{featureConfirm}}})
}

func pressOut(down bool, value, button string) []byte {
	kind := "released"
	if down {
		kind = "pressed"
	}
	return line(map[string]any{kind: map[string]string{"value": value, "button": button}})
}

func viewOut(values map[string]int) []byte {
	return line(map[string]any{"view": map[string]any{"values": values}})
}

func actionOut(id string) []byte {
	return line(map[string]any{"action": map[string]string{"id": id}})
}

func line(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return append(b, '\n')
}
