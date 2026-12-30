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

func TestParsePluginStep(t *testing.T) {
	got, err := ParseStep("plugin star-citizen gear_down")
	if err != nil {
		t.Fatal(err)
	}
	want := Plugin{Plugin: "star-citizen", Action: "gear_down"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v", got)
	}
	text, err := FormatStep(want)
	if err != nil || text != "plugin star-citizen gear_down" {
		t.Fatalf("format: %q %v", text, err)
	}
	for in, sub := range map[string]string{
		"plugin":                  "needs a plugin and an action",
		"plugin sc":               "needs a plugin and an action",
		"plugin sc gear extra":    "needs a plugin and an action",
		"plugin ../x gear":        "named by its folder",
		`plugin sc "gear down"`:   "action id",
		"plugin sc " + long + "x": "action id",
	} {
		if _, err := ParseStep(in); err == nil || !strings.Contains(err.Error(), sub) {
			t.Errorf("%q: err = %v, want containing %q", in, err, sub)
		}
	}
}

var long = strings.Repeat("a", MaxIDLen)

func TestValidID(t *testing.T) {
	for _, ok := range []string{"a", "Star_Citizen-2", long} {
		if !ValidID(ok) {
			t.Errorf("%q refused", ok)
		}
	}
	for _, bad := range []string{"", "a b", "a.b", "../a", long + "a", "é"} {
		if ValidID(bad) {
			t.Errorf("%q taken", bad)
		}
	}
}

func TestTapPluginStep(t *testing.T) {
	r := &recorder{}
	e := &Executor{Keys: NewKeys(r), L: r, Sleep: func(context.Context, time.Duration) {}, Plugins: &fakePlugins{log: r}}
	if err := e.Tap(context.Background(), []Step{Plugin{"sc", "gear"}, Plugin{"sc", "lights"}}, Press{}); err != nil {
		t.Fatal(err)
	}
	check(t, r, "action gear", "action lights")
	none := &Executor{Keys: NewKeys(r), L: r, Sleep: func(context.Context, time.Duration) {}}
	if err := none.Tap(context.Background(), []Step{Plugin{"sc", "gear"}}, Press{}); !errors.Is(err, errNoPlugins) {
		t.Fatalf("without plugins: %v", err)
	}
}
