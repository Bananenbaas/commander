// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

func TestATitleThatDoesNotFitIsNotCopied(t *testing.T) {
	long := strings.Repeat("W", 40)
	at := func(positions ...int) (out []layout.PadButton) {
		for _, p := range positions {
			out = append(out, layout.PadButton{Position: p, Title: long, Action: []string{"N"}})
		}
		return out
	}
	const none = -1
	for _, c := range []struct {
		name       string
		had, wants []layout.PadButton
		refused    int
	}{
		{"it stays", at(2), at(2), none},
		{"it moves", at(2), at(5), none},
		{"two that stay", at(2, 3), at(3, 2), none},
		{"one stays and one moves", at(2, 3), at(7, 2), none},
		{"a copy after it", at(2), at(2, 5), 5},
		{"a copy before it", at(2), at(1, 2), 1},
		{"it moves and a copy comes", at(2), at(5, 6), 6},
		{"a third", at(2, 3), at(0, 2, 3), 0},
	} {
		text := ""
		for _, b := range c.had {
			text += fmt.Sprintf("[[button]]\nposition = %d\ntitle = %q\naction = [\"N\"]\n", b.Position, long)
		}
		for how, save := range map[string]func(dir, base string) error{
			"alone": func(dir, base string) error {
				_, err := SavePadButtons(dir, "sc.toml", base, c.wants)
				return err
			},
			"together": func(dir, base string) error {
				_, err := SaveSides(dir, []Side{{Pad: "sc.toml", Base: base, PadButtons: c.wants}})
				return err
			},
		} {
			dir := folder(t, map[string]string{"devices/displaypad/profiles/sc.toml": text})
			f, err := PadFile(dir, "sc.toml")
			if err != nil {
				t.Fatal(err)
			}
			got := none
			var be *ButtonError
			if err = save(dir, PadButtonsVersion(f)); errors.As(err, &be) {
				got = be.Position
			}
			if got != c.refused || (err == nil) != (c.refused == none) {
				t.Errorf("%s, saved %s: %v, want the title at %d refused", c.name, how, err, c.refused)
			}
		}
	}
}
