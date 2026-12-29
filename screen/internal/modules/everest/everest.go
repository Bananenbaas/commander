// SPDX-License-Identifier: GPL-2.0-or-later

package everest

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	keyboard "github.com/Bananenbaas/commander/screen/internal/everest"
	"github.com/Bananenbaas/commander/screen/internal/folder"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/panics"
	"github.com/Bananenbaas/commander/screen/internal/procs"
)

const ID = module.ID(folder.Everest)

type Module struct {
	Open func() (keyboard.Transport, error)
}

func (Module) Info() module.Info {
	return module.Info{
		ID: ID, Name: "Everest Max", Lead: "Mountain Everest Max", Order: 35,
		Vendor: module.Vendor{Name: "Base Camp", Processes: procs.BaseCamp},
		Models: []module.Model{{VID: keyboard.Vendor, PID: keyboard.Product, Name: "Mountain Everest Max", Kind: "keyboard", Usage: 1}},
	}
}

func (m Module) Identify(list []device.HIDCollection) []module.Model {
	if _, err := keyboard.Find(list); err != nil {
		return nil
	}
	return m.Info().Models
}

func (m Module) Start(ctx context.Context, h module.Host) (module.Instance, error) {
	ctx, cancel := context.WithCancel(ctx)
	i := &instance{cancel: cancel, done: make(chan struct{}), requests: make(chan keyboard.Request, 1), host: h}
	go func() {
		defer panics.Log()
		defer close(i.done)
		err := keyboard.Run(ctx, keyboard.Deps{
			Dir: h.Dir, Open: m.Open, Running: h.Running, Switch: h.Switch,
			Report: h.Report, Logf: h.Logf, Changes: i.changes}, i.requests)
		if err != nil && h.Logf != nil {
			h.Logf("Everest Max: %v", err)
		}
	}()
	return i, nil
}

type instance struct {
	host     module.Host
	mu       sync.Mutex
	pending  keyboard.Request
	cancel   context.CancelFunc
	done     chan struct{}
	requests chan keyboard.Request
}

func (i *instance) Reload()         { i.signal(keyboard.Request{Reload: true}) }
func (i *instance) DevicesChanged() { i.signal(keyboard.Request{Changed: true}) }
func (i *instance) Resumed()        { i.signal(keyboard.Request{Resumed: true}) }

func (i *instance) signal(r keyboard.Request) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.pending.Reload = i.pending.Reload || r.Reload
	i.pending.Resumed = i.pending.Resumed || r.Resumed
	i.pending.Changed = i.pending.Changed || r.Changed
	i.pending.Dock = i.pending.Dock || r.Dock
	select {
	case i.requests <- keyboard.Request{}:
	default:
	}
}

func (i *instance) changes() keyboard.Request {
	i.mu.Lock()
	defer i.mu.Unlock()
	r := i.pending
	i.pending = keyboard.Request{}
	return r
}

func (i *instance) Held() (bool, error) { return keyboard.Held(i.host.Running) }

func (i *instance) Send(ctx context.Context, file string) (bool, module.EverestStatus, error) {
	return i.send(ctx, keyboard.Request{File: file}, keyboard.Request{Reload: true})
}

func (i *instance) SendDock(ctx context.Context) (bool, module.EverestStatus, error) {
	return i.send(ctx, keyboard.Request{Dock: true}, keyboard.Request{Dock: true})
}

func (i *instance) send(ctx context.Context, r, later keyboard.Request) (bool, module.EverestStatus, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	reply := make(chan keyboard.Result, 1)
	r.Reply = reply
	stopped := errors.New("everest: the loop stopped")
	select {
	case i.requests <- r:
	case <-i.done:
		return false, module.EverestStatus{}, stopped
	case <-ctx.Done():
		i.signal(later)
		return false, module.EverestStatus{}, ctx.Err()
	}
	select {
	case out := <-reply:
		return out.Sent, out.Status, nil
	case <-i.done:
		return false, module.EverestStatus{}, stopped
	case <-ctx.Done():
		return false, module.EverestStatus{}, ctx.Err()
	}
}

func (i *instance) Stop(wait time.Duration) bool {
	i.cancel()
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case <-i.done:
		if i.host.Report != nil {
			i.host.Report(module.EverestStatus{})
		}
		return true
	case <-t.C:
		return false
	}
}
