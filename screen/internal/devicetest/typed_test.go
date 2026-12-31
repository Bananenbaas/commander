// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"errors"
	"io/fs"
	"net/url"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/answer/answertest"
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/testtool"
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
		`Acme K1, \\nas\share\` + answertest.Text + ` old`: "Acme K1, (path left out)",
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

func brandReport(t *testing.T, personal []string, name, typed string) (report, top, screen, address string) {
	t.Helper()
	b := plainBench(t, device.HIDCollection{Path: "a", Vendor: 0x1234, Product: 0x0001, Name: name, Interface: -1, Number: -1})
	b.sys.Personal = personal
	b.press("1")
	if typed != "" {
		b.press(typed)
	}
	b.press("", "y", "")
	if code := b.run(); code != 0 || len(b.urls) != 1 {
		t.Fatalf("%q: code %d\n%s", typed, code, b.out.String())
	}
	address, err := url.QueryUnescape(b.urls[0])
	if err != nil {
		t.Fatal(err)
	}
	top, _, _ = strings.Cut(b.report.String(), "Commander device test")
	return b.report.String(), top, b.out.String(), address
}

func TestTheWholeNameOfTheUserStaysOut(t *testing.T) {
	long := strings.Repeat("a ", 145)
	for _, tt := range []struct {
		personal            []string
		typed, answer, leak string
	}{
		{[]string{"James Brown", "James"}, `see C:\Users\James Brown`, "see (path left out)", "Brown"},
		{[]string{"Jo Xu"}, `C:\Users\Jo Xu`, "(path left out)", "Xu"},
		{[]string{"James Brown", "James"}, `K1 of james brown`, "K1 of (name left out)", "brown"},
		{[]string{"jan.devries12345"}, "Acme of jan.devries12345", "Acme of (name left out)", "jan"},
		{[]string{"Bartholomew"}, long + "Bartholomew", long + "(name left", "Barth"},
		{[]string{"JANE-PC", "Left"}, `K1 \\JANE-PC\share\my mouse.txt`, "K1 (path left out)", "share"},
		{[]string{"JANE-PC", "Left"}, "K1 on JANE-PC", "K1 on (name left out)", "((name"},
	} {
		report, top, screen, address := brandReport(t, tt.personal, "HID Device", tt.typed)
		wants(t, tt.typed, report, " Answer: "+tt.answer)
		for where, text := range map[string]string{"report": report, "summary": top, "screen": screen, "address": address} {
			if strings.Contains(text, tt.leak) {
				t.Errorf("%q: the %s has %q:\n%s", tt.typed, where, tt.leak, text)
			}
		}
	}
}

func TestAFolderWithSpacesStaysOutWhole(t *testing.T) {
	for typed, want := range map[string]string{
		`"D:\Photos of Lisa\Birthday of Lisa Smit"`:         "(path left out)",
		`"D:\Photos of Lisa\Birthday of Lisa Smit" Acme K1`: "(path left out) Acme K1",
		`Acme K1, D:\Photos of Lisa\Birthday of Lisa Smit`:  "Acme K1, (path left out)",
	} {
		report, top, screen, address := brandReport(t, nil, "HID Device", typed)
		wants(t, typed, report, " Answer: "+want+"\n")
		if strings.Contains(report+top+screen+address, "Lisa") {
			t.Errorf("%q: Lisa is still there:\n%s", typed, top)
		}
	}
}

func TestTheNameWindowsGivesHasNoSerialNumber(t *testing.T) {
	for name, want := range map[string]string{
		"Acme Pad S/N " + answertest.Text: "Acme Pad S/N (1234:0001)",
		"Acme Pad " + answertest.Text:     "Acme Pad (1234:0001)",
	} {
		report, top, screen, address := brandReport(t, nil, name, "")
		wants(t, name, top, want+"\n")
		wants(t, name, report, "Chosen: "+want, "Windows calls it: ", testtool.SerialLeftOut)
		wants(t, name, address, "Device test: "+want)
		for where, text := range map[string]string{"report": report, "screen": screen, "address": address} {
			answertest.Absent(t, "the "+where, text)
		}
	}
	report, _, screen, _ := brandReport(t, nil, answertest.Text, "Acme K1")
	wants(t, "a name that is only a serial number", screen, "1. "+textNoName, textBrand)
	answertest.Absent(t, "the report", report+screen)
}
