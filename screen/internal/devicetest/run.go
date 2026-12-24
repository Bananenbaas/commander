// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

// The texts the tester reads, as approved in docs/design/device-test.md.
const (
	textTitle     = "Commander device test"
	textIntro     = "This reads what a device says about itself and saves it in a file. It writes nothing to the device."
	textNoDevices = "No devices found. Plug in the device and start the test again."
	textList      = "Connected devices:"
	textWhich     = "Which devices do you want to test? Type their numbers with spaces between them (for example 1 3 5), or all, and press Enter."
	textRange     = "Type numbers from 1 to %d with spaces between them, or all."
	textReading   = "Reading device %d of %d: the %s. Do not unplug it."
	textNoAnswer  = "The device did not answer. Switch it on, and close Logitech G HUB if it is running."
	textDone      = "The report of %d devices is saved as %s next to this program."
	textDoneOne   = "The report of 1 device is saved as %s next to this program."
	textAsk       = "Open the page to report it on GitHub? Type y or n and press Enter."
	textShown     = "The folder with the report is open. Drag the file into the box on the GitHub page, then press Submit."
	textEnd       = "Press Enter to close."
	textNotSaved  = "Could not save the report. It is shown above; copy it from there."
)

// The line after each device is read: its label, then textRead or the
// no-answer text for its kind ("G703 LIGHTSPEED (046d:c090): read.").
const (
	textDeviceLine = "%s: %s"
	textRead       = "read."
)

// textNoAnswerRazer is for a Razer device that does not answer, as
// approved in docs/design/device-test.md (Razer devices).
const textNoAnswerRazer = "The device did not answer. Switch it on, and close Razer Synapse if it is running."

// textNoAnswerPlain is for a device that gets requests and did not answer
// when there is nothing to advise: a Stream Deck, or a Kraken whose
// collection could not be opened.
const textNoAnswerPlain = "The device did not answer."

// textNoAnswerKraken is for a Kraken that answered none of the reads, in
// the window and in the summary, as approved in
// docs/design/device-test.md (Stream Deck and Kraken reads).
const textNoAnswerKraken = "The Kraken did not answer the reads. It may need a start message first, which this test does not send because it changes a setting."

// silentTexts is the text to show for a device that did not answer.
var silentTexts = map[Silence]string{
	SilentLogitech: textNoAnswer,
	SilentRazer:    textNoAnswerRazer,
	SilentKraken:   textNoAnswerKraken,
	SilentPlain:    textNoAnswerPlain,
}

// textKrakenMasked is the line of the report that says what is shown of a
// Kraken's answers.
const textKrakenMasked = "Of each answer only the bytes the summary uses are shown; every other byte is written as .. so that no serial number can end up in this report."

// System is what the test needs of the computer; tests replace all of it.
type System struct {
	// Access opens the devices for the reads.
	Access
	// List lists the HID collections of every connected device.
	List func() ([]device.HIDCollection, error)
	// OpenURL opens a web page in the default browser.
	OpenURL func(url string) error
	// ShowFile opens the folder of a file with the file selected.
	ShowFile func(path string) error
	Version  string    // the version of the program
	Windows  string    // "Windows 10.0.26200"
	Dir      string    // where the report is saved: the program's folder
	Now      time.Time // the date of the report
}

// Run is the whole test: the list, the question, the reading of each
// device chosen, the one report, the issue page and the folder with the
// report. It returns the exit code.
func Run(in io.Reader, out io.Writer, sys System) int {
	sc := bufio.NewScanner(in)
	say := func(s string) { fmt.Fprintln(out, s) }
	end := func() {
		say(textEnd)
		sc.Scan()
	}

	say(textTitle)
	say(textIntro)
	say("")

	cs, err := sys.List()
	devs := Group(cs)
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
	picked, ok := askDevices(sc, out, len(devs))
	if !ok {
		return 1
	}
	var chosen []Device
	for _, n := range picked {
		chosen = append(chosen, devs[n-1])
	}

	say("")
	text := reportHeader(sys)
	for i, dev := range chosen {
		say(fmt.Sprintf(textReading, i+1, len(chosen), dev.title()))
		part, noAnswer := readDevice(dev, sys)
		text += "\n" + part
		if noAnswer == "" {
			noAnswer = textRead
		}
		say(fmt.Sprintf(textDeviceLine, dev.label(), noAnswer))
	}
	say("")

	name := reportName(sys.Now)
	path := filepath.Join(sys.Dir, name)
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		fmt.Fprint(out, text)
		say("")
		say(textNotSaved)
		say("")
		end()
		return 1
	}
	if len(chosen) == 1 {
		say(fmt.Sprintf(textDoneOne, name))
	} else {
		say(fmt.Sprintf(textDone, len(chosen), name))
	}
	say("")
	if askYes(sc, out) {
		u := issueURL(chosen, name)
		if err := sys.OpenURL(u); err != nil {
			// No browser opened: the address itself, to copy.
			say(u)
		}
		if sys.ShowFile != nil && sys.ShowFile(path) == nil {
			say(textShown)
		} else {
			// No folder opened: where the file is, to find it.
			say(path)
		}
		say("")
	}
	end()
	return 0
}

// askDevices asks which devices to test until the answer is one or more
// numbers from 1 to n with spaces between them, or "all" in any case. It
// returns the numbers in list order, each once. ok is false when the input
// ends first.
func askDevices(sc *bufio.Scanner, out io.Writer, n int) ([]int, bool) {
	fmt.Fprintln(out, textWhich)
	for sc.Scan() {
		if picked := parseDevices(sc.Text(), n); picked != nil {
			return picked, true
		}
		fmt.Fprintf(out, textRange+"\n", n)
	}
	return nil, false
}

// parseDevices reads an answer to the question; nil when it is not one.
func parseDevices(s string, n int) []int {
	s = strings.TrimSpace(s)
	if strings.EqualFold(s, "all") {
		all := make([]int, n)
		for i := range all {
			all[i] = i + 1
		}
		return all
	}
	// Commas between the numbers count as spaces: "1, 3" is a common way
	// to write a list.
	fields := strings.Fields(strings.ReplaceAll(s, ",", " "))
	if len(fields) == 0 {
		return nil
	}
	seen := make([]bool, n+1)
	for _, f := range fields {
		var v int
		if _, err := fmt.Sscan(f, &v); err != nil || fmt.Sprint(v) != f || v < 1 || v > n {
			return nil
		}
		seen[v] = true
	}
	var picked []int
	for v := 1; v <= n; v++ {
		if seen[v] {
			picked = append(picked, v)
		}
	}
	return picked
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
