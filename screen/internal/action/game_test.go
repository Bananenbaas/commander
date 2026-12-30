// SPDX-License-Identifier: GPL-2.0-or-later

package action

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestParseGameStep(t *testing.T) {
	for in, name := range map[string]string{
		"game Star Citizen":    "Star Citizen",
		"Game   Desktop  ":     "Desktop",
		"game DayZ":            "DayZ",
		"game Elite: the game": "Elite: the game",
	} {
		got, err := ParseStep(in)
		if err != nil {
			t.Fatalf("%q: %v", in, err)
		}
		if want := (SwitchGame{Name: name}); !reflect.DeepEqual(got, want) {
			t.Fatalf("%q: got %#v, want %#v", in, got, want)
		}
		text, err := FormatStep(got)
		if err != nil || text != "game "+name {
			t.Fatalf("format %q: %q %v", in, text, err)
		}
		back, err := ParseStep(text)
		if err != nil || !reflect.DeepEqual(back, got) {
			t.Fatalf("read back %q: %#v %v", text, back, err)
		}
	}
	if _, err := ParseStep("game"); err == nil || !strings.Contains(err.Error(), "needs the name of a game profile") {
		t.Fatalf("game without a name: %v", err)
	}
	for _, bad := range []SwitchGame{{""}, {" Desktop"}, {"Desktop "}, {"Two\nlines"}} {
		if _, err := FormatStep(bad); err == nil {
			t.Errorf("%q formatted", bad.Name)
		}
	}
}

func TestTapGameStep(t *testing.T) {
	r := &recorder{}
	var got []string
	e := &Executor{Keys: NewKeys(r), L: r, Sleep: func(context.Context, time.Duration) {}, Game: func(name string) error {
		got = append(got, name)
		return nil
	}}
	if err := e.Tap(context.Background(), []Step{SwitchGame{"Star Citizen"}, SwitchGame{"Desktop"}}, Press{}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, []string{"Star Citizen", "Desktop"}) {
		t.Fatalf("got %v", got)
	}
	none := &Executor{Keys: NewKeys(r), L: r, Sleep: func(context.Context, time.Duration) {}}
	if err := none.Tap(context.Background(), []Step{SwitchGame{"Desktop"}}, Press{}); !errors.Is(err, errNoGames) {
		t.Fatalf("without game profiles: %v", err)
	}
}
