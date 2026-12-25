// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

func meanwhile(t *testing.T, write int, change func()) {
	t.Helper()
	orig, writes := newSaveWriter, 0
	t.Cleanup(func() { newSaveWriter = orig })
	newSaveWriter = func(dir string) *writer {
		w := newWriter(dir)
		if write == 0 && change != nil {
			change()
			change = nil
		}
		next := w.writeFile
		w.writeFile = func(path string, data []byte) error {
			if writes++; writes == write && change != nil {
				change()
				change = nil
			}
			return next(path, data)
		}
		return w
	}
}

func byCommander(t *testing.T, encode func() ([]byte, error)) string {
	t.Helper()
	data, err := encode()
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestASaveLosesNoChangeThatComesWhileItWorks(t *testing.T) {
	const pad = "devices/displaypad/profiles/sc.toml"
	eject := layout.PadButton{Position: 0, Title: "Eject", Action: []string{"plugin sc eject"}, ConfirmOff: []string{"plugin sc eject"}}
	held := eject
	held.ConfirmOff = nil
	padFile := func(b layout.PadButton) string {
		return byCommander(t, (&layout.PadFile{Buttons: []layout.PadButton{b}}).Encode)
	}
	lit := func(rel, data string) string { return data + "# Another program was here.\n" }
	for name, save := range map[string]struct {
		rel  string
		news func(rel, now string) string
		save func(dir string) (Result, error)
	}{
		"the DisplayPad's buttons": {pad, func(string, string) string { return padFile(held) }, func(dir string) (Result, error) {
			f, _ := PadFile(dir, "sc.toml")
			return SavePadButtons(dir, "sc.toml", PadButtonsVersion(f), append(f.Buttons, layout.PadButton{Position: 1, Action: []string{"A"}}))
		}},
		"the KB7's buttons": {scRel, lit, func(dir string) (Result, error) {
			buttons, base := buttonsOf(t, dir, scRel)
			return SaveButtons(dir, 1, base, without(buttons, 1, 1))
		}},
		"two sides, the first": {scRel, lit, func(dir string) (Result, error) {
			sc, scBase := buttonsOf(t, dir, scRel)
			f, _ := PadFile(dir, "sc.toml")
			res, err := SaveSides(dir, []Side{{Slot: 1, Base: scBase, Buttons: without(sc, 1, 1)}, {Pad: "sc.toml", Base: PadButtonsVersion(f)}})
			return res.Result, err
		}},
		"two sides, the last": {pad, func(string, string) string { return padFile(held) }, func(dir string) (Result, error) {
			sc, scBase := buttonsOf(t, dir, scRel)
			f, _ := PadFile(dir, "sc.toml")
			res, err := SaveSides(dir, []Side{{Slot: 1, Base: scBase, Buttons: without(sc, 1, 1)}, {Pad: "sc.toml", Base: PadButtonsVersion(f)}})
			return res.Result, err
		}},
		"a game profile": {"profiles/kb7-sc.toml", lit, func(dir string) (Result, error) {
			_, res, err := SaveGame(dir, "profiles/kb7-sc.toml", fileVersion(t, dir, "profiles/kb7-sc.toml"), GameEdit{Name: "Flying", Program: "x.exe", KB7: kb7(1)})
			return res, err
		}},
		"the buttons that name a renamed game profile": {pad, func(string, string) string { return padFile(held) }, func(dir string) (Result, error) {
			f := &layout.PadFile{Buttons: []layout.PadButton{eject, {Position: 3, Action: []string{"game SC"}}}}
			mustWrite(t, filepath.Join(dir, filepath.FromSlash(pad)), []byte(byCommander(t, f.Encode)))
			_, res, err := SaveGame(dir, "profiles/kb7-sc.toml", fileVersion(t, dir, "profiles/kb7-sc.toml"), GameEdit{Name: "Flying", Program: "x.exe", KB7: kb7(1)})
			return res, err
		}},
		"the default game profile": {"profiles/kb7-sc.toml", lit, func(dir string) (Result, error) {
			mustPut(t, dir, "profiles/kb7-sc.toml", "name = \"SC\"\nprogram = \"x.exe\"\n[devices]\nkb7 = 1\n")
			return SetDefault(dir, "profiles/kb7-sc.toml", fileVersion(t, dir, "profiles/kb7-sc.toml"), false)
		}},
	} {
		for write, when := range []string{"before the first file is written", "while the first file is written"} {
			t.Run(name+", "+when, func(t *testing.T) {
				dir := handFolder(t)
				mustPut(t, dir, pad, padFile(eject))
				var after map[string]string
				want := ""
				meanwhile(t, write, func() {
					data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(save.rel)))
					if err != nil {
						t.Fatal(err)
					}
					want = save.news(save.rel, string(data))
					mustWrite(t, filepath.Join(dir, filepath.FromSlash(save.rel)), []byte(want))
					after = snapshot(t, dir)
				})
				res, err := save.save(dir)
				if !errors.Is(err, ErrChanged) {
					t.Errorf("err = %v, want ErrChanged", err)
				}
				got := snapshot(t, dir)
				if got[save.rel] != want {
					t.Errorf("the newer %s is gone:\n%s", save.rel, got[save.rel])
				}
				if res.Written {
					t.Error("Written = true after a save that wrote nothing")
				}
				for rel := range got {
					if strings.Contains(rel, ".tmp-") {
						t.Errorf("temporary file %s left behind", rel)
					}
				}
				if write == 0 && !reflect.DeepEqual(got, after) {
					t.Errorf("the folder changed: %v, want %v", keys(got), keys(after))
				}
			})
		}
	}
}

func TestASaveOfAFileThatWasNotThereYet(t *testing.T) {
	dir := handFolder(t)
	news := "[[button]]\nposition = 4\naction = [\"A\"]\n"
	meanwhile(t, 0, func() { mustPut(t, dir, "devices/displaypad/profiles/sc.toml", news) })
	if _, err := SavePadButtons(dir, "sc.toml", PadButtonsVersion(&layout.PadFile{}), nil); !errors.Is(err, ErrChanged) {
		t.Errorf("err = %v, want ErrChanged", err)
	}
	if got := snapshot(t, dir)["devices/displaypad/profiles/sc.toml"]; got != news {
		t.Errorf("the file that came in between: %q", got)
	}
}

func TestPuttingAFileBackLosesNoNewerChange(t *testing.T) {
	const pad = "devices/displaypad/profiles/sc.toml"
	for name, wasThere := range map[string]bool{"a file that was there": true, "a file that the save made": false} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if wasThere {
				mustPut(t, dir, pad, "old")
			}
			mustPut(t, dir, scRel, "old")
			writes := []Write{{Rel: pad, Data: []byte("saved"), had: had([]byte("old"))}, {Rel: scRel, Data: []byte("saved"), had: had([]byte("old"))}}
			if !wasThere {
				writes[0].had = had(nil)
			}
			meanwhile(t, 2, func() {
				mustPut(t, dir, pad, "newer")
				mustPut(t, dir, scRel, "newer")
			})
			if err := commitAll(dir, writes, &Result{}); !errors.Is(err, ErrChanged) {
				t.Errorf("err = %v, want ErrChanged", err)
			}
			if got := snapshot(t, dir); got[pad] != "newer" || got[scRel] != "newer" {
				t.Errorf("a newer change is gone: %q and %q", got[pad], got[scRel])
			}
		})
	}
}

func mustPut(t *testing.T, dir, rel, data string) {
	t.Helper()
	at := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, at, []byte(data))
}
