// SPDX-License-Identifier: GPL-2.0-or-later

package module

import (
	"slices"

	"github.com/Bananenbaas/commander/screen/internal/listorder"
)

func (r *Registry) Modules() []Info {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	var info []Info
	for i, m := range r.mods {
		if h, ok := m.(Hidden); !ok || !h.Hidden() {
			info = append(info, r.info[i])
		}
	}
	return listorder.Sorted(info, func(in Info) string { return string(in.ID) }, r.set.Order)
}

func (r *Registry) Off() []string {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.set.Off)
}

func (r *Registry) Order() []string {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.set.Order)
}

func (r *Registry) Reorder(ids []string) error {
	if err := r.reorder(ids); err != nil {
		return err
	}
	r.mu.Lock()
	fn := r.reordered
	r.mu.Unlock()
	if fn != nil {
		fn()
	}
	return nil
}

func (r *Registry) reorder(ids []string) error {
	r.smu.Lock()
	defer r.smu.Unlock()
	r.mu.Lock()
	info, set := r.info, r.set
	r.mu.Unlock()
	all := make([]string, len(info))
	for i, in := range info {
		all[i] = string(in.ID)
	}
	known := slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return !slices.Contains(all, id) })
	set.Order = listorder.Placed(set.Order, all, known)
	return r.write(set)
}

func (r *Registry) OnOrder(fn func()) {
	r.mu.Lock()
	r.reordered = fn
	r.mu.Unlock()
}
