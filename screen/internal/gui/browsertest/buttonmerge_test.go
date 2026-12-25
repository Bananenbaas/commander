// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"strings"
	"testing"
)

func init() {
	comparedTests = append(comparedTests, TestMergeOfMovedButtons, TestButtonThatTheFileMovedToo)
}

func placedAs(list string) []object {
	out := []object{}
	for i, title := range strings.Split(list, "") {
		if title != "-" {
			out = append(out, aButton(i, title, nil))
		}
	}
	return out
}

func TestMergeOfMovedButtons(t *testing.T) {
	p := open(t, screen{})
	for name, c := range byName(map[string]struct {
		was, mine, file, both string
		clash                 bool
	}{
		"nothing changed":                               {"A---", "A---", "A---", "A---", false},
		"moved here":                                    {"A---", "-A--", "A---", "-A--", false},
		"moved in the file":                             {"A---", "A---", "--A-", "--A-", false},
		"moved to the same place in both":               {"A---", "-A--", "-A--", "-A--", false},
		"moved to two places":                           {"A---", "-A--", "--A-", "-A--", true},
		"deleted here, moved in the file":               {"A---", "----", "--A-", "----", true},
		"moved here, deleted in the file":               {"A---", "-A--", "----", "-A--", false},
		"another one moved in the file":                 {"AB--", "A-B-", "-B-A", "--BA", false},
		"swapped here, moved in the file":               {"AB--", "BA--", "-BA-", "BA--", true},
		"moved here, swapped in the file":               {"A-C-", "-AC-", "C-A-", "-AC-", true},
		"moved here, the file moved two on":             {"A-C-", "-AC-", "--AC", "-AC-", true},
		"moved here to where the file moved another":    {"A--X", "-A-X", "AX--", "-A-X", true},
		"one of two that look the same":                 {"AA--", "A---", "-AA-", "--A-", false},
		"a copy here, moved in the file":                {"A---", "AA--", "--A-", "-AA-", false},
		"moved here, and the file has a copy beside it": {"A---", "-A--", "A-A-", "-AA-", false},
	}) {
		t.Run(name, func(t *testing.T) {
			lists := []string{text(t, placedAs(c.was)), text(t, placedAs(c.mine)), text(t, placedAs(c.file))}
			args := strings.Join(lists, ", ")
			var both string
			var clash bool
			p.js(`(function (list) {
				return [0, 1, 2, 3].map(function (i) {
					return list.filter(function (b) { return b.position === i; }).map(function (b) { return b.title; }).join("") || "-";
				}).join("");
			}(CommanderButtonDraft.rebase(`+args+`)))`, &both)
			p.js("CommanderButtonDraft.clash("+args+")", &clash)
			same(t, "the buttons", both, c.both)
			same(t, "it is told", clash, c.clash)
		})
	}
}

func TestButtonThatTheFileMovedToo(t *testing.T) {
	file := aProfile("b2", aButton(5, "Lights", nil), aButton(1, "Horn", nil), aButton(2, "Map", nil))
	each(t, map[string]struct {
		do           func(*page)
		shown, saved string
	}{
		"moved":                  {func(p *page) { p.dragAndDrop(at(0), at(8), still) }, "- Horn Map - - - - - Lights - - -", "1:1 Horn, 1:2 Map, 1:8 Lights"},
		"deleted":                {func(p *page) { p.deleteAt(0) }, "- Horn Map - - - - - - - - -", "1:1 Horn, 1:2 Map"},
		"moved to the other one": {func(p *page) { p.sendsToThePad(moveButton, 5, nil) }, "- Horn Map - - - - - - - - -", "1:1 Horn, 1:2 Map and displaypad desktop"},
	}, func(t *testing.T, c struct {
		do           func(*page)
		shown, saved string
	}) {
		p := threeButtons(t)
		c.do(p)
		p.next("saveDeviceProfile", object{"file": "save.changed"})
		p.next("saveDeviceProfiles", object{"file": "save.changed"})
		p.next("deviceProfile", file)
		p.fromNow()
		clicking(saveButton)(p)
		same(t, "the number of saves", len(p.saves()), 1)
		same(t, "the lines", p.say(".bnote"), outsideLine+" / "+dragHint)
		same(t, "the buttons", p.titlesShown(), c.shown)
		p.fromNow()
		clicking(saveButton)(p)
		if saves := strings.Join(p.saves(), " | "); !strings.HasPrefix(saves, "kb7 1 b2: "+c.saved) {
			t.Errorf("the next saves are %q, want %q", saves, c.saved)
		}
		p.bar("in the end", "")
	})
}
