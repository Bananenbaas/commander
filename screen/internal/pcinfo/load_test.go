// SPDX-License-Identifier: GPL-2.0-or-later

package pcinfo

import (
	"errors"
	"runtime"
	"testing"
	"time"
)

type fakeSource struct {
	idle, total uint64
	links       []link
	engines     map[string]float64
	diskIdle    float64
	looks       int
	closed      bool
	err         error
}

func (f *fakeSource) processor() (idle, total uint64, err error) { return f.idle, f.total, f.err }
func (f *fakeSource) memory() (float64, error)                   { return 37.4, f.err }
func (f *fakeSource) network() ([]link, error)                   { return f.links, f.err }
func (f *fakeSource) disk() (float64, bool, error)               { f.looks++; return f.diskIdle, f.looks > 1, f.err }
func (f *fakeSource) gpu() (map[string]float64, bool, error)     { return f.engines, true, f.err }
func (f *fakeSource) close()                                     { f.closed = true }

func TestLoads(t *testing.T) {
	f := &fakeSource{total: 1000, idle: 900, links: []link{{id: 1, bytes: 100, bits: 8000}, {id: 2, bytes: 5, bits: 0}}, diskIdle: 97}
	f.engines = map[string]float64{
		"pid_4_luid_0x0_0x1_phys_0_eng_0_engtype_3D": 20, "pid_9_luid_0x0_0x1_phys_0_eng_0_engtype_3D": 11,
		"pid_4_luid_0x0_0x1_phys_0_eng_3_engtype_Copy": 25,
	}
	at := time.Unix(1000, 0)
	r := Reader{from: f, now: func() time.Time { return at }}
	want := func(l Load, value int, ok bool) {
		t.Helper()
		if v, got, err := r.Percent(l); err != nil || got != ok || ok && v != value {
			t.Errorf("%s: %d %v %v, want %d %v", l, v, got, err, value, ok)
		}
	}
	want(CPU, 0, false)
	want(Network, 0, false)
	want(Memory, 37, true)
	want(Disk, 0, false)
	want(GPU, 0, false)
	at = at.Add(time.Second)
	f.total, f.idle = 2000, 1700
	f.links = []link{{id: 1, bytes: 350, bits: 8000}, {id: 2, bytes: 900, bits: 0}, {id: 3, bytes: 99999, bits: 10}}
	want(CPU, 20, true)
	want(Network, 25, true)
	want(Disk, 3, true)
	want(GPU, 31, true)
	at = at.Add(time.Second)
	want(CPU, 0, false)
	f.links = []link{{id: 1, bytes: 10, bits: 8000}}
	want(Network, 0, true)
	at = at.Add(time.Minute)
	f.total, f.idle = 9000, 1800
	for _, l := range []Load{CPU, Network, Disk, GPU} {
		want(l, 0, false)
	}
	f.err = errors.New("no")
	for _, l := range []Load{CPU, GPU, Disk, Network, Memory} {
		if _, ok, err := r.Percent(l); ok || err == nil {
			t.Errorf("%s: no error", l)
		}
	}
	if r.Close(); !f.closed {
		t.Error("not closed")
	}
}

func TestLocalTime(t *testing.T) {
	now := time.Now()
	want := time.Date(now.Year(), now.Month(), now.Day(), now.Hour(), now.Minute(), now.Second(), 0, time.UTC)
	if d := LocalTime().Sub(want).Abs(); d > 2*time.Second {
		t.Errorf("%v off", d)
	}
}

func TestRealLoads(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows only")
	}
	var r Reader
	defer r.Close()
	for i := range 3 {
		if i > 0 {
			time.Sleep(1100 * time.Millisecond)
		}
		for _, l := range []Load{CPU, GPU, Disk, Network, Memory} {
			v, ok, err := r.Percent(l)
			t.Logf("%s: %d %v %v", l, v, ok, err)
			if ok && (v < 0 || v > 100) {
				t.Errorf("%s: %d", l, v)
			}
			if i > 0 && (l == CPU || l == Memory) && (!ok || err != nil) {
				t.Errorf("%s: %v", l, err)
			}
		}
	}
}

func BenchmarkLoads(b *testing.B) {
	for _, l := range []Load{CPU, GPU, Disk, Network, Memory} {
		b.Run(string(l), func(b *testing.B) {
			var r Reader
			defer r.Close()
			for b.Loop() {
				r.Percent(l)
			}
		})
	}
}
