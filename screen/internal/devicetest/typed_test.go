// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"errors"
	"io/fs"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/answer/answertest"
	"github.com/Bananenbaas/commander/screen/internal/device"
)

func nowhere(t *testing.T, b *bench) {
	t.Helper()
	answertest.Absent(t, "the report", b.report.String())
	answertest.Absent(t, "the screen", b.out.String())
	answertest.Absent(t, "the address of the issue", strings.Join(b.urls, "\n"))
}

func TestAReportThatCannotBeSavedKeepsItsFolderPrivate(t *testing.T) {
	b := newBench(t, featureDevice())
	b.report.failWith = &fs.PathError{Op: "write", Path: `D:\Support of ` + answertest.Text + `\` + answertest.Text + `.txt`, Err: errors.New("There is not enough space on the disk.")}
	b.press("1").then(key2{do: func() { b.report.failAt = 1 }}).press("n", "")
	b.run()
	nowhere(t, b)
	wants(t, "screen", b.out.String(), b.name, "Cause: write: There is not enough space on the disk.")
	if strings.Contains(b.out.String(), "Support") {
		t.Error("the screen has the folder")
	}
}

func TestTypedAnswersKeepPathsAndSerialNumbersOut(t *testing.T) {
	for typed, want := range map[string]string{
		`Acme K1, see D:\Support\mouse.txt`:                "Acme K1, see (path left out)",
		`Acme K1 (S/N: ` + answertest.Text + `)`:           "Acme K1 (S/N: (serial number left out))",
		`Acme K1 serial number ` + answertest.Text:         "Acme K1 serial number (serial number left out)",
		`Acme K1 ` + answertest.Text:                       "Acme K1 (serial number left out)",
		`\\nas\share\` + answertest.Text + ` Acme K1`:      "(path left out) Acme K1",
		`D:\My files\` + answertest.Text + `.txt, Acme K1`: "(path left out), Acme K1",
	} {
		b := plainBench(t, device.HIDCollection{Path: "a", Vendor: 0x1234, Product: 0x0001, Name: "HID Device", Interface: -1, Number: -1})
		b.press("1", typed, "", "y", "")
		if code := b.run(); code != 0 {
			t.Errorf("%q: code %d", typed, code)
		}
		nowhere(t, b)
		wants(t, typed, b.report.String(), " Answer: "+want+"\n")
		wants(t, typed, strings.Join(b.urls, ""), "Acme%20K1")
		top, _, _ := strings.Cut(b.report.String(), "Commander device test")
		if strings.Contains(top, "left out)") || strings.Contains(b.urls[0], "left%20out") {
			t.Errorf("%q: the name of the device is %q", typed, top)
		}
	}
	b := newBench(t, featureDevice())
	b.press("1", "", "", "", "", "", "4", "the part at "+answertest.Text+" was red").press("stop", "y", "")
	b.run()
	nowhere(t, b)
	wants(t, "report", b.report.String(), "Only some of the lights changed: the part at (serial number left out) was red\n")
}
