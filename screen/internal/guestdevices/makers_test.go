// SPDX-License-Identifier: GPL-2.0-or-later

package guestdevices

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

var (
	usbLine   = regexp.MustCompile(`(?m)^usb = \[(.*)\]`)
	usbNumber = regexp.MustCompile(`"([0-9a-f]{4}):[0-9a-f]{4}"`)
	idLine    = regexp.MustCompile(`(?m)^id = "([a-z0-9]+-[a-z0-9-]+)"`)
)

func TestEveryModelHasItsMakerHere(t *testing.T) {
	files, err := filepath.Glob("../../../crates/family-*/models/*.toml")
	if err != nil || len(files) == 0 {
		t.Fatalf("%d files, %v", len(files), err)
	}
	for _, name := range files {
		text, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		line, id := usbLine.FindSubmatch(text), idLine.FindSubmatch(text)
		if line == nil || id == nil {
			t.Fatalf("%s has no usb or id", name)
		}
		for _, n := range usbNumber.FindAllSubmatch(line[1], -1) {
			v, _ := strconv.ParseUint(string(n[1]), 16, 16)
			if !slices.Contains(vendors(), uint16(v)) {
				t.Errorf("%s: the vendor %04x isn't here", name, v)
			}
			if !madeBy(string(id[1]), device.Plugged{Vendor: uint16(v)}) {
				t.Errorf("%s isn't from %04x", id[1], v)
			}
		}
	}
	if !slices.Contains(families(), "razer") || madeBy("acme-comet", device.Plugged{Vendor: vendors()[0]}) {
		t.Errorf("%v, or another maker's device counts too", families())
	}
}
