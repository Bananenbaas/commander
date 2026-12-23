// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"os"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/g703"
	"github.com/Bananenbaas/commander/screen/internal/module"
	padmodule "github.com/Bananenbaas/commander/screen/internal/modules/displaypad"
	"github.com/Bananenbaas/commander/screen/internal/mouse"
)

// The texts about the G703 and the DisplayPad name the device as
// docs/UI-TEXT.md says: the product's name with "the", a name the user
// gave bare.
var (
	productMouse = module.DeviceName{Name: "G703"}
	givenMouse   = module.DeviceName{Name: "My mouse", Given: true}
	productPad   = module.DeviceName{Name: "DisplayPad"}
	givenPad     = module.DeviceName{Name: "My pad", Given: true}
)

// TestMouseRefusalNames: every refusal of the mouse calls, with the
// product's name as before and with a given name.
func TestMouseRefusalNames(t *testing.T) {
	for _, c := range []struct {
		code, product, given string
	}{
		// A label.
		{"notFound", "G703 not connected. Switch it on, or plug in its receiver.",
			"My mouse not connected. Switch it on, or plug in its receiver."},
		// Inside a sentence.
		{"ghub", "G HUB is running and controls the G703. Close G HUB to use the G703 here.",
			"G HUB is running and controls My mouse. Close G HUB to use My mouse here."},
		{"unreadable", "Could not read the profile in the G703. Restore the default settings to use it here.",
			"Could not read the profile in My mouse. Restore the default settings to use it here."},
		{"noDefaults", "Commander saves the default settings the first time it saves to the G703.",
			"Commander saves the default settings the first time it saves to My mouse."},
		// At the start of a sentence.
		{"changed", "The G703 was changed outside Commander since you opened it. Its current settings are shown.",
			"My mouse was changed outside Commander since you opened it. Its current settings are shown."},
		{"value", "Could not save. The G703 can't store this setting.",
			"Could not save. My mouse can't store this setting."},
		{"readBack", "Could not save. The G703 did not accept the changes. Nothing has been changed.",
			"Could not save. My mouse did not accept the changes. Nothing has been changed."},
		{"defaultsNotSaved", "Could not save. Commander can't store the G703's default settings. Nothing has been changed.",
			"Could not save. Commander can't store My mouse's default settings. Nothing has been changed."},
		// The save reached the mouse: no lead.
		{"notLoaded", "The changes are saved on the G703, but the G703 isn't using them.",
			"The changes are saved on My mouse, but My mouse isn't using them."},
		// Without the device.
		{"fixed", "Could not save. Left click and Right click can't be changed.",
			"Could not save. Left click and Right click can't be changed."},
		{"failed", "Could not save. The reason is in the log.",
			"Could not save. The reason is in the log."},
	} {
		if got := mouseRefusals(productMouse)[c.code]; got != c.product {
			t.Errorf("%s with the product's name: %q", c.code, got)
		}
		if got := mouseRefusals(givenMouse)[c.code]; got != c.given {
			t.Errorf("%s with a given name: %q", c.code, got)
		}
	}
	for _, c := range []struct {
		code, product, given string
	}{
		{"readBack", "Could not restore the default settings. The G703 did not accept the changes.",
			"Could not restore the default settings. My mouse did not accept the changes."},
		{"defaultsUnreadable", "Could not restore the default settings. Commander can't read the G703's saved default settings.",
			"Could not restore the default settings. Commander can't read My mouse's saved default settings."},
		{"notLoaded", "The default settings are saved on the G703, but the G703 isn't using them.",
			"The default settings are saved on My mouse, but My mouse isn't using them."},
		{"failed", "Could not restore the default settings. The reason is in the log.",
			"Could not restore the default settings. The reason is in the log."},
	} {
		if got := restoreRefusals(productMouse)[c.code]; got != c.product {
			t.Errorf("restore %s with the product's name: %q", c.code, got)
		}
		if got := restoreRefusals(givenMouse)[c.code]; got != c.given {
			t.Errorf("restore %s with a given name: %q", c.code, got)
		}
	}
}

// TestSwitchFailedNames: a switch that could not be saved for a cause
// Commander cannot name, for the G703 and the DisplayPad, by product name
// and by a given name.
func TestSwitchFailedNames(t *testing.T) {
	for _, c := range []struct {
		n    module.DeviceName
		on   bool
		want string
	}{
		{productMouse, false, "Could not switch off the G703. The reason is in the log."},
		{productMouse, true, "Could not switch on the G703. The reason is in the log."},
		{givenMouse, false, "Could not switch off My mouse. The reason is in the log."},
		{productPad, false, "Could not switch off the DisplayPad. The reason is in the log."},
		{givenPad, true, "Could not switch on My pad. The reason is in the log."},
	} {
		if got := switchFailedText(c.on, c.n, os.ErrPermission); got != c.want {
			t.Errorf("%+v on=%v: %q, want %q", c.n, c.on, got, c.want)
		}
	}
}

// TestMouseRefusalFollowsARename: the refusal of a save names the G703 as
// it is named at that moment, without a new Service.
func TestMouseRefusalFollowsARename(t *testing.T) {
	s, reg := mouseModuleService(t, writeFolder(t), false)
	refuse := func() string {
		p := profileOf(t, call(t, s, "mouse", `{"device":"g703"}`))
		setButton(p, 2, map[string]any{"kind": "macro"})
		m := call(t, s, "saveMouse", saveMouseArgs(t, p))
		if m["refused"] != "value" {
			t.Fatalf("saveMouse answered %v", m)
		}
		return m["error"].(string)
	}
	if got := refuse(); got != "Could not save. The G703 can't store this setting." {
		t.Fatalf("before the rename: %q", got)
	}
	if err := reg.Rename("g703", "My mouse"); err != nil {
		t.Fatal(err)
	}
	if got := refuse(); got != "Could not save. My mouse can't store this setting." {
		t.Fatalf("after the rename: %q", got)
	}
	// A restore's own text too.
	if got := s.refusal("restoreMouseDefaults", mouse.ErrReadBack, restoreRefusals, nil)["error"]; got != "Could not restore the default settings. My mouse did not accept the changes." {
		t.Fatalf("restore after the rename: %q", got)
	}
	if got := s.refusal("saveMouse", g703.ErrFixed, nil, nil)["error"]; got != "Could not save. Left click and Right click can't be changed." {
		t.Fatalf("fixed after the rename: %q", got)
	}
	// Back to the product's name.
	if err := reg.Rename("g703", ""); err != nil {
		t.Fatal(err)
	}
	if got := refuse(); got != "Could not save. The G703 can't store this setting." {
		t.Fatalf("back to the product's name: %q", got)
	}
}

// TestPadNotAvailableFollowsARename: the refusal of a call on a DisplayPad
// whose module is off names it as it is named at that moment.
func TestPadNotAvailableFollowsARename(t *testing.T) {
	s, reg, _ := moduleService(t, writeFolder(t), true)
	refused := func(name, args string) string {
		_, err := s.Handle(t.Context(), name, []byte(args))
		if err == nil {
			t.Fatalf("%s answered", name)
		}
		return err.Error()
	}
	const one = `{"device":"displaypad","profile":"desktop"}`
	const sides = `{"sides":[{"device":"displaypad","profile":"desktop","version":"","buttons":[]}]}`
	if got := refused("deviceProfile", one); got != "deviceProfile: the DisplayPad is not available" {
		t.Fatalf("before the rename: %q", got)
	}
	if got := refused("saveDeviceProfiles", sides); got != "saveDeviceProfiles: the DisplayPad is not available" {
		t.Fatalf("before the rename: %q", got)
	}
	if err := reg.Rename("displaypad", "My pad"); err != nil {
		t.Fatal(err)
	}
	if got := refused("deviceProfile", one); got != "deviceProfile: My pad is not available" {
		t.Fatalf("after the rename: %q", got)
	}
	if got := refused("saveDeviceProfiles", sides); got != "saveDeviceProfiles: My pad is not available" {
		t.Fatalf("after the rename: %q", got)
	}
}

// TestSetDeviceNotSavedNamesTheGivenName: a switch that could not be
// saved names the DisplayPad by the name the user gave it.
func TestSetDeviceNotSavedNamesTheGivenName(t *testing.T) {
	reg, err := module.NewRegistry([]module.Module{padmodule.Module{}},
		module.Settings{Names: map[string]string{"displaypad": "My pad"}},
		func(module.Settings) error { return os.ErrPermission })
	if err != nil {
		t.Fatal(err)
	}
	d := (&fake{}).deps(writeFolder(t))
	d.PadReload, d.Modules = func() {}, reg
	m := call(t, newService(t, d), "setDevice", `{"id":"displaypad","on":false}`)
	if m["ok"] != false || m["error"] != "Could not switch off My pad. The reason is in the log." {
		t.Fatalf("answer %v", m)
	}
}
