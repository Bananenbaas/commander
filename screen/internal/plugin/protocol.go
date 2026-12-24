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

type Named struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type helloIn struct {
	Protocol *int    `json:"protocol"`
	Values   []Named `json:"values"`
	Actions  []Named `json:"actions"`
	Signals  []Named `json:"signals"`
}

type valueIn struct {
	ID      string  `json:"id"`
	Text    *string `json:"text"`
	Picture *string `json:"picture"`
	Color   *string `json:"color"`
}

type signalIn struct {
	ID string `json:"id"`
	On bool   `json:"on"`
}

type Value struct {
	Text    string
	Picture string
	Color   *color.NRGBA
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
	return line(map[string]any{"hello": map[string]any{"commander": version, "protocol": Protocol}})
}

func pressOut(down bool, value, button string) []byte {
	kind := "released"
	if down {
		kind = "pressed"
	}
	return line(map[string]any{kind: map[string]string{"value": value, "button": button}})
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
