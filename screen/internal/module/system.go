// SPDX-License-Identifier: GPL-2.0-or-later

package module

type System interface {
	DevicesChanged()
	Resumed()
}

func (r *Registry) DevicesChanged() {
	for _, inst := range r.instances() {
		if s, ok := inst.(System); ok {
			s.DevicesChanged()
		}
	}
}

func (r *Registry) Resumed() {
	for _, inst := range r.instances() {
		if s, ok := inst.(System); ok {
			s.Resumed()
		}
	}
}
