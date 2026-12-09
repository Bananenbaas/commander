// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"encoding/json"
	"fmt"
	"image/color"
	"regexp"
	"strconv"
)

// Protocol is the version of the conversation this Commander speaks.
const Protocol = 1

// MaxLine is the longest line a plugin may write, newline included; a
// longer one counts as output that is not JSON.
const MaxLine = 64 * 1024

// maxText is the longest text of a value, and of a log line kept for the
// window; a longer one is cut.
const maxText = 64

// maxLogLine is the longest log line kept for the window.
const maxLogLine = 200

// Named is a value, action or signal a plugin offers: its id and the name
// the user sees.
type Named struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// helloIn is what a plugin offers, from its hello.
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

// Value is the latest of a plugin's values.
type Value struct {
	Text    string
	Picture string       // absolute, inside the plugin's folder; "" for a text
	Color   *color.NRGBA // nil: the button's own color
}

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// parseColor reads "#rrggbb".
func parseColor(s string) (color.NRGBA, error) {
	if !hexColor.MatchString(s) {
		return color.NRGBA{}, fmt.Errorf("color %q is not #rrggbb", short(s))
	}
	v, _ := strconv.ParseUint(s[1:], 16, 32)
	return color.NRGBA{R: byte(v >> 16), G: byte(v >> 8), B: byte(v), A: 0xFF}, nil
}

// Messages to a plugin.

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
		panic(err) // only maps of strings and numbers are marshalled
	}
	return append(b, '\n')
}
