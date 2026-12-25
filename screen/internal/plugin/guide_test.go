// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"os"
	"slices"
	"strings"
	"testing"
)

func linesOfTheGuide(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile("../../../docs/PLUGINS.md")
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
}

func TestTheSessionsOfTheGuide(t *testing.T) {
	var m *Manager
	var p *plug
	var lg *logs
	sent := 0
	for _, l := range linesOfTheGuide(t) {
		if l == `> {"hello":{"commander":"v0.3.0","features":["confirm"],"protocol":1}}` {
			m, p, lg = helloPlug(t)
			sent++
			if got := string(helloOut("v0.3.0")); got != strings.TrimPrefix(l, "> ")+"\n" {
				t.Errorf("Commander's hello is %s", got)
			}
		}
		if said, ok := strings.CutPrefix(l, "< "); ok {
			handled(t, m, p, said)
			for _, line := range problems(lg) {
				if !strings.HasPrefix(line, "plugin lim: ejected") && !strings.HasPrefix(line, "plugin lim: po") && !strings.HasPrefix(line, "plugin lim: pressed") {
					t.Errorf("after %s the log says %q", said, line)
				}
			}
		}
	}
	if sent != 2 {
		t.Errorf("%d sessions in the guide, want 2", sent)
	}
}

func TestTheExamplesOfTheGuide(t *testing.T) {
	hellos := 0
	for _, block := range strings.Split(strings.Join(linesOfTheGuide(t), "\n"), "```json\n")[1:] {
		l, _, _ := strings.Cut(block, "```\n")
		if !strings.HasPrefix(l, `{"hello": {"protocol": 1, "view"`) {
			continue
		}
		hellos++
		m, p, lg := helloPlug(t)
		handled(t, m, p, l)
		in := info(m, "lim")
		var ids []string
		for _, a := range in.Actions {
			ids = append(ids, a.ID)
			if strings.HasPrefix(a.ID, "mode_") && a.Set != "Operator mode" || a.ID == "eject" && !a.Confirm {
				t.Errorf("%+v", a)
			}
		}
		if want := []string{"mode_guns", "mode_mining", "mode_next", "eject"}; !slices.Equal(ids, want) {
			t.Errorf("actions %q, want %q", ids, want)
		}
		handled(t, m, p, `{"value": {"id": "speed", "text": "163 m/s", "number": 163, "unit": "m/s", "min": 0, "max": 1200}}`)
		if got := problems(lg); len(got) != 0 {
			t.Errorf("logged %q", got)
		}
	}
	if hellos != 1 {
		t.Errorf("%d examples of a hello, want 1", hellos)
	}
}
