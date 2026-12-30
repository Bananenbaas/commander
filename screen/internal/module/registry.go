// SPDX-License-Identifier: GPL-2.0-or-later

package module

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Bananenbaas/commander/screen/internal/battery"
	"github.com/Bananenbaas/commander/screen/internal/panics"
)

const MaxName = 32

type Settings struct {
	Off   []string
	Names map[string]string
	Order []string
}

var ErrUnknown = errors.New("no such device module")

var ErrName = errors.New("not a name for a device")

type Registry struct {
	mods []Module
	info []Info
	save func(Settings) error

	smu sync.Mutex
	wmu sync.Mutex

	mu       sync.Mutex
	set      Settings
	running  map[ID]live
	changing map[ID]*change
	ctx      context.Context
	host     func(Info) Host
	started  bool
	stopped  bool
	paused   bool
	watch    func()
	renamed  func()

	reordered func()
}

func NewRegistry(mods []Module, set Settings, save func(Settings) error) (*Registry, error) {
	r := &Registry{save: save, running: map[ID]live{}, changing: map[ID]*change{}}
	seen := map[ID]bool{}
	for _, m := range mods {
		in := m.Info()
		switch {
		case in.ID == "":
			return nil, errors.New("module: a module without an id")
		case in.Name == "":
			return nil, fmt.Errorf("module: %s has no name", in.ID)
		case seen[in.ID]:
			return nil, fmt.Errorf("module: %s is listed twice", in.ID)
		}
		seen[in.ID] = true
		r.mods = append(r.mods, m)
	}
	sort.SliceStable(r.mods, func(i, j int) bool {
		a, b := r.mods[i].Info(), r.mods[j].Info()
		if a.Order != b.Order {
			return a.Order < b.Order
		}
		return a.ID < b.ID
	})
	for _, m := range r.mods {
		r.info = append(r.info, m.Info())
	}
	r.set = Settings{Off: slices.Clone(set.Off), Names: maps.Clone(set.Names), Order: slices.Clone(set.Order)}
	if r.set.Names == nil {
		r.set.Names = map[string]string{}
	}
	return r, nil
}

func (r *Registry) Known(id ID) bool {
	_, ok := r.module(id)
	return ok
}

func (r *Registry) module(id ID) (Module, bool) {
	if r == nil {
		return nil, false
	}
	for _, m := range r.mods {
		if m.Info().ID == id {
			return m, true
		}
	}
	return nil, false
}

func (r *Registry) On(id ID) bool {
	if !r.Known(id) {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return !slices.Contains(r.set.Off, string(id))
}

func (r *Registry) Name(id ID) string {
	m, ok := r.module(id)
	if !ok {
		return ""
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if n := r.set.Names[string(id)]; n != "" {
		return n
	}
	return m.Info().Name
}

func (r *Registry) Renamed(id ID) bool {
	if !r.Known(id) {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.set.Names[string(id)] != ""
}

func (r *Registry) Start(ctx context.Context, host func(Info) Host) {
	r.mu.Lock()
	if r.started || r.stopped {
		r.mu.Unlock()
		return
	}
	r.started, r.ctx, r.host = true, ctx, host
	r.mu.Unlock()
	r.startAll(StopWait)
}

func (r *Registry) start(m Module) live {
	in := m.Info()
	r.mu.Lock()
	ctx, host := r.ctx, r.host
	r.mu.Unlock()
	h := host(in)
	logf := h.Logf
	if logf == nil {
		logf = func(string, ...any) {}
	}
	slow := time.AfterFunc(StopWait, func() {
		defer panics.Log()
		logf("%s: did not start within %v", in.Name, StopWait)
	})
	defer slow.Stop()
	inst, err := m.Start(ctx, h)
	if err != nil {
		logf("%s: not started: %v", in.Name, err)
		return live{}
	}
	return live{inst, in.Name, logf}
}

func (r *Registry) SetOn(id ID, on bool, wait time.Duration) error {
	m, ok := r.module(id)
	if !ok {
		return fmt.Errorf("%w: %q", ErrUnknown, id)
	}
	c, err := r.setOn(m, on, wait)
	if err != nil {
		return err
	}
	if c != nil {
		r.settled([]*change{c}, wait)
	}
	r.switched()
	return nil
}

func (r *Registry) setOn(m Module, on bool, wait time.Duration) (*change, error) {
	id := m.Info().ID
	r.smu.Lock()
	defer r.smu.Unlock()
	r.mu.Lock()
	set := Settings{Off: slices.DeleteFunc(slices.Clone(r.set.Off), func(s string) bool { return s == string(id) }), Names: r.set.Names, Order: r.set.Order}
	if !on {
		set.Off = append(set.Off, string(id))
	}
	r.mu.Unlock()
	if err := r.write(set); err != nil {
		return nil, err
	}
	return r.change(m, true, wait), nil
}

func (r *Registry) OnSwitch(fn func()) {
	r.mu.Lock()
	r.watch = fn
	r.mu.Unlock()
}

func (r *Registry) OnRename(fn func()) {
	r.mu.Lock()
	r.renamed = fn
	r.mu.Unlock()
}

func (r *Registry) Instance(id ID) Instance {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running[id].inst
}

func (r *Registry) Batteries() []battery.Device {
	var out []battery.Device
	for _, in := range r.Modules() {
		if b, ok := r.Instance(in.ID).(Battery); ok {
			out = append(out, b.BatteryDevice())
		}
	}
	return out
}

func (r *Registry) Rename(id ID, name string) error {
	m, ok := r.module(id)
	if !ok {
		return fmt.Errorf("%w: %q", ErrUnknown, id)
	}
	name, err := CheckName(name)
	if err != nil {
		return err
	}
	if name == m.Info().Name {
		name = ""
	}
	changed, err := r.rename(id, name)
	if err != nil || !changed {
		return err
	}
	r.mu.Lock()
	fn := r.renamed
	r.mu.Unlock()
	if fn != nil {
		fn()
	}
	return nil
}

func CheckName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if utf8.RuneCountInString(name) > MaxName {
		return "", fmt.Errorf("%w: at most %d characters", ErrName, MaxName)
	}
	if strings.IndexFunc(name, unicode.IsControl) >= 0 || !utf8.ValidString(name) {
		return "", fmt.Errorf("%w: a control character", ErrName)
	}
	return name, nil
}

func (r *Registry) rename(id ID, name string) (bool, error) {
	r.smu.Lock()
	defer r.smu.Unlock()
	r.mu.Lock()
	set := Settings{Off: r.set.Off, Names: maps.Clone(r.set.Names), Order: r.set.Order}
	r.mu.Unlock()
	was := set.Names[string(id)]
	if name == "" {
		delete(set.Names, string(id))
	} else {
		set.Names[string(id)] = name
	}
	if err := r.write(set); err != nil {
		return false, err
	}
	return was != name, nil
}

func (r *Registry) write(set Settings) error {
	if r.save != nil {
		if err := r.save(set); err != nil {
			return err
		}
	}
	r.mu.Lock()
	r.set = set
	r.mu.Unlock()
	return nil
}

func (r *Registry) instances() []Instance {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []Instance
	for _, m := range r.mods {
		if s, ok := r.running[m.Info().ID]; ok {
			out = append(out, s.inst)
		}
	}
	return out
}

func (r *Registry) Reload(id ID) {
	if r == nil {
		return
	}
	r.mu.Lock()
	inst := r.running[id].inst
	r.mu.Unlock()
	if inst != nil {
		inst.Reload()
	}
}

func (r *Registry) ReloadAll() {
	for _, inst := range r.instances() {
		inst.Reload()
	}
}

func (r *Registry) Values() {
	for _, inst := range r.instances() {
		if v, ok := inst.(Values); ok {
			v.Values()
		}
	}
}
