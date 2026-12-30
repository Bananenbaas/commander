// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"strings"
	"testing"
)

func wording(t *testing.T) string {
	t.Helper()
	js := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n")
	src := "var app = { state: null };\n"
	for _, name := range []string{
		"device", "moduleOf", "str", "capital", "startsWithGivenName", "capitalFirst", "sentences", "oneSentence", "plainError", "plainText",
		"naming", "deviceName", "deviceInSentence", "deviceAtStart", "devicePossessive", "devicePossessiveAtStart",
	} {
		src += sidebarFunc(t, js, name)
	}
	return src
}
