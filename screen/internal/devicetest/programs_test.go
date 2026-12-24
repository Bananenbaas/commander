// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestProgramsThatBlock(t *testing.T) {
	makers := []Program{{Name: "Board Studio", Exact: []string{"boardstudio"}, Prefixes: []string{"bstudio"}}}
	for file, want := range map[string]string{
		"SignalRgb.exe":            "SignalRGB",
		"SignalRgbLauncher.exe":    "SignalRGB",
		"OpenRGB.exe":              "OpenRGB",
		"iCUE.exe":                 "iCUE",
		"Artemis.UI.Windows.exe":   "Artemis",
		"ArmouryCrate.exe":         "Armoury Crate",
		"LightingService.exe":      "ASUS Aura",
		"LEDKeeper2.exe":           "Mystic Light",
		"Board Studio.exe":         "Board Studio",
		"BStudioTray.exe":          "Board Studio",
		"iCUEDevicePluginHost.exe": "",
		"commander.exe":            "",
		"devicetest.exe":           "",
		"explorer.exe":             "",
	} {
		err := guardFor(func() ([]string, error) { return []string{"svchost.exe", file}, nil }, makers)()
		var b *BlockedError
		got := ""
		if errors.As(err, &b) {
			got = strings.Join(b.Programs, ",")
		}
		if got != want {
			t.Errorf("%s: %q, want %q", file, got, want)
		}
	}
	both := programsIn([]string{"OpenRGB.exe", "openrgb-helper.exe", "boardstudio"}, makers, generalPrograms)
	if !slices.Equal(both, []string{"Board Studio", "OpenRGB"}) {
		t.Errorf("%q", both)
	}
}

func TestAnUnknownListBlocks(t *testing.T) {
	broken := errors.New("broken")
	err := guardFor(func() ([]string, error) { return nil, broken }, nil)()
	var b *BlockedError
	if !errors.As(err, &b) || !errors.Is(err, broken) || len(b.Programs) != 0 {
		t.Errorf("%v", err)
	}
}
