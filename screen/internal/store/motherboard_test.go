// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

const (
	boardRel  = "devices/motherboard/settings.toml"
	boardName = "X570 AORUS MASTER"
)

func boardZone(id, color string) layout.BoardZone {
	return layout.BoardZone{ID: id, Effect: "color", Color: color, Brightness: 100, Speed: 3}
}

func TestSaveMotherboard(t *testing.T) {
	dir := folder(t, nil)
	res, err := SaveMotherboard(dir, boardName, []layout.BoardZone{boardZone("pcie", "#FF0000")})
	if err != nil || !res.Written || res.Change != Reload || len(res.Backups) != 0 {
		t.Fatalf("%+v, %v", res, err)
	}
	if got := snapshot(t, dir); len(got) != 1 || strings.Contains(got[boardRel], "d_led") {
		t.Errorf("the folder holds %v", got)
	}
	if res, err = SaveMotherboard(dir, boardName, []layout.BoardZone{boardZone("pcie", "#00FF00"), boardZone("d_led", "#0000FF")}); err != nil || len(res.Backups) != 0 {
		t.Fatalf("over its own file: %+v, %v", res, err)
	}
	f, err := MotherboardSettings(dir)
	want := []layout.BoardZone{boardZone("pcie", "#00FF00"), boardZone("d_led", "#0000FF")}
	if err != nil || !reflect.DeepEqual(f.Zones(boardName), want) {
		t.Errorf("read back %+v, %v", f, err)
	}
}

func TestSaveMotherboardKeepsTheRest(t *testing.T) {
	dir := folder(t, nil)
	other := []layout.BoardZone{boardZone("d_led", "#111111")}
	if _, err := SaveMotherboard(dir, "Other board", other); err != nil {
		t.Fatal(err)
	}
	if _, err := SaveMotherboard(dir, boardName, []layout.BoardZone{boardZone("later_zone", "#222222")}); err != nil {
		t.Fatal(err)
	}
	if _, err := SaveMotherboard(dir, boardName, []layout.BoardZone{boardZone("pcie", "#FF0000")}); err != nil {
		t.Fatal(err)
	}
	f, err := MotherboardSettings(dir)
	if err != nil || !reflect.DeepEqual(f.Zones("Other board"), other) {
		t.Errorf("the other board: %+v, %v", f, err)
	}
	if want := []layout.BoardZone{boardZone("later_zone", "#222222"), boardZone("pcie", "#FF0000")}; !reflect.DeepEqual(f.Zones(boardName), want) {
		t.Errorf("this board: %+v", f.Zones(boardName))
	}
}

func TestSaveMotherboardRefuses(t *testing.T) {
	dir := folder(t, nil)
	bad := boardZone("pcie", "red")
	if _, err := SaveMotherboard(dir, boardName, []layout.BoardZone{bad}); err == nil {
		t.Error("a bad color was saved")
	}
	if _, err := SaveMotherboard(dir, " ", nil); err == nil {
		t.Error("a board without a name was saved")
	}
	if got := snapshot(t, dir); len(got) != 0 {
		t.Errorf("a refused save wrote %v", got)
	}
}

func TestSaveMotherboardLeavesADamagedFile(t *testing.T) {
	const hand = "[[board]]\nname = \"X570 AORUS MASTER\"\nbrightness = 3\n"
	dir := folder(t, map[string]string{boardRel: hand})
	_, err := SaveMotherboard(dir, boardName, []layout.BoardZone{boardZone("pcie", "#FF0000")})
	var damaged *DamagedError
	if !errors.As(err, &damaged) || !strings.HasPrefix(err.Error(), boardRel+" has an error, fix it first: ") {
		t.Errorf("error %v", err)
	}
	if got := snapshot(t, dir); len(got) != 1 || got[boardRel] != hand {
		t.Errorf("the folder holds %v", got)
	}
}

func TestSaveMotherboardBacksUpAHandEdit(t *testing.T) {
	const hand = "# mine\n[[board]]\nname = \"X570 AORUS MASTER\"\n"
	dir := folder(t, map[string]string{boardRel: hand})
	res, err := SaveMotherboard(dir, boardName, []layout.BoardZone{boardZone("pcie", "#FF0000")})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Backups) != 1 || snapshot(t, dir)[res.Backups[0]] != hand {
		t.Errorf("backups %v, want the file as it was", res.Backups)
	}
}

func TestAFailedWriteLeavesTheOldMotherboardFile(t *testing.T) {
	dir := folder(t, nil)
	if _, err := SaveMotherboard(dir, boardName, []layout.BoardZone{boardZone("pcie", "#FF0000")}); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, dir)
	was := newSaveWriter
	newSaveWriter = func(abs string) *writer {
		w := was(abs)
		w.rename = func(string, string) error { return errors.New("in use") }
		return w
	}
	t.Cleanup(func() { newSaveWriter = was })
	if _, err := SaveMotherboard(dir, boardName, []layout.BoardZone{boardZone("pcie", "#00FF00")}); err == nil {
		t.Error("a failed write gave no error")
	}
	if got := snapshot(t, dir); !reflect.DeepEqual(got, before) {
		t.Errorf("the folder holds %v, want %v", got, before)
	}
}

func TestSaveMotherboardKeepsWhatWasNotChanged(t *testing.T) {
	dir := folder(t, nil)
	if _, err := SaveMotherboard(dir, boardName, []layout.BoardZone{boardZone("pcie", "#FF0000")}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ change, want layout.BoardZone }{
		{layout.BoardZone{ID: "pcie", Brightness: 40}, layout.BoardZone{ID: "pcie", Effect: "color", Color: "#FF0000", Brightness: 40, Speed: 3}},
		{layout.BoardZone{ID: "pcie", Color: "#00FF00"}, layout.BoardZone{ID: "pcie", Effect: "color", Color: "#00FF00", Brightness: 40, Speed: 3}},
		{layout.BoardZone{ID: "pcie", Speed: 5}, layout.BoardZone{ID: "pcie", Effect: "color", Color: "#00FF00", Brightness: 40, Speed: 5}},
		{layout.BoardZone{ID: "pcie", Effect: "breathing"}, layout.BoardZone{ID: "pcie", Effect: "breathing", Color: "#00FF00", Brightness: 40, Speed: 5}},
	} {
		if _, err := SaveMotherboard(dir, boardName, []layout.BoardZone{c.change}); err != nil {
			t.Fatalf("%+v: %v", c.change, err)
		}
		f, err := MotherboardSettings(dir)
		if err != nil || !reflect.DeepEqual(f.Zones(boardName), []layout.BoardZone{c.want}) {
			t.Errorf("%+v: read back %+v, %v; want %+v", c.change, f, err, c.want)
		}
	}
	if _, err := SaveMotherboard(dir, boardName, []layout.BoardZone{{ID: "d_led", Effect: "color"}}); err != nil {
		t.Fatal(err)
	}
	f, err := MotherboardSettings(dir)
	if err != nil || len(f.Zones(boardName)) != 2 || f.Zones(boardName)[1] != boardZone("d_led", "#FFFFFF") {
		t.Errorf("a zone never set: %+v, %v", f, err)
	}
	before := snapshot(t, dir)
	if _, err := SaveMotherboard(dir, boardName, []layout.BoardZone{{ID: "led_c", Brightness: 40}}); err == nil {
		t.Error("a zone without an effect was saved")
	}
	if got := snapshot(t, dir); !reflect.DeepEqual(got, before) {
		t.Errorf("a refused save wrote %v", got)
	}
}
