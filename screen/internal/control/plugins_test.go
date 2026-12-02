// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/plugin"
)

// fakePlugins is a Plugins with one plugin, "sc".
type fakePlugins struct {
	mu        sync.Mutex
	info      plugin.Info
	refreshes int
	asks      []string
}

func newFakePlugins() *fakePlugins {
	return &fakePlugins{info: plugin.Info{ID: "sc", Name: "Star Citizen", Status: plugin.StatusOff,
		Values: []plugin.Named{{ID: "shields", Name: "Shields"}}, Actions: []plugin.Named{}, Signals: []plugin.Named{}}}
}

func (f *fakePlugins) List() []plugin.Info {
	f.mu.Lock()
	defer f.mu.Unlock()
	return []plugin.Info{f.info}
}

func (f *fakePlugins) Refresh() {
	f.mu.Lock()
	f.refreshes++
	f.mu.Unlock()
}

func (f *fakePlugins) SetOn(id string, on, answered bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if id != "sc" {
		return plugin.ErrUnknown
	}
	if on && !f.info.Asked && !answered {
		return plugin.ErrNotAsked
	}
	f.info.On, f.info.Asked = on, f.info.Asked || answered
	f.info.Status = plugin.StatusOff
	if on {
		f.info.Status = plugin.StatusRunning
	}
	return nil
}

func (f *fakePlugins) Fill(b layout.Button) layout.Button {
	if b.Shows != nil {
		b.Title = "74"
	}
	return b
}

func pluginService(t *testing.T) (*Service, *fakePlugins) {
	t.Helper()
	p := newFakePlugins()
	d := (&fake{}).deps(writeFolder(t))
	d.Plugins = p
	return newService(t, d), p
}

// TestPluginCalls: the window lists the plugins and switches one on, the
// first time only with the answer to the question.
func TestPluginCalls(t *testing.T) {
	s, p := pluginService(t)
	m := call(t, s, "plugins", "")
	list := m["plugins"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["name"] != "Star Citizen" || list[0].(map[string]any)["status"] != "Off" {
		t.Fatalf("plugins %v", m)
	}
	if p.refreshes != 1 {
		t.Errorf("%d refreshes", p.refreshes)
	}
	_, err := s.Handle(context.Background(), "setPlugin", json.RawMessage(`{"id":"sc","on":true}`))
	if !errors.Is(err, plugin.ErrNotAsked) {
		t.Fatalf("without the answer: %v", err)
	}
	m = call(t, s, "setPlugin", `{"id":"sc","on":true,"answered":true}`)
	if got := m["plugins"].([]any)[0].(map[string]any); got["on"] != true || got["asked"] != true || got["status"] != "Running" {
		t.Errorf("after switching on %v", got)
	}
	if _, err := s.Handle(context.Background(), "setPlugin", json.RawMessage(`{"id":"nope","on":false}`)); !errors.Is(err, plugin.ErrUnknown) {
		t.Errorf("unknown: %v", err)
	}
	// Without plugins.
	bare := newService(t, (&fake{}).deps(writeFolder(t)))
	if m := call(t, bare, "plugins", ""); len(m["plugins"].([]any)) != 0 {
		t.Errorf("without plugins %v", m)
	}
	if _, err := bare.Handle(context.Background(), "setPlugin", json.RawMessage(`{"id":"sc","on":true,"answered":true}`)); err == nil {
		t.Error("setPlugin without plugins")
	}
}

// TestPluginsInTheState: the state carries the plugins; a change of what
// the window shows of them queues a state event, a change of nothing does
// not. The KB7 shows no plugin values, so no work on it is a redraw of them.
func TestPluginsInTheState(t *testing.T) {
	s, p := pluginService(t)
	s.SetState(running)
	m := call(t, s, "state", "")
	if len(m["plugins"].([]any)) != 1 {
		t.Fatalf("state %v", m["plugins"])
	}
	if _, ok := m["pluginRedraw"]; ok {
		t.Errorf("the state still says pluginRedraw: %v", m["pluginRedraw"])
	}
	waitState(t, s, `"phase":"running"`)
	s.PluginsChanged()
	waitState(t, s, `"status":"Off"`)
	s.PluginsChanged() // nothing changed
	select {
	case ev := <-s.Events():
		t.Fatalf("an event for nothing: %s", ev.Data)
	case <-time.After(100 * time.Millisecond):
	}
	p.SetOn("sc", true, true)
	s.PluginsChanged()
	waitState(t, s, `"status":"Running"`)
}

// TestRenderButtonShowsThePluginValue: the DisplayPad editor's preview
// draws the value as the DisplayPad shows it; the KB7's draws none, as the
// KB7 shows no plugin values.
func TestRenderButtonShowsThePluginValue(t *testing.T) {
	s, _ := pluginService(t)
	bare := newService(t, (&fake{}).deps(writeFolder(t)))
	button := `{"page":1,"position":0,"title":"","color":"#FF0000","steps":[],"plugin":"sc","pluginValue":"shields","pluginText":"{value}"}`
	pad := `{"device":"displaypad","button":` + button + `}`
	m := call(t, s, "renderButton", pad)
	if !strings.HasPrefix(m["png"].(string), "data:image/png;base64,") {
		t.Fatalf("preview %v", m)
	}
	if call(t, bare, "renderButton", pad)["png"] == m["png"] {
		t.Error("the value was not drawn on the DisplayPad")
	}
	kb7 := `{"button":` + button + `}`
	if call(t, s, "renderButton", kb7)["png"] != call(t, bare, "renderButton", kb7)["png"] {
		t.Error("a plugin value was drawn on the KB7")
	}
}
