// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"errors"
	"reflect"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

func TestALateSaveStaysOutOfTheGameProfileThatTookThePlace(t *testing.T) {
	for name, save := range map[string]func(dir string, was *layout.File) error{
		"the buttons": func(dir string, was *layout.File) error {
			_, err := SaveButtons(dir, 1, ButtonsVersion("devices/kb7/"+starCitizen, was), nil)
			return err
		},
		"the lighting": func(dir string, was *layout.File) error {
			_, err := SaveProfile(dir, 1, map[string]string{"light": LightVersion("devices/kb7/"+starCitizen, was)}, Edit{Light: lightPtr(nil)})
			return err
		},
		"several game profiles": func(dir string, was *layout.File) error {
			_, err := SaveSides(dir, []Side{{Slot: 1, Base: ButtonsVersion("devices/kb7/"+starCitizen, was)}})
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := wholeFolder(t, nil)
			_, data, err := LayoutFile(dir, 1)
			if err != nil {
				t.Fatal(err)
			}
			was, err := layout.DecodeFile(data)
			if err != nil {
				t.Fatal(err)
			}
			was.Buttons = layout.HoldingAgain(was.Buttons)
			file, res := duplicated(t, dir, starCitizen, false)
			if _, _, err := SaveGame(dir, starCitizen, fileVersion(t, dir, starCitizen), GameEdit{Name: "Star Citizen", Program: "sc.exe"}); err != nil {
				t.Fatal(err)
			}
			if _, _, err := SaveGame(dir, file, res.Version, GameEdit{Name: "Star Citizen copy", KB7: kb7(1)}); err != nil {
				t.Fatal(err)
			}
			before := snapshot(t, dir)
			if err := save(dir, was); !errors.Is(err, ErrChanged) {
				t.Errorf("err = %v, want ErrChanged", err)
			}
			if !reflect.DeepEqual(snapshot(t, dir), before) {
				t.Error("the save went to the game profile that took the place")
			}
		})
	}
}
