// SPDX-License-Identifier: GPL-2.0-or-later

//go:build pretend

package main

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/guestdevices"
)

func TestThePretendDevicesAreOnlyInAPortableStart(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "commander.exe")
	for _, c := range []struct {
		exe, sum string
		portable bool
		want     bool
	}{{exe, "aa", true, true}, {exe, "aa", false, false}, {exe, "", true, false}, {"", "aa", true, false}} {
		pretendSum = c.sum
		p, ok := pretendProgram(c.exe, c.portable)
		if ok != c.want {
			t.Errorf("%+v: %v", c, ok)
		}
		if !ok {
			continue
		}
		o := guestdevices.Options{}
		p.takes(&o)
		path, sum, isThere := o.Program()
		if path != beside(exe, "commander-devices-pretend.exe") || sum != c.sum || !isThere || !slices.Contains(o.Args, beside(exe, "pretend.txt")) {
			t.Errorf("%s %s %v %q", path, sum, isThere, o.Args)
		}
		if list, err := o.Plugged([]uint16{0x1532}); len(list) != 4 || err != nil {
			t.Errorf("plugged in: %v, %v", list, err)
		}
		for _, name := range []string{"keyboard", "mouse", "read_only_mouse", "controller"} {
			if !slices.Contains(o.Args, name) {
				t.Errorf("no %s in %q", name, o.Args)
			}
		}
	}
	pretendSum = ""
}

func TestAPretendPlugIsSeen(t *testing.T) {
	pretendSum = "aa"
	defer func() { pretendSum = "" }()
	p, _ := pretendProgram("commander.exe", true)
	ctx, cancel := context.WithTimeout(t.Context(), 5*pretendLook/2)
	defer cancel()
	began, times := time.Now(), 0
	p.follows(ctx, func() { times++ })
	if times != 2 {
		t.Errorf("told %d times in %v", times, time.Since(began))
	}
}
