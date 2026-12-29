// SPDX-License-Identifier: GPL-2.0-or-later

package everest

import (
	"time"

	"github.com/Bananenbaas/commander/screen/internal/audio"
	"github.com/Bananenbaas/commander/screen/internal/pcinfo"
)

var loads = [valueKinds]pcinfo.Load{pcinfo.CPU, pcinfo.GPU, pcinfo.Disk, pcinfo.Network, pcinfo.Memory}

type windowsPC struct {
	logf  func(string, ...any)
	load  pcinfo.Reader
	sound *audio.Windows
	mute  map[string]bool
	again time.Time
}

func (p *windowsPC) once(what string, err error) {
	if p.mute == nil {
		p.mute = map[string]bool{}
	}
	if !p.mute[what] {
		p.mute[what] = true
		p.logf("Everest Max: reading %s: %v", what, err)
	}
}

func (p *windowsPC) Percent(kind byte) (int, bool) {
	v, ok, err := p.load.Percent(loads[kind])
	if err != nil {
		p.once(string(loads[kind]), err)
	}
	return v, ok && err == nil
}

func (p *windowsPC) Volume() (int, bool) {
	if p.sound == nil {
		if time.Now().Before(p.again) {
			return 0, false
		}
		p.again = time.Now().Add(time.Minute)
		sound, err := audio.New(p.logf)
		if err != nil {
			p.once("the volume", err)
			return 0, false
		}
		p.sound = sound
	}
	level, err := p.sound.SystemLevel()
	if err != nil {
		p.once("the volume", err)
		return 0, false
	}
	return level, true
}

func (p *windowsPC) Close() {
	p.load.Close()
	if p.sound != nil {
		p.sound.Close()
		p.sound = nil
	}
}
