// SPDX-License-Identifier: GPL-2.0-or-later

package guestdevices

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/guest"
	"github.com/Bananenbaas/commander/screen/internal/layout"
)

func lighting(zones ...string) guest.LightingPart {
	p := guest.LightingPart{Part: "lighting", V: 1, Scope: "profile", Effects: []guest.Effect{{ID: "color", Colors: 1, Brightness: true}, {ID: "off"}}}
	for _, z := range zones {
		p.Zones = append(p.Zones, guest.Zone{ID: z, Label: "Part " + z})
	}
	return p
}

func usbText(name string) string {
	product := map[string]uint16{"keyboard": keyboard, "mouse": mouse, "reader": reader, "pad": pad}[name]
	return fmt.Sprintf("1532:%04x", product)
}

func toy(name string, kind guest.Kind, parts ...guest.Part) guest.Found {
	access := guest.AccessWrite
	if len(parts) == 0 {
		access = guest.AccessRead
	}
	return guest.Found{Key: "razer-" + name, Family: "razer", Maker: "Razer", Name: "Toy " + name, Kind: kind, USB: usbText(name), Access: access,
		Software: &guest.Software{Name: "Razer Synapse", Stays: true}, Parts: parts}
}

func TestTheNumberOfAFoundDevice(t *testing.T) {
	if n, ok := usbOf("1532:0a9f"); !ok || n != (usb{0x1532, 0x0a9f}) {
		t.Errorf("%+v, %v", n, ok)
	}
	for _, bad := range []string{"", "1532", "1532:", ":0099", "1532:0099:1", "1532:10099", "razer:0099"} {
		if n, ok := usbOf(bad); ok {
			t.Errorf("%q is %+v", bad, n)
		}
	}
}

func TestAFoundDeviceBecomesAUnit(t *testing.T) {
	got, left, err := layout.TakeUnit(unitOf(toy("mouse", "mouse", lighting("logo", "wheel"), guest.BatteryPart{Part: "battery", V: 1}, guest.DPIPart{Part: "dpi", V: 1, Scope: "device", Most: 3})))
	want := layout.Unit{ID: "razer-mouse", Maker: "Razer", Name: "Toy mouse", Kind: "mouse", Access: "write", Software: "Razer Synapse", SoftwareStays: true,
		Parts: []layout.UnitPart{{Part: "lighting", V: 1, Scope: "profile", Zones: []layout.UnitZone{{ID: "logo", Label: "Part logo"}, {ID: "wheel", Label: "Part wheel"}},
			Effects: []layout.UnitEffect{{ID: "color", Colors: 1, Brightness: true}, {ID: "off"}}}}}
	if err != nil || !reflect.DeepEqual(got, want) || len(left) != 2 {
		t.Errorf("%+v\nwant %+v\nleft %q, %v", got, want, left, err)
	}
	bare := toy("reader", "mouse")
	bare.Software = nil
	if got, _, err := layout.TakeUnit(unitOf(bare)); err != nil || !got.ReadOnly() || got.Software != "" || !got.Shown() {
		t.Errorf("%+v, %v", got, err)
	}
}

func TestAPartThatNobodyTriedStaysOne(t *testing.T) {
	part := lighting("one", "two")
	part.Zones[1].Untried = true
	u := unitOf(toy("mouse", "lighting_controller", part))
	want := []layout.UnitZone{{ID: "one", Label: "Part one"}, {ID: "two", Label: "Part two", Untried: true}}
	if got := u.Parts[0].Zones; !reflect.DeepEqual(got, want) {
		t.Errorf("%+v, want %+v", got, want)
	}
}

func TestLightingBecomesSettings(t *testing.T) {
	looks := []layout.UnitLight{{ID: "logo", Effect: "color", Colors: []string{"#FF8800"}, Brightness: 1}, {ID: "wheel", Effect: "color", Colors: []string{"#00AaFF"}, Brightness: 100}, {ID: "strip", Effect: "off"}}
	text, err := json.Marshal(wantedOf(7, looks))
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"rev":7,"parts":[{"part":"lighting","zones":[{"id":"logo","effect":"color","colors":["#ff8800"],"brightness":1},{"id":"wheel","effect":"color","colors":["#00aaff"],"brightness":100},{"id":"strip","effect":"off"}]}]}`
	if string(text) != want {
		t.Errorf("%s\nwant %s", text, want)
	}
	if looks[0].Colors[0] != "#FF8800" {
		t.Error("the lighting of the caller changed")
	}
}

func TestEveryLookThatCanBeSavedHasAForm(t *testing.T) {
	u, _, err := layout.TakeUnit(unitOf(toy("keyboard", "keyboard", lighting("keys"))))
	if err != nil {
		t.Fatal(err)
	}
	part, _ := u.Lighting()
	for _, effect := range part.Effects {
		for brightness := 1; brightness <= 100; brightness++ {
			look := layout.UnitLight{ID: "keys", Effect: effect.ID, Brightness: brightness}
			if effect.Colors == 1 {
				look.Colors = []string{"#ABCDEF"}
			}
			if err := part.CheckLooks([]layout.UnitLight{look}); err != nil {
				t.Fatal(err)
			}
			zone := wantedOf(1, part.Sent([]layout.UnitLight{look})).Parts[0].(guest.LightingWanted).Zones[0]
			isOff := effect.ID == "off"
			if isOff != (zone.Brightness == nil) || isOff != (len(zone.Colors) == 0) || !isOff && (int(*zone.Brightness) != brightness || zone.Colors[0] != "#abcdef") {
				t.Errorf("%s at %d: %+v", effect.ID, brightness, zone)
			}
		}
	}
}
