// SPDX-License-Identifier: GPL-2.0-or-later

package procs

import "errors"

var ErrOtherSession = errors.New("procs: the program runs in another session, whose windows can't be listed")

type process struct {
	id   uint32
	name string
}

type lists struct {
	processes func() ([]process, error)
	visible   func() (map[uint32]bool, error)
	here      func(id uint32) (bool, error)
}

func Here(name string) ([]uint32, error) { return here(system, name) }

func HasWindow(id uint32) (bool, error) {
	visible, err := system.visible()
	return visible[id], err
}

func InThisSession(id uint32) (bool, error) { return system.here(id) }

func here(l lists, name string) ([]uint32, error) {
	running, err := l.processes()
	if err != nil {
		return nil, err
	}
	var out []uint32
	for _, p := range running {
		if !match([]string{p.name}, []string{name})[name] {
			continue
		}
		if ours, err := l.here(p.id); err != nil {
			return nil, err
		} else if ours {
			out = append(out, p.id)
		}
	}
	return out, nil
}

func Shown(names []string) (map[string]bool, error) { return shown(system, names) }

func shown(l lists, names []string) (map[string]bool, error) {
	running, err := l.processes()
	if err != nil {
		return nil, err
	}
	visible, err := l.visible()
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(names))
	for _, name := range names {
		out[name] = false
		var unseen error
		for _, p := range running {
			if !match([]string{p.name}, []string{name})[name] {
				continue
			}
			if visible[p.id] {
				out[name] = true
				break
			}
			if here, err := l.here(p.id); err != nil {
				unseen = err
			} else if !here {
				unseen = ErrOtherSession
			}
		}
		if !out[name] && unseen != nil {
			return nil, unseen
		}
	}
	return out, nil
}
