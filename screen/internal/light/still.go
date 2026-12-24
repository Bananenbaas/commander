// SPDX-License-Identifier: GPL-2.0-or-later

package light

import "github.com/Bananenbaas/commander/screen/internal/proto"

func Still(s *Stack) *proto.LightPayload {
	if s == nil {
		return nil
	}
	states := map[string]bool{}
	for _, d := range s.states {
		states[d.Name] = d.Start
	}
	return renderPayload(s, 0, &Input{States: states}, func(v uint8) byte { return v })
}
