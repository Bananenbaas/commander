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
)

// MaxName is the longest name, in characters, a user may give a device.
const MaxName = 32

// Settings are what this PC keeps of the modules: which are off and the
// names given to devices, by module id. Ids of modules not built in are
// kept as they are, so a module taken out and put back is as it was.
type Settings struct {
	Off   []string
	Names map[string]string
}

// ErrUnknown is a module id that is not built in.
var ErrUnknown = errors.New("no such device module")

// ErrName is a name Rename does not take.
var ErrName = errors.New("not a name for a device")

// Registry holds the modules built in, in their Order, which of them are on
// and the instances of those that run.
type Registry struct {
	mods []Module
	info []Info
	save func(Settings) error

	// smu serializes switching and stopping, so one module never runs
	// twice: the old instance has stopped before a new one starts.
	smu sync.Mutex

	mu      sync.Mutex // guards the fields below; never held across Start or Stop
	set     Settings
	running map[ID]Instance
	ctx     context.Context
	host    func(Info) Host
	started bool
	stopped bool
	paused  bool
	watch   func() // called after a switch; nil: nothing
	renamed func() // called after a name changed; nil: nothing
}

// NewRegistry checks that the modules have an id and a name, each id once,
// and sorts them by Order (by id on a tie). set is what the settings hold;
// save writes it back (nil: nothing is written).
func NewRegistry(mods []Module, set Settings, save func(Settings) error) (*Registry, error) {
	r := &Registry{save: save, running: map[ID]Instance{}}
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
	r.set = Settings{Off: slices.Clone(set.Off), Names: maps.Clone(set.Names)}
	if r.set.Names == nil {
		r.set.Names = map[string]string{}
	}
	return r, nil
}

// Modules are the modules built in, in their Order.
func (r *Registry) Modules() []Info {
	if r == nil {
		return nil
	}
	return slices.Clone(r.info)
}

// Known reports whether id is a module built in.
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

// On reports whether module id is built in and switched on.
func (r *Registry) On(id ID) bool {
	if !r.Known(id) {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return !slices.Contains(r.set.Off, string(id))
}

// Name is the name of module id's device: the one the user gave it, else
// the product's; "" for a module not built in.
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

// Renamed reports whether the user gave module id's device a name.
func (r *Registry) Renamed(id ID) bool {
	if !r.Known(id) {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.set.Names[string(id)] != ""
}

// Start starts every module that is on, each with the Host that host makes
// for it. A module that does not start is logged and counts as on. ctx
// is the life of every instance, also of those switched on later.
func (r *Registry) Start(ctx context.Context, host func(Info) Host) {
	r.smu.Lock()
	defer r.smu.Unlock()
	r.mu.Lock()
	if r.started || r.stopped {
		r.mu.Unlock()
		return
	}
	r.started, r.ctx, r.host = true, ctx, host
	r.mu.Unlock()
	for _, m := range r.mods {
		if r.On(m.Info().ID) {
			r.start(m)
		}
	}
}

// start starts m; the caller holds smu.
func (r *Registry) start(m Module) {
	in := m.Info()
	r.mu.Lock()
	ctx, host := r.ctx, r.host
	r.mu.Unlock()
	h := host(in)
	inst, err := m.Start(ctx, h)
	if err != nil {
		if h.Logf != nil {
			h.Logf("%s: not started: %v", in.Name, err)
		}
		return
	}
	r.mu.Lock()
	r.running[in.ID] = inst
	r.mu.Unlock()
}

// SetOn switches module id on or off. The setting is saved first: when that
// fails nothing has changed. Off stops the instance as quitting does; on
// starts it, once Start was called and until Stop.
func (r *Registry) SetOn(id ID, on bool, wait time.Duration) error {
	m, ok := r.module(id)
	if !ok {
		return fmt.Errorf("%w: %q", ErrUnknown, id)
	}
	r.smu.Lock()
	defer r.smu.Unlock()
	r.mu.Lock()
	set := Settings{Off: slices.DeleteFunc(slices.Clone(r.set.Off), func(s string) bool { return s == string(id) }), Names: r.set.Names}
	if !on {
		set.Off = append(set.Off, string(id))
	}
	r.mu.Unlock()
	if err := r.write(set); err != nil {
		return err
	}
	r.mu.Lock()
	inst := r.running[id]
	delete(r.running, id)
	live := r.started && !r.stopped && !r.paused
	r.mu.Unlock()
	if inst != nil {
		inst.Stop(wait)
	}
	if on && live {
		r.start(m)
	}
	r.mu.Lock()
	watch := r.watch
	r.mu.Unlock()
	if watch != nil {
		watch()
	}
	return nil
}

// OnSwitch has fn called after every switch of a module, once the module
// has stopped or started. fn must not switch a module itself.
func (r *Registry) OnSwitch(fn func()) {
	r.mu.Lock()
	r.watch = fn
	r.mu.Unlock()
}

// OnRename has fn called after the name of a device changed, with no lock
// of the registry held, so fn may ask for names. fn must not rename a
// device itself.
func (r *Registry) OnRename(fn func()) {
	r.mu.Lock()
	r.renamed = fn
	r.mu.Unlock()
}

// Instance is module id as it runs now; nil while it is off, not started
// or not built in.
func (r *Registry) Instance(id ID) Instance {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running[id]
}

// Batteries are the devices with a battery of the modules that run now, in
// their Order.
func (r *Registry) Batteries() []battery.Device {
	var out []battery.Device
	for _, inst := range r.instances() {
		if b, ok := inst.(Battery); ok {
			out = append(out, b.BatteryDevice())
		}
	}
	return out
}

// Rename gives module id's device a name; "" or the product's name goes
// back to the product's name. Spaces around it are dropped. A name longer
// than MaxName or with a control character is refused, and so is a name
// that cannot be saved: then nothing has changed.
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

// rename saves the name and says whether the device's name changed by it.
func (r *Registry) rename(id ID, name string) (bool, error) {
	r.smu.Lock()
	defer r.smu.Unlock()
	r.mu.Lock()
	set := Settings{Off: r.set.Off, Names: maps.Clone(r.set.Names)}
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

// write saves set and makes it the registry's; the caller holds smu.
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

// instances are the instances that run now.
func (r *Registry) instances() []Instance {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []Instance
	for _, m := range r.mods {
		if inst := r.running[m.Info().ID]; inst != nil {
			out = append(out, inst)
		}
	}
	return out
}

// Reload has module id read the configuration again, when it runs.
func (r *Registry) Reload(id ID) {
	if r == nil {
		return
	}
	r.mu.Lock()
	inst := r.running[id]
	r.mu.Unlock()
	if inst != nil {
		inst.Reload()
	}
}

// ReloadAll has every module that runs read the configuration again.
func (r *Registry) ReloadAll() {
	for _, inst := range r.instances() {
		inst.Reload()
	}
}

// Values has every module that runs and draws plugin values draw the
// changed ones again.
func (r *Registry) Values() {
	for _, inst := range r.instances() {
		if v, ok := inst.(Values); ok {
			v.Values()
		}
	}
}

// Stop stops every module that runs, in their Order, as Commander quits;
// none starts after it. It says whether all ended within wait each.
func (r *Registry) Stop(wait time.Duration) bool {
	if r == nil {
		return true
	}
	r.smu.Lock()
	defer r.smu.Unlock()
	list := r.instances()
	r.mu.Lock()
	r.stopped = true
	r.running = map[ID]Instance{}
	r.mu.Unlock()
	all := true
	for _, inst := range list {
		if !inst.Stop(wait) {
			all = false
		}
	}
	return all
}

func (r *Registry) Pause(wait time.Duration) bool {
	r.smu.Lock()
	list := r.instances()
	r.mu.Lock()
	r.paused = true
	r.running = map[ID]Instance{}
	r.mu.Unlock()
	all := true
	for _, inst := range list {
		if !inst.Stop(wait) {
			all = false
		}
	}
	r.smu.Unlock()
	r.switched()
	return all
}

func (r *Registry) Resume() {
	r.smu.Lock()
	r.mu.Lock()
	live := r.paused && r.started && !r.stopped
	r.paused = false
	r.mu.Unlock()
	if live {
		for _, m := range r.mods {
			if r.On(m.Info().ID) {
				r.start(m)
			}
		}
	}
	r.smu.Unlock()
	r.switched()
}

func (r *Registry) switched() {
	r.mu.Lock()
	watch := r.watch
	r.mu.Unlock()
	if watch != nil {
		watch()
	}
}
