// SPDX-License-Identifier: GPL-2.0-or-later

package module

import (
	"testing"
	"time"
)

type localModule struct {
	*fakeModule
	board string
}

func (l localModule) Here(pc PC) (Module, bool) {
	if pc.Board != l.board {
		return nil, false
	}
	m := mod(string(l.info.ID), l.info.Order)
	m.info.Name = pc.Board
	return m, true
}

func TestFor(t *testing.T) {
	list := []Module{mod("a", 1), localModule{mod("board", 2), "Known board"}, mod("b", 3)}
	names := func(pc PC) (out string) {
		for _, m := range For(list, pc) {
			out += m.Info().Name + ";"
		}
		return out
	}
	if got := names(PC{Board: "Known board"}); got != "A;Known board;B;" {
		t.Errorf("on the known board: %s", got)
	}
	for _, other := range []string{"", "Other board"} {
		if got := names(PC{Board: other}); got != "A;B;" {
			t.Errorf("on %q: %s", other, got)
		}
	}
	if len(list) != 3 {
		t.Errorf("the list changed: %d modules", len(list))
	}
}

func TestSettingsOfAModuleNotHereAreKept(t *testing.T) {
	var saved Settings
	list := []Module{mod("a", 1), localModule{mod("board", 2), "Known board"}}
	set := Settings{Off: []string{"board"}, Names: map[string]string{"board": "My board"}}
	r, err := NewRegistry(For(list, PC{}), set, func(s Settings) error { saved = s; return nil })
	if err != nil {
		t.Fatal(err)
	}
	if r.Known("board") {
		t.Error("the board is there on another computer")
	}
	if err := r.SetOn("a", false, time.Second); err != nil {
		t.Fatal(err)
	}
	if len(saved.Off) != 2 || saved.Off[0] != "board" || saved.Names["board"] != "My board" {
		t.Errorf("saved %+v", saved)
	}
}
