// SPDX-License-Identifier: GPL-2.0-or-later

package guestdevices

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/unit"
)

const toyControllerID = "nzxt-toy-large-controller"

var controllerRow = regexp.MustCompile(`"sent controller 22 10 ([0-9a-f]{2}) 00 ([0-9a-f]{2} [0-9a-f]{2} [0-9a-f]{2})`)

func (r *real) channelColors() (out []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, line := range r.lines {
		if m := controllerRow.FindStringSubmatch(line); m != nil {
			out = append(out, m[1]+" "+m[2])
		}
	}
	return out
}

func (r *real) withoutLights() string {
	i, ok := r.reg.Instance(toyControllerID).(*unit.Instance)
	if !ok {
		return "no device"
	}
	var out []string
	part, _ := i.View().Unit.Lighting()
	for _, z := range part.Zones {
		if z.Empty {
			out = append(out, strings.TrimPrefix(z.ID, "channel-"))
		}
	}
	return strings.Join(out, " ")
}

func TestTheControllerOfTheRealProgram(t *testing.T) {
	r := withRealProgram(t, "controller")
	r.until("it's ready", func() bool { return r.page(toyControllerID).Ready() })
	r.until("three channels have no lights", func() bool { return r.withoutLights() == "4 5 6" })
	if got := r.channelColors(); len(got) != 0 {
		t.Errorf("before anything was set it got %q", got)
	}
	r.lights(toyControllerID, "channel-2", "#FF8800")
	r.reg.Reload(toyControllerID)
	only := []string{"02 88 ff 00"}
	r.until("one channel is lit", func() bool { return slices.Equal(r.channelColors(), only) })

	r.happens("maker_software_starts controller")
	r.until("its program holds it", func() bool { return r.page(toyControllerID).Held })
	if got := r.withoutLights(); got != "4 5 6" {
		t.Errorf("while it's held, %q have no lights", got)
	}
	r.happens("maker_software_ends controller")
	r.until("it's free", func() bool { return r.page(toyControllerID).Ready() })

	r.happens("lights_connected 4")
	r.until("RGB 4 has lights", func() bool { return r.withoutLights() == "5 6" && r.page(toyControllerID).Ready() })
	r.happens("lights_disconnected 1 2 3 4")
	r.until("nothing has lights", func() bool { return r.withoutLights() == "1 2 3 4 5 6" })
	for _, got := range r.channelColors() {
		if got != only[0] {
			t.Errorf("it got %q", got)
		}
	}
	r.until("it's remembered", func() bool {
		r.mu.Lock()
		defer r.mu.Unlock()
		part, _ := r.remembered[len(r.remembered)-1].Lighting()
		return len(part.Zones) == 6 && part.Zones[0].Empty && !part.Zones[0].Untried && part.Zones[5].Empty && part.Zones[5].Untried
	})
}
