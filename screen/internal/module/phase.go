// SPDX-License-Identifier: GPL-2.0-or-later

package module

type Phase string

const (
	Stopped       Phase = "stopped"
	Starting      Phase = "starting"
	Running       Phase = "running"
	Stopping      Phase = "stopping"
	StillStopping Phase = "still stopping"
)

func (r *Registry) Phase(id ID) Phase {
	if r == nil {
		return Stopped
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if c := r.changing[id]; c != nil {
		return c.phase
	}
	if r.running[id].inst != nil {
		return Running
	}
	return Stopped
}

func (r *Registry) stillStopping(c *change) {
	r.mu.Lock()
	defer r.mu.Unlock()
	c.phase = StillStopping
}
