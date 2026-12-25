// SPDX-License-Identifier: GPL-2.0-or-later

package symbols

import (
	"bytes"
	"embed"
	"slices"
)

const side = 304

//go:embed *.png
var pictures embed.FS

type Symbol struct{ ID, Name string }

var all = []Symbol{
	{"mic", "Microphone"},
	{"folder", "Folder"},
	{"play", "Play"},
	{"chat", "Chat"},
	{"cam", "Camera"},
	{"cog", "Settings"},
	{"sound", "Sound"},
	{"phones", "Headphones"},
	{"globe", "Website"},
	{"pad", "Game"},
	{"star", "Star"},
	{"lock", "Lock"},
	{"power", "Power"},
	{"music", "Music"},
}

func All() []Symbol { return slices.Clone(all) }

func Data(id string) ([]byte, bool) {
	if !slices.ContainsFunc(all, func(s Symbol) bool { return s.ID == id }) {
		return nil, false
	}
	data, err := pictures.ReadFile(id + ".png")
	return data, err == nil
}

func Of(data []byte) string {
	for _, s := range all {
		if own, ok := Data(s.ID); ok && bytes.Equal(own, data) {
			return s.ID
		}
	}
	return ""
}
