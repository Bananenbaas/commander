// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/answer/answertest"
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
)

func TestARazerAnswerForAnotherLEDShowsNothing(t *testing.T) {
	for name, start := range map[string]string{
		"failed":       "00 03 1f 00 00 00 16 0f 84 01 02",
		"another size": "00 02 1f 00 00 00 16 0f 84 01 02",
		"busy":         "00 01 1f 00 00 00 03 0f 84 01 02",
	} {
		b := razerBench(t)
		b.setup = func(f *Fake) {
			a := filled(t, 91, start)
			copy(a[11:], answertest.Fill(70))
			a[89] = razerSum(a)
			for i := range f.reads {
				f.reads[i].Example = a
			}
		}
		b.press("1", "", "stop", "y", "")
		b.run()
		t.Log(name)
		nowhere(t, b)
	}
}

func deckBenchFor(t *testing.T) *bench {
	b := newBench(t, deviceOf(t, 0x0fd9, 0x006c))
	b.setup = func(f *Fake) {
		serial := append([]byte{0x06, 0x0c}, answertest.Fill(30)...)
		for i := range f.reads {
			f.reads[i].Example = serial
		}
	}
	return b
}

func TestAStreamDeckReportUnderAnotherNumberShowsNothing(t *testing.T) {
	b := deckBenchFor(t)
	b.press("1", "", "stop", "y", "")
	b.run()
	nowhere(t, b)
	wants(t, "report", b.report.String(), "another report number")
}

func TestAShortListOfAnNZXTControllerCountsAsUnknown(t *testing.T) {
	for name, list := range map[string][]byte{
		"short":            append([]byte{0x21, 0x03}, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 3, 0x13),
		"another count":    filled(t, 64, "21 03 00 00 00 00 00 00 00 00 00 00 00 00 02 13"),
		"an odd accessory": filled(t, 64, "21 03 00 00 00 00 00 00 00 00 00 00 00 00 03 13 00 00 00 00 00 77"),
	} {
		b := nzxtBench(t, 0x2012, 64)
		open := b.sys.Open
		b.sys.Open = func(c device.HIDCollection, u Use) (Handle, error) {
			h, err := open(c, u)
			return &wholeInput{Handle: h, start: 0x21, answer: list}, err
		}
		b.press("1", "", "stop", "n", "")
		b.run()
		if !strings.Contains(b.out.String(), "Which channels have something connected?") {
			t.Errorf("%s: the test doesn't ask which channels are connected:\n%s", name, b.report.String())
		}
	}
}

type wholeInput struct {
	Handle
	start  byte
	answer []byte
}

func (h *wholeInput) Read(wait time.Duration) ([]byte, error) {
	b, err := h.Handle.Read(wait)
	if err == nil && b[0] == h.start {
		return h.answer, nil
	}
	return b, err
}

func TestAModelNameThatLooksLikeASerialNumberIsNoName(t *testing.T) {
	b := newBench(t)
	b.cs = []device.HIDCollection{{Path: "a", Vendor: 0x046d, Product: 0xc539, Name: "USB Receiver", Interface: 2, Number: 1, UsagePage: 0xff00, Usage: 1, InputLen: 7, OutputLen: 7}}
	b.reads(nil)
	m := hidpp.NewFakeMouse()
	m.Name = answertest.Text
	b.sys.Access.OpenHIDPP = func(uint16, uint16) (hidpp.Transport, error) { return m.Transport(), nil }
	b.press("1", "", "y", "")
	b.run()
	nowhere(t, b)
}
