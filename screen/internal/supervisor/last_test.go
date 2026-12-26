// SPDX-License-Identifier: GPL-2.0-or-later

package supervisor

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/light"
	"github.com/Bananenbaas/commander/screen/internal/proto"
	"github.com/Bananenbaas/commander/screen/internal/run"
)

type lastKB struct {
	loopKB
	frames []time.Time
}

func (k *lastKB) StreamLights(*proto.LightPayload) error {
	k.frames = append(k.frames, time.Now())
	return nil
}

func TestLastSetBeforeReloadOrApply(t *testing.T) {
	for name, request := range map[string]func(*Supervisor){"reload": (*Supervisor).Reload, "apply": (*Supervisor).Apply} {
		for _, release := range []time.Duration{100 * time.Millisecond, time.Hour} {
			t.Run(name+"/"+release.String(), func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					stack, err := light.Build(light.Config{FPS: 20, Layers: []light.LayerConfig{
						{Effect: "static", Settings: map[string]any{"color": "#C80000"}},
					}})
					if err != nil {
						t.Fatal(err)
					}
					f := newFake()
					o := f.options()
					k := &lastKB{}
					var at time.Time
					ended := make(chan time.Time, 1)
					o.Loop = func(ctx context.Context, cfg *layout.Config, resume *run.Resume, status func(run.Status)) error {
						if !at.IsZero() {
							return f.loop(ctx, cfg, resume, status)
						}
						cfg = placesConfig(0)
						cfg.Profiles[0].Light = stack
						err := run.Run(ctx, cfg, run.Deps{
							Open: func() (run.Keyboard, error) { return k, nil },
							Running: func([]string) (map[string]bool, error) { return nil, nil },
							Exec: &action.Executor{}, Logf: f.logf, Status: status,
							Light: light.NewEngine(map[byte]*light.Stack{0: stack}, time.Now()),
							LockHeld: func() bool { return !at.IsZero() && time.Since(at) < release },
						})
						ended <- time.Now()
						return err
					}
					s, err := New(t.TempDir(), o)
					if err != nil {
						t.Fatal(err)
					}
					done := serve(t, s)
					time.Sleep(3 * time.Second)
					synctest.Wait()
					if len(k.frames) == 0 {
						t.Fatal("no lighting before the request")
					}
					at = time.Now()
					before := len(k.frames)
					request(s)
					select {
					case when := <-ended:
						if when.Sub(at) > 700*time.Millisecond {
							t.Errorf("loop took %v to stop", when.Sub(at))
						}
					case <-time.After(time.Second):
						t.Fatal("still waiting for the loop")
					}
					if release == time.Hour && len(k.frames) != before {
						t.Errorf("sent a last set while held")
					}
					if release < time.Hour && (len(k.frames) != before+1 || k.frames[before].Sub(at) < release+250*time.Millisecond) {
						t.Errorf("sets after the request at %v: %v", at, k.frames[before:])
					}
					s.Stop()
					<-done
				})
			})
		}
	}
}
