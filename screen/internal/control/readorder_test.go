// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"context"
	"encoding/json"
	"sync/atomic"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

func TestAnOlderReadCanAnswerLast(t *testing.T) {
	const profile = `{"device":"kb7","profile":0}`
	for name, c := range map[string]struct {
		args, field string
		save        func(*testing.T, *Service)
	}{
		"deviceProfile": {profile, "buttons", func(t *testing.T, s *Service) {
			args := call(t, s, "deviceProfile", profile)
			args["buttons"] = args["buttons"].([]any)[:1]
			sent(t, s, "saveDeviceProfile", args)
		}},
		"deviceLight": {profile, "stored", func(t *testing.T, s *Service) {
			args := map[string]any{"device": "kb7", "profile": 0}
			read := call(t, s, "deviceLight", profile)
			args["version"], args["stored"] = read["version"], read["stored"]
			args["stored"].(map[string]any)["brightness"] = 12
			sent(t, s, "saveDeviceLight", args)
		}},
		"gameProfile": {`{"id":"desktop"}`, "shortName", func(t *testing.T, s *Service) {
			args := call(t, s, "gameProfile", `{"id":"desktop"}`)
			args["shortName"] = "NEW"
			sent(t, s, "saveGameProfile", args)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			dir := writeFolder(t)
			rewrite(t, dir)
			d := (&fake{}).deps(dir)
			var slow atomic.Bool
			loading, goOn := make(chan struct{}), make(chan struct{})
			d.Load = func(dir string) (*layout.Config, error) {
				cfg, err := layout.Load(dir)
				if slow.CompareAndSwap(true, false) {
					close(loading)
					<-goOn
				}
				return cfg, err
			}
			s := newService(t, d)
			before := text(t, call(t, s, name, c.args)[c.field])
			slow.Store(true)
			older := make(chan string)
			go func() {
				out, err := s.Handle(context.Background(), name, json.RawMessage(c.args))
				if err != nil {
					older <- err.Error()
					return
				}
				data, _ := json.Marshal(out)
				var fields map[string]any
				json.Unmarshal(data, &fields)
				data, _ = json.Marshal(fields[c.field])
				older <- string(data)
			}()
			<-loading
			c.save(t, s)
			newer := text(t, call(t, s, name, c.args)[c.field])
			close(goOn)
			want := before
			if name == "gameProfile" {
				want = newer
			}
			if got := <-older; got != want || newer == before {
				t.Errorf("before the save %s, the read after it %s, the read from before it that answered last %s, want %s", before, newer, got, want)
			}
		})
	}
}

func sent(t *testing.T, s *Service, name string, args map[string]any) {
	t.Helper()
	if out := call(t, s, name, text(t, args)); out["ok"] != true {
		t.Fatalf("%s: %v", name, out)
	}
}

func text(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
