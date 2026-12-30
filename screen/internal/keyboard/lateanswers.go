// SPDX-License-Identifier: GPL-2.0-or-later

package keyboard

import (
	"time"

	"github.com/Bananenbaas/commander/screen/internal/proto"
)

type lateBanks [7]bool

func (b lateBanks) any() bool { return b != lateBanks{} }

func (b *lateBanks) came(fr [64]byte) bool {
	for bank := range b {
		if b[bank] && (proto.IsLightAck(fr, byte(bank)) || proto.IsLightLate(fr)) {
			b[bank] = false
			return true
		}
	}
	return false
}

func (k *KB) dropLateAnswers() (answered bool) {
	for range maxDrain {
		fr, err := k.d.ReadStream(drainTimeout)
		if err != nil {
			break
		}
		if k.owed.came(fr) {
			answered = true
			k.silentFrom = time.Time{}
		}
	}
	return answered
}

func (k *KB) LightsReady() bool {
	if k.owed.any() {
		k.dropLateAnswers()
	}
	return !k.owed.any() || !k.now().Before(k.owedUntil)
}

func (k *KB) LightsSilentFor() time.Duration {
	if k.silentFrom.IsZero() {
		return 0
	}
	return k.now().Sub(k.silentFrom)
}
