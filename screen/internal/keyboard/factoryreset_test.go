// SPDX-License-Identifier: GPL-2.0-or-later

package keyboard

import (
	"bytes"
	"errors"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

// The factory reset is one feature report, a5 f2 00 00, and nothing else: no
// read, no stream frame, no second report.
func TestFactoryResetSendsOneReport(t *testing.T) {
	f := &device.Fake{}
	kb, _ := newTest(f)
	if err := kb.FactoryReset(); err != nil {
		t.Fatal(err)
	}
	sent := f.Features()
	if len(sent) != 1 || !bytes.Equal(sent[0], []byte{0xa5, 0xf2, 0x00, 0x00}) {
		t.Fatalf("feature reports set: % x, want one a5 f2 00 00", sent)
	}
	if calls := f.Calls(); len(calls) != 1 || calls[0].Op != device.OpSetFeature {
		t.Fatalf("calls %+v, want the one set feature", calls)
	}
	if frames := f.Frames(); len(frames) != 0 {
		t.Errorf("%d stream frames written, want none", len(frames))
	}
}

// A reset that could not be sent is reported and not sent again.
func TestFactoryResetReportsAFailedWrite(t *testing.T) {
	f := &device.Fake{}
	f.FailAt(device.OpSetFeature, 1, device.ErrDisconnected)
	kb, _ := newTest(f)
	err := kb.FactoryReset()
	if !errors.Is(err, device.ErrDisconnected) {
		t.Fatalf("FactoryReset = %v, want the device error", err)
	}
	if calls := f.Calls(); len(calls) != 1 {
		t.Fatalf("%d calls, want the one write that failed", len(calls))
	}
}
