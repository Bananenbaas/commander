// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/bridge"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/plugin"
)

type fakePlugins struct {
	mu        sync.Mutex
	info      plugin.Info
	refreshes int
	asks      []string
	live      map[string]map[string]plugin.Live
	more      []plugin.Info
	cuts      bool
	symbol    string
	fail      error
}

func fakeLive() map[string]map[string]plugin.Live {
	n := 74.0
	return map[string]map[string]plugin.Live{"sc": {"shields": {Text: "74 %", Scale: plugin.Scale{Number: &n, Unit: "%"}}}}
}

func newFakePlugins() *fakePlugins {
	return &fakePlugins{live: fakeLive(), info: plugin.Info{ID: "sc", Name: "Star Citizen", Status: plugin.StatusOff,
		Values: []plugin.Named{{ID: "shields", Name: "Shields"}}, Actions: []plugin.Named{}, Signals: []plugin.Named{}}}
}

func (f *fakePlugins) List() []plugin.Info {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]plugin.Info{f.info}, f.more...)
}

func (f *fakePlugins) Values(id string) map[string]plugin.Live {
	if v, ok := f.live[id]; ok {
		return v
	}
	return map[string]plugin.Live{}
}

func (f *fakePlugins) Icon(id, icon, kind string) (plugin.Icon, error) {
	if id != "sc" || icon != "gear" || kind != plugin.IconSymbol {
		return plugin.Icon{}, plugin.ErrNoIcon
	}
	img := image.NewNRGBA(image.Rect(0, 0, 304, 304))
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		return plugin.Icon{}, err
	}
	return plugin.Icon{Data: b.Bytes(), Image: img}, nil
}

func (f *fakePlugins) Refresh() {
	f.mu.Lock()
	f.refreshes++
	f.mu.Unlock()
}

func (f *fakePlugins) SetOn(id string, on bool, yes string) (*plugin.Question, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if id != "sc" {
		return nil, plugin.ErrUnknown
	}
	if f.fail != nil {
		return nil, f.fail
	}
	if on && !f.info.Asked && yes != "v2" {
		return &plugin.Question{Files: "v2", Changed: true}, nil
	}
	f.info.On, f.info.Asked = on, f.info.Asked || yes == "v2"
	f.info.Status = plugin.StatusOff
	if on {
		f.info.Status = plugin.StatusRunning
	}
	return nil, nil
}

func (f *fakePlugins) Fill(b layout.Button) layout.Button {
	if b.Shows != nil {
		b.Title = strings.ReplaceAll(b.Shows.Text, layout.ValueMark, "74")
		if f.symbol != "" {
			b.Symbol = f.symbol
		}
	}
	return b
}

func (f *fakePlugins) Cuts(b layout.Button) bool { return b.Shows != nil && f.cuts }

func pluginService(t *testing.T) (*Service, *fakePlugins) {
	t.Helper()
	p := newFakePlugins()
	d := (&fake{}).deps(writeFolder(t))
	d.Plugins = p
	return newService(t, d), p
}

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
	for _, args := range []string{`{"id":"sc","on":true}`, `{"id":"sc","on":true,"files":"v1"}`} {
		m = call(t, s, "setPlugin", args)
		if want := map[string]any{"files": "v2", "changed": true}; !reflect.DeepEqual(m["question"], want) {
			t.Fatalf("%s: question %v, want %v", args, m["question"], want)
		}
		if got := m["plugins"].([]any)[0].(map[string]any); got["on"] != false {
			t.Fatalf("%s: switched on without the answer", args)
		}
	}
	m = call(t, s, "setPlugin", `{"id":"sc","on":true,"files":"v2"}`)
	if got := m["plugins"].([]any)[0].(map[string]any); m["question"] != nil || got["on"] != true || got["asked"] != true || got["status"] != "Running" {
		t.Errorf("after switching on %v", m)
	}
	if _, err := s.Handle(context.Background(), "setPlugin", json.RawMessage(`{"id":"nope","on":false}`)); !errors.Is(err, plugin.ErrUnknown) {
		t.Errorf("unknown: %v", err)
	}
	bare := newService(t, (&fake{}).deps(writeFolder(t)))
	if m := call(t, bare, "plugins", ""); len(m["plugins"].([]any)) != 0 {
		t.Errorf("without plugins %v", m)
	}
	if _, err := bare.Handle(context.Background(), "setPlugin", json.RawMessage(`{"id":"sc","on":true}`)); err == nil {
		t.Error("setPlugin without plugins")
	}
}

func (f *fakePlugins) Seen(id, files string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if id != "sc" {
		return plugin.ErrUnknown
	}
	if f.fail != nil {
		return f.fail
	}
	if files == f.info.Unseen {
		f.info.Unseen = ""
	}
	return nil
}

func TestTheWindowSaysThatAPluginThatIsOffWasSeen(t *testing.T) {
	s, p := pluginService(t)
	p.info.Status, p.info.Off, p.info.Unseen = plugin.StatusChanged, plugin.OffChanged, "v2"
	one := func(m map[string]any) map[string]any { return m["plugins"].([]any)[0].(map[string]any) }
	for _, name := range []string{"state", "plugins"} {
		if got := one(call(t, s, name, "")); got["off"] != "changed" || got["unseen"] != "v2" {
			t.Errorf("%s: %v", name, got)
		}
	}
	p.refreshes = 0
	refused := func(s *Service, args string) error {
		_, err := s.Handle(context.Background(), "pluginSeen", json.RawMessage(args))
		return err
	}
	if err := refused(s, `{"id":"sc","files":"v2"}`); err != nil {
		t.Fatal(err)
	}
	if got := one(call(t, s, "plugins", `{"refresh":false}`)); got["off"] != "changed" || got["unseen"] != nil || p.refreshes != 0 {
		t.Errorf("after it was seen %v, %d refreshes", got, p.refreshes)
	}
	if err := refused(s, `{"id":"nope","files":"v2"}`); !errors.Is(err, plugin.ErrUnknown) {
		t.Errorf("unknown: %v", err)
	}
	if err := refused(s, `[]`); err == nil {
		t.Error("bad arguments")
	}
	if err := refused(newService(t, (&fake{}).deps(writeFolder(t))), `{"id":"sc","files":"v2"}`); err == nil {
		t.Error("without plugins")
	}
	p.fail = errors.New("the drive is full")
	if err := refused(s, `{"id":"sc","files":"v2"}`); err == nil || !strings.Contains(err.Error(), "the drive is full") {
		t.Errorf("a save that fails: %v", err)
	}
}

func TestAPluginThatCannotBeTurnedOnSaysWhy(t *testing.T) {
	for _, c := range []struct {
		err  error
		want string
	}{
		{fmt.Errorf("%w: fingerprinting plugin sc: open extra.dll: in use", plugin.ErrFiles), "Commander can't read the plugin's files."},
		{fmt.Errorf("saving the consent of plugin sc: %w", &appdata.SettingsError{Err: os.ErrPermission}), "Commander can't save its settings."},
		{fmt.Errorf("fingerprinting plugin sc: a.lnk: %w", plugin.ErrPluginLink), "The reason is in the log."},
		{plugin.ErrBusy, "Commander is still working on another plugin. Try again when it's done."},
	} {
		s, p := pluginService(t)
		var lines []string
		s.d.Logf = func(format string, args ...any) { lines = append(lines, fmt.Sprintf(format, args...)) }
		p.fail = c.err
		_, err := s.Handle(context.Background(), "setPlugin", json.RawMessage(`{"id":"sc","on":true}`))
		if err == nil || err.Error() != "setPlugin: "+c.want {
			t.Errorf("%v: the window gets %v, want %q", c.err, err, c.want)
		}
		if !strings.Contains(strings.Join(lines, "\n"), c.err.Error()) {
			t.Errorf("%v isn't in the log: %q", c.err, lines)
		}
	}
}

func TestWhatTheMenuOfPluginsNeeds(t *testing.T) {
	s, p := pluginService(t)
	m := call(t, s, "plugins", `{"refresh":false}`)
	if p.refreshes != 0 || len(m["plugins"].([]any)) != 1 {
		t.Errorf("%d refreshes, plugins %v", p.refreshes, m["plugins"])
	}
	if want := (map[string]any{"startMs": 1500.0, "leastMs": 1000.0, "mostMs": 5000.0}); !reflect.DeepEqual(m["hold"], want) {
		t.Errorf("hold %v, want %v", m["hold"], want)
	}
	m = call(t, s, "plugins", `{"values":"sc"}`)
	if want := (map[string]any{"values": map[string]any{"shields": map[string]any{"text": "74 %", "number": 74.0, "unit": "%"}}}); !reflect.DeepEqual(m, want) || p.refreshes != 0 {
		t.Errorf("values %v, want %v", m, want)
	}
	m = call(t, s, "plugins", `{"icons":{"plugin":"sc","kind":"symbol","ids":["gear","eject","../gear"]}}`)
	icons := m["icons"].(map[string]any)
	if len(m) != 1 || len(icons) != 1 || p.refreshes != 0 {
		t.Fatalf("icons: %.200v", m)
	}
	data, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(icons["gear"].(string), "data:image/png;base64,"))
	if err != nil {
		t.Fatal(err)
	}
	if img, err := png.Decode(bytes.NewReader(data)); err != nil || img.Bounds().Dx() != iconSide || img.Bounds().Dy() != iconSide {
		t.Errorf("the icon for the menu: %v", err)
	}
	ids := `"gear"` + strings.Repeat(`,"gear"`, maxIcons)
	if _, err := s.Handle(context.Background(), "plugins", json.RawMessage(`{"icons":{"plugin":"sc","kind":"symbol","ids":[`+ids+`]}}`)); err == nil {
		t.Errorf("more than %d icons at once", maxIcons)
	}
}

func TestTheValuesOfManyPluginsLeaveTheWindowOpen(t *testing.T) {
	s, p := pluginService(t)
	p.live = map[string]map[string]plugin.Live{}
	for _, id := range []string{"one", "two", "three"} {
		p.live[id] = map[string]plugin.Live{}
		for i := range 1000 {
			p.live[id][fmt.Sprintf("v%03d", i)] = plugin.Live{Text: strings.Repeat("<", 64), Scale: plugin.Scale{Unit: strings.Repeat("<", 16)}}
		}
	}
	a, b := net.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	go bridge.Serve(ctx, a, s.Handle, nil)
	c := bridge.NewClient(b)
	t.Cleanup(func() { cancel(); c.Close() })
	for args, want := range map[string]int{"": 0, `{"refresh":false}`: 0, `{"values":"one"}`: 1000, `{"values":"two"}`: 1000, `{"values":"gone"}`: 0} {
		var send any
		if args != "" {
			send = json.RawMessage(args)
		}
		raw, err := c.Call(ctx, "plugins", send)
		if err != nil {
			t.Fatalf("plugins %s: %v", args, err)
		}
		var got struct {
			Plugins []any          `json:"plugins"`
			Values  map[string]any `json:"values"`
		}
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Fatal(err)
		}
		if asked := strings.Contains(args, "values"); len(got.Values) != want || (got.Values != nil) != asked || (got.Plugins == nil) != asked {
			t.Errorf("plugins %s: %d values, want %d, and plugins %v", args, len(got.Values), want, got.Plugins)
		}
	}
}

func namesOf(n int, sign string) []plugin.Named {
	var out []plugin.Named
	for i := range n {
		out = append(out, plugin.Named{ID: fmt.Sprintf("a%03d", i), Name: strings.Repeat(sign, 64)})
	}
	return out
}

func TestSignsInTheListsOfPluginsTakeNoExtraRoom(t *testing.T) {
	for _, sign := range []string{"x", "<", ">", "&"} {
		t.Run(sign, func(t *testing.T) {
			s, p := pluginService(t)
			for i := range 4 {
				p.more = append(p.more, plugin.Info{ID: fmt.Sprint("large", i), On: true, Status: plugin.StatusRunning,
					Values: []plugin.Named{}, Actions: namesOf(1000, sign), Signals: []plugin.Named{}})
			}
			a, b := net.Pipe()
			ctx, cancel := context.WithCancel(context.Background())
			go bridge.Serve(ctx, a, s.Handle, s.Events())
			c := bridge.NewClient(b)
			t.Cleanup(func() { cancel(); c.Close() })
			s.SetState(running)
			select {
			case ev := <-c.Events():
				var got struct{ Plugins []plugin.Info }
				if err := json.Unmarshal(ev.Data, &got); err != nil || len(got.Plugins) != 5 {
					t.Fatalf("%d plugins, %v", len(got.Plugins), err)
				}
				for _, in := range got.Plugins[1:] {
					if !reflect.DeepEqual(in.Actions, namesOf(1000, sign)) {
						t.Errorf("%s shows %d actions, want its 1000", in.ID, len(in.Actions))
					}
				}
			case <-time.After(10 * time.Second):
				t.Fatal("no state")
			}
		})
	}
}

func TestLargePluginsLeaveTheWindowOpen(t *testing.T) {
	const sixBytesInJSON = "\u2028"
	var mu sync.Mutex
	var logged []string
	p := newFakePlugins()
	large := func(n int) []plugin.Named { return namesOf(n, sixBytesInJSON) }
	for i := range 5 {
		id := fmt.Sprintf("large%d", i)
		p.more = append(p.more, plugin.Info{ID: id, Name: id, On: true, Status: plugin.StatusRunning,
			Values: []plugin.Named{}, Actions: large(1000 - i), Signals: []plugin.Named{}})
	}
	d := (&fake{}).deps(writeFolder(t))
	d.Plugins = p
	d.Logf = func(format string, args ...any) {
		mu.Lock()
		defer mu.Unlock()
		logged = append(logged, fmt.Sprintf(format, args...))
	}
	s := newService(t, d)
	a, b := net.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	go bridge.Serve(ctx, a, s.Handle, s.Events())
	c := bridge.NewClient(b)
	t.Cleanup(func() { cancel(); c.Close() })

	check := func(what string, raw json.RawMessage) {
		t.Helper()
		var got struct{ Plugins []plugin.Info }
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		if len(got.Plugins) != 6 || len(got.Plugins[0].Values) != 1 {
			t.Fatalf("%s: %d plugins, the small one with %d values", what, len(got.Plugins), len(got.Plugins[0].Values))
		}
		full := 0
		for i, in := range got.Plugins[1:] {
			if in.Status != plugin.StatusRunning || in.Actions == nil {
				t.Errorf("%s: %s is %q with actions %v", what, in.ID, in.Status, in.Actions == nil)
			}
			if n := len(in.Actions); n == 1000-i {
				full++
			} else if n != 0 {
				t.Errorf("%s: %s has %d of its actions", what, in.ID, n)
			}
		}
		if full != 1 {
			t.Errorf("%s: %d large plugins with their actions, want 1", what, full)
		}
	}
	s.SetState(running)
	select {
	case ev, ok := <-c.Events():
		if !ok || ev.Event != "state" {
			t.Fatalf("event %q, open %v", ev.Event, ok)
		}
		check("the event", ev.Data)
	case <-time.After(10 * time.Second):
		t.Fatal("no state")
	}
	for _, call := range []string{"state", "plugins"} {
		raw, err := c.Call(ctx, call, nil)
		if err != nil {
			t.Fatalf("%s: %v", call, err)
		}
		check(call, raw)
	}
	mu.Lock()
	defer mu.Unlock()
	n := 0
	for _, line := range logged {
		if strings.Contains(line, "large0, large1, large2, large3") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d lines about it, want 1: %q", n, logged)
	}
}

func TestAPluginWithoutItsListsStillSaysWhatHasToBeHeld(t *testing.T) {
	actions := func(confirm bool) []plugin.Named {
		return []plugin.Named{{ID: "gear", Name: strings.Repeat("x", 500)}, {ID: "eject", Confirm: confirm}}
	}
	for name, w := range map[string]struct {
		in   plugin.Info
		want []string
	}{
		"nothing dangerous": {plugin.Info{Actions: actions(false)}, nil},
		"named already":     {plugin.Info{Actions: actions(true), Held: []string{"eject"}}, []string{"eject"}},
		"only in the list":  {plugin.Info{Actions: actions(true)}, []string{"*"}},
		"every action":      {plugin.Info{Actions: actions(true), Held: []string{"*"}}, []string{"*"}},
	} {
		list := []plugin.Info{w.in}
		fitPlugins(list, 400)
		if len(list[0].Actions) != 0 || !slices.Equal(list[0].Held, w.want) {
			t.Errorf("%s: %d actions, held %q, want %q", name, len(list[0].Actions), list[0].Held, w.want)
		}
	}
}

func TestTheWindowSeesOnlyTheValueSymbolChange(t *testing.T) {
	s, p := pluginService(t)
	for _, id := range []string{"gear_down", "gear_up"} {
		p.live["sc"]["shields"] = plugin.Live{Text: "Gear", Symbol: id}
		got := call(t, s, "plugins", `{"values":"sc"}`)["values"].(map[string]any)["shields"]
		if !reflect.DeepEqual(got, map[string]any{"text": "Gear", "symbol": id}) {
			t.Errorf("with %q: %v", id, got)
		}
	}
}

func TestAnIconOfAPluginOnAButton(t *testing.T) {
	s, p := pluginService(t)
	m := call(t, s, "importPicture", `{"plugin":"sc","id":"gear","kind":"symbol"}`)
	if m["path"] != "media/symbols/sc-gear.png" {
		t.Fatalf("path %v", m["path"])
	}
	data, err := os.ReadFile(filepath.Join(s.d.Dir, "media", "symbols", "sc-gear.png"))
	icon, _ := p.Icon("sc", "gear", plugin.IconSymbol)
	if err != nil || !bytes.Equal(data, icon.Data) {
		t.Errorf("the copy: %v", err)
	}
	putSymbol(t, s.d.Dir, "sc-gear.png", pngFile(t, 12, 12))
	if path := call(t, s, "importPicture", `{"plugin":"sc","id":"gear","kind":"symbol"}`)["path"]; path != "media/symbols/sc-gear-2.png" {
		t.Errorf("second copy: %v", path)
	}
	for _, args := range []string{`{"plugin":"sc","id":"eject","kind":"symbol"}`, `{"plugin":"sc","id":"gear","kind":"lock"}`} {
		if _, err := s.Handle(context.Background(), "importPicture", json.RawMessage(args)); err == nil || !strings.Contains(err.Error(), "The icon can't be read. Choose another one.") {
			t.Errorf("%s: %v", args, err)
		}
	}
	bare := newService(t, (&fake{}).deps(writeFolder(t)))
	if _, err := bare.Handle(context.Background(), "importPicture", json.RawMessage(`{"plugin":"sc","id":"gear","kind":"symbol"}`)); err == nil {
		t.Error("an icon without plugins")
	}
}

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
	s.PluginsChanged()
	select {
	case ev := <-s.Events():
		t.Fatalf("an event for nothing: %s", ev.Data)
	case <-time.After(100 * time.Millisecond):
	}
	p.SetOn("sc", true, "v2")
	s.PluginsChanged()
	waitState(t, s, `"status":"Running"`)
}

func TestRenderButtonUsesTheFilledSymbol(t *testing.T) {
	s, p := pluginService(t)
	own := putSymbol(t, s.d.Dir, "sc-shields.png", pngFile(t, 12, 12))
	changed := putSymbol(t, s.d.Dir, "down.png", pngOf(t, 12, 12, color.NRGBA{A: 255}))
	button := `{"page":1,"position":0,"title":"","color":"#ff0000","steps":[],"plugin":"sc","pluginValue":"shields","pluginText":"{value}","symbol":"` + own + `"}`
	for _, size := range []string{"", `"large":true,`} {
		args := `{"device":"displaypad",` + size + `"button":` + button + `}`
		p.symbol = ""
		before := call(t, s, "renderButton", args)["png"]
		p.symbol = filepath.Join(s.d.Dir, filepath.FromSlash(changed))
		if got := call(t, s, "renderButton", args)["png"]; got == before {
			t.Errorf("the preview with %q kept the old icon", size)
		}
	}
}

func TestAValueWithoutItsTextIsDrawnAsAnIcon(t *testing.T) {
	s, _ := pluginService(t)
	own := putSymbol(t, s.d.Dir, "sc-shields.png", pngFile(t, 12, 12))
	for _, large := range []string{"false", "true"} {
		drawn := func(more string) any {
			t.Helper()
			return call(t, s, "renderButton", `{"device":"displaypad","large":`+large+`,"button":{"page":1,"position":0,"color":"#ff0000","steps":[],"symbol":"`+own+`"`+more+`}}`)["png"]
		}
		plain := drawn(`,"title":"","hideTitle":true`)
		if got := drawn(`,"title":"","plugin":"sc","pluginValue":"shields","pluginText":""`); got != plain {
			t.Errorf("large %s: a value without its text isn't drawn as a button with only an icon", large)
		}
		if got := drawn(`,"title":"","titleX":0.5,"titleY":0.5,"titleSize":"large","plugin":"sc","pluginValue":"shields","pluginText":""`); got != plain {
			t.Errorf("large %s: the place of the text moves the icon", large)
		}
		if got := drawn(`,"title":"","plugin":"sc","pluginValue":"shields","pluginText":"{value}"`); got == plain {
			t.Errorf("large %s: a value with its text has no text", large)
		}
	}
}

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
