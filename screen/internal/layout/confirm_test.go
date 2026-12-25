// SPDX-License-Identifier: GPL-2.0-or-later

package layout

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
)

var ejectStep = action.Plugin{Plugin: "star-citizen", Action: "eject"}

func confirmFolder(t *testing.T, button string) string {
	t.Helper()
	dir := t.TempDir()
	for rel, text := range map[string]string{
		"profiles/desktop.toml":                    "[devices]\nkb7 = 0\n",
		"devices/kb7/profiles/desktop.toml":        "[[button]]\npage = 1\nposition = 0\n" + button,
		"devices/displaypad/profiles/desktop.toml": "[[button]]\nposition = 0\n" + button,
	} {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func pressesOf(t *testing.T, dir string) map[string]action.Press {
	t.Helper()
	cfg, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	pad, err := LoadPad(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	return map[string]action.Press{"kb7": cfg.Profiles[0].Buttons[0].Press(), "displaypad": pad.Buttons["desktop.toml"][0].Press()}
}

func TestConfirmOffInTheFilesOfEveryDevice(t *testing.T) {
	eject := []action.Plugin{ejectStep}
	for name, tt := range map[string]struct {
		button string
		want   action.Press
	}{
		"nothing said":         {`action = ["plugin star-citizen eject"]`, action.Press{}},
		"switched off":         {"action = [\"plugin star-citizen eject\"]\nconfirm_off = [\"plugin star-citizen eject\"]", action.Press{Off: eject}},
		"an empty list":        {"action = [\"plugin star-citizen eject\"]\nconfirm_off = []", action.Press{}},
		"another action":       {"action = [\"plugin star-citizen destruct\"]\nconfirm_off = [\"plugin star-citizen eject\"]", action.Press{}},
		"another plugin":       {"action = [\"plugin other eject\"]\nconfirm_off = [\"plugin star-citizen eject\"]", action.Press{}},
		"no step at all":       {"action = [\"N\"]\nconfirm_off = [\"eject\"]", action.Press{}},
		"one of two":           {"action = [\"plugin star-citizen destruct\", \"plugin star-citizen eject\"]\nconfirm_off = [\"plugin star-citizen eject\"]", action.Press{Off: eject}},
		"a hold beside it":     {"action = [\"plugin star-citizen eject\"]\nconfirm_off = [\"plugin star-citizen eject\"]\nconfirm = \"hold 2s\"", action.Press{Confirm: 2 * time.Second, Off: eject}},
		"a key that is no off": {"action = [\"N\"]\nconfirm_off = [\"N\"]", action.Press{}},
	} {
		t.Run(name, func(t *testing.T) {
			for device, got := range pressesOf(t, confirmFolder(t, tt.button)) {
				if !reflect.DeepEqual(got, tt.want) {
					t.Errorf("%s: %+v, want %+v", device, got, tt.want)
				}
			}
		})
	}
}

func TestConfirmOffThatIsNoListDoesNotLoad(t *testing.T) {
	for _, bad := range []string{`"plugin star-citizen eject"`, "true", "[1]", "[[\"plugin star-citizen eject\"]]"} {
		dir := confirmFolder(t, "action = [\"plugin star-citizen eject\"]\nconfirm_off = "+bad)
		if _, err := Load(dir); err == nil {
			t.Errorf("the KB7 loads with confirm_off = %s", bad)
		}
		if _, err := LoadPad(dir, nil); err == nil {
			t.Errorf("the DisplayPad loads with confirm_off = %s", bad)
		}
	}
}

func TestConfirmOffIsKeptInTheFiles(t *testing.T) {
	b := FileButton{Page: 1, Position: 0, Action: []string{"plugin star-citizen eject"}, ConfirmOff: []string{"plugin star-citizen eject"}}
	kb7, err := (&ProfileFile{Buttons: []FileButton{b}}).Encode()
	if err != nil {
		t.Fatal(err)
	}
	pad, err := (&PadFile{Buttons: []PadButton{PadButtonOf(b)}}).Encode()
	if err != nil {
		t.Fatal(err)
	}
	for _, data := range [][]byte{kb7, pad} {
		if !strings.Contains(string(data), "\nconfirm_off = [\"plugin star-citizen eject\"]\n") {
			t.Errorf("the file lacks confirm_off:\n%s", data)
		}
	}
	f, err := DecodePadFile(pad)
	if err != nil || !reflect.DeepEqual(f.Buttons[0].File(), b) {
		t.Errorf("read back %+v, %v", f, err)
	}
	b.ConfirmOff = nil
	if data, _ := (&ProfileFile{Buttons: []FileButton{b}}).Encode(); strings.Contains(string(data), "confirm_off") {
		t.Errorf("a file that needs no confirm_off has it:\n%s", data)
	}
}

func TestACopyAsksToHoldAgain(t *testing.T) {
	was := []FileButton{{Page: 1, ConfirmOff: []string{"plugin a b"}, Action: []string{"plugin a b"}}, {Page: 2, Action: []string{"N"}}}
	got := HoldingAgain(was)
	if got[0].ConfirmOff != nil || got[0].Action[0] != "plugin a b" || got[1].Page != 2 {
		t.Errorf("got %+v", got)
	}
	if was[0].ConfirmOff == nil {
		t.Error("the button that was copied lost its own choice")
	}
}
