// SPDX-License-Identifier: GPL-2.0-or-later

package module

import (
	"errors"
	"fmt"
	"slices"
	"sort"
)

var ErrTwice = errors.New("a device module is listed twice")

type known struct {
	Module
	info Info
}

func (k known) Info() Info { return k.info }

func (k known) Hidden() bool {
	h, ok := k.Module.(Hidden)
	return ok && h.Hidden()
}

func know(m Module) Module { return known{m, m.Info()} }

func (r *Registry) Add(m Module) error {
	m = know(m)
	if err := r.insert(m); err != nil {
		return err
	}
	c := r.change(m, false, StopWait)
	r.switched()
	if c != nil && r.leave([]*change{c}) {
		r.switched()
	}
	return nil
}

func (r *Registry) insert(m Module) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	mods, err := inOrder(append(slices.Clone(r.mods), m))
	if err != nil {
		return err
	}
	r.setModules(mods)
	return nil
}

func inOrder(mods []Module) ([]Module, error) {
	seen := map[ID]bool{}
	for _, m := range mods {
		in := m.Info()
		switch {
		case in.ID == "":
			return nil, errors.New("module: a module without an id")
		case in.Name == "":
			return nil, fmt.Errorf("module: %s has no name", in.ID)
		case seen[in.ID]:
			return nil, fmt.Errorf("%w: %s", ErrTwice, in.ID)
		}
		seen[in.ID] = true
	}
	sort.SliceStable(mods, func(i, j int) bool {
		a, b := mods[i].Info(), mods[j].Info()
		if a.Order != b.Order {
			return a.Order < b.Order
		}
		return a.ID < b.ID
	})
	return mods, nil
}

func (r *Registry) setModules(mods []Module) {
	info := make([]Info, len(mods))
	for i, m := range mods {
		info[i] = m.Info()
	}
	r.mods, r.info = mods, info
}

func (r *Registry) modules() []Module {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.mods
}
