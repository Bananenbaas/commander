// SPDX-License-Identifier: GPL-2.0-or-later

package keyboard

import (
	"time"

	"github.com/Bananenbaas/commander/screen/internal/proto"
)

type lateBanks [7]bool

func (b lateBanks) any() bool { return b != lateBanks{} }

func (b *lateBanks) came(fr [64]byte) {
	for bank := range b {
		if b[bank] && (proto.IsLightAck(fr, byte(bank)) || proto.IsLightLate(fr)) {
			b[bank] = false
			return
		}
	}
}

func (k *KB) dropLateAnswers() {
	for range maxDrain {
		fr, err := k.d.ReadStream(drainTimeout)
		if err != nil {
			return
		}
		if proto.IsLightAnswer(fr) {
			k.silentFrom = time.Time{}
		}
		k.owed.came(fr)
	}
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
