// SPDX-License-Identifier: GPL-2.0-or-later

package picture

import (
	"strings"
	"testing"
	"time"
)

func TestAVeryLongTitleIsCutAtOnce(t *testing.T) {
	const most = 1 << 20
	for name, title := range map[string]string{
		"one line":       strings.Repeat("Wa", most/2),
		"a long value":   "Speed\n" + strings.Repeat("Wa", most/2),
		"a long name":    strings.Repeat("Wa", most/2) + "\n85%",
		"nothing to see": strings.Repeat("\u200b", most/3),
	} {
		done := make(chan string, 1)
		began := time.Now()
		go func() {
			cut, err := CutTitle(Style{Title: title})
			if err != nil {
				t.Error(err)
			}
			FitTitle(Style{Title: title})
			done <- cut
		}()
		select {
		case cut := <-done:
			if len(cut) > 60 && name != "nothing to see" {
				t.Errorf("%s: %d bytes are left", name, len(cut))
			}
			t.Logf("%s: %v", name, time.Since(began))
		case <-time.After(20 * time.Second):
			t.Errorf("%s: still busy after 20 s", name)
		}
	}
}

func TestACutKeepsTheLongestTextThatFits(t *testing.T) {
	for _, font := range Fonts() {
		for _, size := range allSizes {
			for _, title := range []string{"AVAVAVAVAVAVAVAVAVAVAVAVAVAVAV", "Toggle landing gear lights", "To. Ty, Yo. We, AVA To. Ty, Yo. We, AVA", "\u00c9\u00e9\u00e8 \u4e2d\u6587 \ufffd fi ffl \u200b\u200bWWWWWWWWWWWWWWWWW", strings.Repeat("i", 90)} {
				w, err := wordingOf(Style{Title: title, TitleSize: size, Font: font})
				if err != nil {
					t.Fatal(err)
				}
				want := ""
				for r := []rune(title); len(r) > 0 && want == ""; r = r[:len(r)-1] {
					if ok, err := w.fits(string(r), w.sizes[1]); err != nil {
						t.Fatal(err)
					} else if ok {
						want = string(r)
					}
				}
				if got := w.cut(title, w.sizes[1]); got != want {
					t.Errorf("%q in %q, size %q: %q, want %q", title, font, size, got, want)
				}
			}
		}
	}
}
