// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"context"
	"strings"
	"testing"
)

func TestStopEndsAColorBeforeItsNextPacket(t *testing.T) {
	for _, way := range []string{"typed", "Ctrl+C"} {
		b := newBench(t, deviceOf(t, 0x26ce, 0x01a2), deviceOf(t, 0x1532, 0x0287))
		b.cs = keyboardCollections()
		b.lighting = WindowsLighting{All: TurnedOff, This: TurnedOff}
		ctx, cancel := context.WithCancel(context.Background())
		reads := 5
		b.setup = func(f *Fake) {
			if len(b.fakes) > 0 || !strings.Contains(b.out.String(), "\nNext: the ") {
				return
			}
			f.OnSend = func([]byte) error {
				if len(f.Sent) == reads+2 {
					if way == "typed" {
						b.keys = append([]key2{{text: "x"}, {text: "stop"}}, b.keys...)
					} else {
						cancel()
					}
				}
				return nil
			}
		}
		b.press("1", "", "n", "")
		Run(ctx, b.sys)
		cancel()
		if n := len(b.fakes[0].Sent); n != reads+3 {
			t.Errorf("%s: %d reports after the reads, want 3", way, n-reads)
		}
		wants(t, way, b.report.String(), textStopped, "the key lighting: "+textNotTested)
	}
}

func TestStopStillPutsTheOldLightingBack(t *testing.T) {
	for _, way := range []string{"typed", "Ctrl+C"} {
		b := newBench(t, outputDevice(2, 0xe0, 353))
		ctx, cancel := context.WithCancel(context.Background())
		b.setup = func(f *Fake) {
			f.OnSend = func(r []byte) error {
				if r[1] == 0x30 && way == "typed" {
					b.keys = append([]key2{{text: "stop"}}, b.keys...)
				} else if r[1] == 0x30 {
					cancel()
				}
				return nil
			}
		}
		b.press("1", "", "n", "")
		Run(ctx, b.sys)
		cancel()
		equal(t, b.sent(), []string{"e02003", "e030ff", "e011"})
		wants(t, way, b.report.String(), textStopped, textPutBack)
	}
}
