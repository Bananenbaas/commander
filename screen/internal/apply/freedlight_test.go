// SPDX-License-Identifier: GPL-2.0-or-later

package apply

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/defaults"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/ledger"
	"github.com/Bananenbaas/commander/screen/internal/proto"
)

func litProf(t *testing.T, p byte, name string) layout.Profile {
	pr := namedProf(p, name, btn(4, name))
	pr.Light = greenStack(t)
	return pr
}

type freedRig struct {
	t    *testing.T
	f    *fakeKB
	l    *ledger.Ledger
	dir  string
	path string
}

func newFreedRig(t *testing.T) *freedRig {
	t.Helper()
	r := &freedRig{t: t, f: newFake(t), l: &ledger.Ledger{}, dir: t.TempDir()}
	r.path = filepath.Join(r.dir, "ledger.json")
	if _, err := EnsureDefaults(r.f, r.l, r.dir, defaults.Info{Taken: time.Now(), Version: "test"}); err != nil {
		t.Fatal(err)
	}
	return r
}

func (r *freedRig) try(ps ...layout.Profile) (Report, []string, error) {
	r.t.Helper()
	cfg := cfgOf(ps...)
	cfg.Dir = r.dir
	n := len(r.f.calls)
	rep, err := Apply(context.Background(), r.f, cfg, r.l, false, nothingRuns, nil)
	if serr := r.l.Save(r.path); serr != nil {
		r.t.Fatal(serr)
	}
	l, lerr := ledger.Load(r.path)
	if lerr != nil {
		r.t.Fatal(lerr)
	}
	r.l = l
	return rep, lightCalls(r.f, n), err
}

func (r *freedRig) apply(ps ...layout.Profile) (Report, []string) {
	r.t.Helper()
	rep, calls, err := r.try(ps...)
	if err != nil {
		r.t.Fatalf("Apply: %v", err)
	}
	return rep, calls
}

func (r *freedRig) holds(p byte, want *proto.Table11) {
	r.t.Helper()
	if !bytes.Equal(r.f.b11[p].Bytes(), want.Bytes()) {
		r.t.Errorf("profile %d does not hold the stored lighting it should", p)
	}
}

func (r *freedRig) desk() layout.Profile { return namedProf(0, "Desktop", btn(5, "D")) }

func TestFreedPlaceGetsItsDefaultLighting(t *testing.T) {
	r := newFreedRig(t)
	r.apply(r.desk(), litProf(t, 3, "Copy"))
	if bytes.Equal(r.f.b11[3].Bytes(), stored11(t, 3).Bytes()) {
		t.Fatal("the first apply did not write the lighting of profile 3")
	}
	rep, calls := r.apply(r.desk())
	r.holds(3, stored11(t, 3))
	if !slices.Equal(rep.Lighting, []byte{3}) || !slices.Equal(calls, []string{"read11 3", "write11 3"}) {
		t.Errorf("Lighting = %v, calls %v", rep.Lighting, calls)
	}
	if r.f.active != 0 {
		t.Errorf("the apply ended on profile %d, want 0", r.f.active)
	}
	if rep, calls = r.apply(r.desk()); len(calls) != 0 || len(rep.Lighting) != 0 {
		t.Errorf("the next apply: Lighting = %v, calls %v, want nothing", rep.Lighting, calls)
	}
}

func TestFreedPlaceWithoutASnapshotGetsTheFactoryLighting(t *testing.T) {
	r := newFreedRig(t)
	if err := os.RemoveAll(defaults.Dir(r.dir)); err != nil {
		t.Fatal(err)
	}
	r.apply(r.desk(), litProf(t, 3, "Copy"))
	r.apply(r.desk())
	r.holds(3, defaults.Builtin().Lights[3])
}

func TestFreedPlaceCommanderNeverLitStaysAsItIs(t *testing.T) {
	r := newFreedRig(t)
	mine := stored11(t, 3)
	if err := mine.SetBrightness(12); err != nil {
		t.Fatal(err)
	}
	r.f.b11[3] = mine
	r.apply(r.desk(), namedProf(3, "Copy", btn(4, "Copy")))
	if _, calls := r.apply(r.desk()); len(calls) != 0 {
		t.Errorf("lighting calls %v for a place Commander never lit", calls)
	}
	r.holds(3, mine)
}

func TestFreedPlaceOfAnOlderLedgerKeepsItsLighting(t *testing.T) {
	r := newFreedRig(t)
	r.apply(r.desk(), litProf(t, 3, "Copy"))
	was := r.f.b11[3]
	old := &ledger.Ledger{}
	old.Name(3)
	r.l = old
	if _, calls := r.apply(r.desk()); len(calls) != 0 {
		t.Errorf("lighting calls %v, want none", calls)
	}
	r.holds(3, was)
}

func TestOlderLedgerLearnsTheLitPlaceWithoutAWrite(t *testing.T) {
	r := newFreedRig(t)
	r.apply(r.desk(), litProf(t, 3, "Copy"))
	r.l = &ledger.Ledger{}
	if rep, _ := r.apply(r.desk(), litProf(t, 3, "Copy")); len(rep.Lighting) != 0 {
		t.Fatalf("Lighting = %v, want nothing written", rep.Lighting)
	}
	r.apply(r.desk())
	r.holds(3, stored11(t, 3))
}

func TestFreedPlaceAfterItsProfileLostItsLighting(t *testing.T) {
	r := newFreedRig(t)
	r.apply(r.desk(), litProf(t, 3, "Copy"))
	r.apply(r.desk(), namedProf(3, "Copy", btn(4, "Copy")))
	r.apply(r.desk())
	r.holds(3, stored11(t, 3))
}

func TestFreedPlaceGivenAwayGetsTheNewLighting(t *testing.T) {
	r := newFreedRig(t)
	r.apply(r.desk(), litProf(t, 3, "Copy"))
	other := namedProf(3, "Other", btn(4, "Other"))
	other.StoredLight = &layout.StoredLight{Color: white, Brightness: 40}
	r.apply(r.desk(), other)
	if got := r.f.b11[3]; got.Brightness() != 40 || got.Colors()[0] != 255 {
		t.Errorf("profile 3 does not hold the lighting of its new game profile")
	}
	r.apply(r.desk())
	r.holds(3, stored11(t, 3))
}

func TestFreedLightingIsTriedAgainAfterAFailedWrite(t *testing.T) {
	r := newFreedRig(t)
	r.apply(r.desk(), litProf(t, 3, "Copy"))
	r.f.lightStatus = []byte{0x05, 0x00, 0, 0}
	r.f.hook = func(c string) {
		if c == "write11 3" {
			r.f.b11[3] = stored11(t, 3)
		}
	}
	_, _, err := r.try(r.desk())
	if err == nil || !strings.HasPrefix(err.Error(), "profile 3: stored lighting: ") {
		t.Fatalf("err = %v, want the failed write of profile 3", err)
	}
	r.f.lightStatus, r.f.hook = nil, nil
	mustDim(t, r.f.b11[3])
	r.apply(r.desk())
	r.holds(3, stored11(t, 3))
}

func mustDim(t *testing.T, t11 *proto.Table11) {
	t.Helper()
	if err := t11.SetBrightness(3); err != nil {
		t.Fatal(err)
	}
}

func TestLightingWriteThatFailedCountsForAFreedPlace(t *testing.T) {
	r := newFreedRig(t)
	r.f.lightStatus = []byte{0x05, 0x00, 0, 0}
	if _, _, err := r.try(r.desk(), litProf(t, 3, "Copy")); err == nil {
		t.Fatal("no error")
	}
	r.f.lightStatus = nil
	r.apply(r.desk())
	r.holds(3, stored11(t, 3))
}

func TestFreedLightingWithUnreadableDefaults(t *testing.T) {
	r := newFreedRig(t)
	r.apply(r.desk(), litProf(t, 3, "Copy"))
	path := filepath.Join(defaults.Dir(r.dir), "p3-lights.bin")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data[:10], 0o644); err != nil {
		t.Fatal(err)
	}
	rep, calls := r.apply(r.desk())
	if len(calls) != 0 || len(rep.Notes) != 1 || !strings.Contains(rep.Notes[0], "p3-lights.bin") {
		t.Errorf("calls %v, notes %q", calls, rep.Notes)
	}
	if len(rep.Renamed) != 1 {
		t.Errorf("Renamed = %v, want the factory name", rep.Renamed)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	r.apply(r.desk())
	r.holds(3, stored11(t, 3))
}

func TestStoppedBeforeTheFreedLighting(t *testing.T) {
	r := newFreedRig(t)
	r.apply(r.desk(), litProf(t, 3, "Copy"))
	ctx, cancel := context.WithCancel(context.Background())
	r.f.hook = func(c string) {
		if strings.HasPrefix(c, "write25 3") {
			cancel()
		}
	}
	cfg := cfgOf(r.desk())
	cfg.Dir = r.dir
	if _, err := Apply(ctx, r.f, cfg, r.l, false, nothingRuns, nil); !errors.Is(err, ErrStopped) {
		t.Fatalf("err = %v, want ErrStopped", err)
	}
	r.f.hook = nil
	r.apply(r.desk())
	r.holds(3, stored11(t, 3))
}

func TestRestoredDefaultsForgetTheLitPlaces(t *testing.T) {
	r := newFreedRig(t)
	r.apply(r.desk(), litProf(t, 3, "Copy"))
	info := defaults.Info{Taken: time.Now(), Version: "test"}
	if _, err := RestoreDefaults(context.Background(), r.f, r.l, nil, r.dir, info, false, NoProfile); err != nil {
		t.Fatal(err)
	}
	mine := stored11(t, 3)
	mustDim(t, mine)
	r.f.b11[3] = mine
	if _, calls := r.apply(r.desk()); len(calls) != 0 {
		t.Errorf("lighting calls %v after the defaults were restored", calls)
	}
	r.holds(3, mine)
}
