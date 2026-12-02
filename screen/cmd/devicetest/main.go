// SPDX-License-Identifier: GPL-2.0-or-later

// Command devicetest is the device test, released as
// commander-devicetest.exe: it lists the connected HID devices, reads the
// one the tester picks, shows the report and saves it next to the program,
// and offers to open the page for a new issue, where the tester attaches
// the file. It writes nothing to any device. A Logitech device gets only
// the HID++ reads of its list (allow.go), a Razer keyboard or mouse that
// OpenRazer lists only the reads of its list (razer.go, razer_products.go);
// any other device only what Windows keeps about its HID collections.
// Design: docs/design/device-test.md.
package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
)

// version is stamped in by the release build (-X main.version=<tag>).
var version = "dev"

// The texts the tester reads, as approved in docs/design/device-test.md.
const (
	textTitle     = "Commander device test"
	textIntro     = "This reads what a device says about itself and saves it in a file. It writes nothing to the device."
	textNoDevices = "No devices found. Plug in the device and start the test again."
	textList      = "Connected devices:"
	textWhich     = "Which device do you want to test? Type its number and press Enter."
	textRange     = "Type a number from 1 to %d."
	textReading   = "Reading the %s. Do not unplug it."
	textNoAnswer  = "The device did not answer. Switch it on, and close Logitech G HUB if it is running."
	textDone      = "The report is below. It is saved as %s next to this program."
	textAsk       = "Open the page to report it on GitHub? You attach the file there. Type y or n and press Enter."
	textEnd       = "Press Enter to close."
	textNotSaved  = "Could not save the report. It is shown above; copy it from there."
)

// textNoAnswerRazer is for a Razer device that does not answer, as
// approved in docs/design/device-test.md (Razer devices).
const textNoAnswerRazer = "The device did not answer. Switch it on, and close Razer Synapse if it is running."

// system is what the test needs of the computer; tests replace all of it.
type system struct {
	// list lists the HID collections of every connected device.
	list func() ([]device.HIDCollection, error)
	// openHIDPP opens the HID++ collections of a device; an error wrapping
	// device.ErrNoReports when it has none.
	openHIDPP func(vendor, product uint16) (hidpp.Transport, error)
	// openFeature opens a collection for feature reports (a Razer
	// device's).
	openFeature func(c device.HIDCollection) (featureTransport, error)
	// sleep waits between a Razer request and its answer, and between
	// tries.
	sleep func(time.Duration)
	// openURL opens a web page in the default browser.
	openURL func(url string) error
	windows string    // "Windows 10.0.26200"
	dir     string    // where the report is saved: the program's folder
	now     time.Time // the date of the report
	// clock times each request; wait bounds it (0: the hidpp default).
	clock func() time.Time
	wait  time.Duration
}

// run is the whole test: the list, the question, the reading, the report,
// the issue page. It returns the exit code.
func run(in io.Reader, out io.Writer, sys system) int {
	sc := bufio.NewScanner(in)
	say := func(s string) { fmt.Fprintln(out, s) }
	end := func() {
		say(textEnd)
		sc.Scan()
	}

	say(textTitle)
	say(textIntro)
	say("")

	cs, err := sys.list()
	devs := groupDevices(cs)
	if err != nil || len(devs) == 0 {
		say(textNoDevices)
		end()
		return 1
	}
	say(textList)
	for _, l := range listLines(devs) {
		say(l)
	}
	say("")
	n, ok := askNumber(sc, out, len(devs))
	if !ok {
		return 1
	}
	dev := devs[n-1]

	say("")
	say(fmt.Sprintf(textReading, dev.title()))
	text, noAnswer := readDevice(dev, sys)
	say("")
	if noAnswer != "" {
		say(noAnswer)
		say("")
	}

	name := reportName(dev, sys.now)
	if err := os.WriteFile(filepath.Join(sys.dir, name), []byte(text), 0o644); err != nil {
		fmt.Fprint(out, text)
		say("")
		say(textNotSaved)
		say("")
		end()
		return 1
	}
	say(fmt.Sprintf(textDone, name))
	say("")
	fmt.Fprint(out, text)
	say("")
	if askYes(sc, out) {
		u := issueURL(dev, name)
		if err := sys.openURL(u); err != nil {
			// No browser opened: the address itself, to copy.
			say(u)
		}
		say("")
	}
	end()
	return 0
}

// askNumber asks which device to test until the answer is a number from 1
// to n. ok is false when the input ends first.
func askNumber(sc *bufio.Scanner, out io.Writer, n int) (int, bool) {
	fmt.Fprintln(out, textWhich)
	for sc.Scan() {
		var v int
		s := strings.TrimSpace(sc.Text())
		if _, err := fmt.Sscan(s, &v); err == nil && fmt.Sprint(v) == s && v >= 1 && v <= n {
			return v, true
		}
		fmt.Fprintf(out, textRange+"\n", n)
	}
	return 0, false
}

// askYes asks whether to open the issue page until the answer is y or n.
// The end of the input counts as n.
func askYes(sc *bufio.Scanner, out io.Writer) bool {
	for {
		fmt.Fprintln(out, textAsk)
		if !sc.Scan() {
			return false
		}
		switch strings.ToLower(strings.TrimSpace(sc.Text())) {
		case "y":
			return true
		case "n":
			return false
		}
	}
}
