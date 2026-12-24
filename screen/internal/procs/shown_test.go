// SPDX-License-Identifier: GPL-2.0-or-later

package procs

import (
	"errors"
	"slices"
	"testing"
)

func TestShown(t *testing.T) {
	failed := errors.New("no list")
	running := []process{{1, "explorer.exe"}, {2, "RGBFusion.exe"}, {3, "rgbfusion.EXE"}, {4, "other.exe"}}
	cases := []struct {
		name    string
		desk    desktop
		want    bool
		wantErr error
	}{
		{"no window", desktop{running: running}, false, nil},
		{"windows of others only", desktop{running: running, visible: []uint32{1, 4, 9}}, false, nil},
		{"a window", desktop{running: running, visible: []uint32{1, 2}}, true, nil},
		{"a window of its second process", desktop{running: running, visible: []uint32{3}}, true, nil},
		{"not running", desktop{running: running[:1], visible: []uint32{1, 2}}, false, nil},
		{"no list of programs", desktop{runningErr: failed}, false, failed},
		{"no list of windows", desktop{running: running, visibleErr: failed}, false, failed},
		{"in another session", desktop{running: running, elsewhere: []uint32{3}}, false, ErrOtherSession},
		{"in another session and a window here", desktop{running: running, visible: []uint32{2}, elsewhere: []uint32{3}}, true, nil},
		{"another program in another session", desktop{running: running, elsewhere: []uint32{1, 4}}, false, nil},
		{"the session can't be read", desktop{running: running, sessionErr: failed}, false, failed},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := shown(c.desk.lists(), []string{RGBFusionApp})
			if !errors.Is(err, c.wantErr) {
				t.Fatalf("error %v, want %v", err, c.wantErr)
			}
			if err != nil {
				return
			}
			if on, ok := got[RGBFusionApp]; !ok || on != c.want {
				t.Errorf("got %v, want %v", got, c.want)
			}
		})
	}
}

func TestHere(t *testing.T) {
	failed := errors.New("no list")
	running := []process{{1, "explorer.exe"}, {2, "RGBFusion.exe"}, {3, "rgbfusion.EXE"}, {4, "SelLed.exe"}}
	for _, c := range []struct {
		name string
		desk desktop
		want []uint32
		err  error
	}{
		{"both", desktop{running: running}, []uint32{2, 3}, nil},
		{"one in another session", desktop{running: running, elsewhere: []uint32{3}}, []uint32{2}, nil},
		{"not running", desktop{running: running[:1]}, nil, nil},
		{"no list of programs", desktop{runningErr: failed}, nil, failed},
		{"the session can't be read", desktop{running: running, sessionErr: failed}, nil, failed},
	} {
		got, err := here(c.desk.lists(), RGBFusionApp)
		if !errors.Is(err, c.err) || !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, %v, want %v, %v", c.name, got, err, c.want, c.err)
		}
	}
}

type desktop struct {
	running    []process
	visible    []uint32
	elsewhere  []uint32
	runningErr error
	visibleErr error
	sessionErr error
}

func (d desktop) lists() lists {
	set := func(ids []uint32) map[uint32]bool {
		m := map[uint32]bool{}
		for _, id := range ids {
			m[id] = true
		}
		return m
	}
	return lists{
		processes: func() ([]process, error) { return d.running, d.runningErr },
		visible:   func() (map[uint32]bool, error) { return set(d.visible), d.visibleErr },
		here:      func(id uint32) (bool, error) { return !set(d.elsewhere)[id], d.sessionErr },
	}
}
