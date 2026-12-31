// SPDX-License-Identifier: GPL-2.0-or-later

package deviceread

import (
	"errors"

	"github.com/Bananenbaas/commander/screen/internal/answer"
)

const (
	hidppParams = 16
	shortParams = 3
)

type hidppReply struct {
	need  int
	known int
	echo  int
	apart string
}

// Source: src/hidpp20.c, libratbag (MIT)
// Source: lib/logitech_receiver/hidpp20.py, Solaar (GPL-2.0-or-later), for 0005 and 1004
var hidppReplies = map[uint16]map[byte]hidppReply{
	featRoot:     {0: {need: 1, known: 3}, 1: {need: 3, known: 3}},
	featSet:      {0: {need: 1, known: 1}, 1: {need: 2, known: 4}},
	featName:     {0: {need: 1, known: 1}, 1: {need: 1, apart: "the name"}, 2: {need: 1, known: 1}},
	featBattery:  {0: {need: 3, known: 3}},
	featVoltage:  {0: {need: 3, known: 3}},
	featUnified:  {1: {need: 3, known: 3}},
	featControls: {0: {need: 1, known: 1}, 1: {need: 9, known: 9}},
	featDPI:      {0: {need: 1, known: 1}, 1: {need: 3, echo: 1}, 2: {need: 5, known: 5, echo: 1}},
	featRate:     {0: {need: 1, known: 1}, 1: {need: 1, known: 1}},
	featLED:      {0: {need: 1, known: 5}, 1: {need: 4, known: 4, echo: 1}},
	featRGB:      {0: {need: 5, known: 8, echo: 1}},
	featOnboard: {
		0: {need: 9, known: 11}, 2: {need: 1, known: 1}, 4: {need: 2, known: 2},
		onboardRead: {need: readChunk, apart: "the profile memory"},
	},
}

func hidppRule(id uint16, fn byte, params []byte) answer.Rule {
	reply := hidppReplies[id][fn]
	echo := reply.echo
	if id == featRGB && params[1] != 0xff {
		echo = 2
	}
	return answer.Rule{
		Need:  max(reply.need, 1),
		Apart: reply.apart,
		Check: func(b []byte) error {
			for i := range echo {
				if b[i] != params[i] {
					return errors.New(answer.TextForeign)
				}
			}
			return nil
		},
		Known: func(b []byte) []answer.Span {
			if id == featDPI && fn == 1 {
				return []answer.Span{{From: 0, To: dpiListEnd(b)}}
			}
			return []answer.Span{{From: 0, To: reply.known}}
		},
	}
}

func dpiListEnd(b []byte) int {
	at := 1
	for at+1 < len(b) && (b[at] != 0 || b[at+1] != 0) {
		at += 2
	}
	return at
}
