// SPDX-License-Identifier: GPL-2.0-or-later

package module

type PC struct {
	Board string
}

type Local interface {
	Here(pc PC) (Module, bool)
}

func For(mods []Module, pc PC) []Module {
	out := make([]Module, 0, len(mods))
	for _, m := range mods {
		if l, ok := m.(Local); ok {
			here, ok := l.Here(pc)
			if !ok {
				continue
			}
			m = here
		}
		out = append(out, m)
	}
	return out
}
