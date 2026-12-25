// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"strings"
	"testing"
	"time"
)

func TestTextsOfAPluginAreNoPageCode(t *testing.T) {
	const code = `</option></script><img src=x onerror="window.pluginRan = 1"><b>bold</b>`
	offers := []object{{"id": "code", "name": code}}
	plugins := []object{{
		"id": "code", "name": code, "on": true, "asked": true, "status": code, "log": code,
		"values": offers, "actions": offers, "signals": offers,
	}}
	p := open(t, screen{setup: object{"state": object{"plugins": plugins}, "plugins": object{"plugins": plugins}}})
	shows := func(where, selector string) {
		t.Helper()
		var got struct {
			Text string
			Made int
			Ran  bool
		}
		p.js(`({
			text: Array.from(document.querySelectorAll(`+text(t, selector)+`)).map(function (n) { return n.label || n.textContent; }).join("\n"),
			made: document.querySelectorAll("#main img, #main b, #main script").length,
			ran: "pluginRan" in window
		})`, &got)
		if !strings.Contains(got.Text, code) || got.Made != 0 || got.Ran {
			t.Errorf("%s: %+v, want the text as the plugin wrote it", where, got)
		}
	}
	p.visitTab("settings", "Settings:plugins")
	shows("Settings, Plugins", "#main .plugin-name")
	p.openLayers()
	p.selectLayer(1)
	shows("the signals of a status light", "#main .lsignal optgroup, #main .lsignal option")
	p.js(`standIn.become(`+text(t, calm)+`)`, nil)
	p.forward(time.Second)
	shows("the signals after a new state", "#main .lsignal optgroup, #main .lsignal option")
}
