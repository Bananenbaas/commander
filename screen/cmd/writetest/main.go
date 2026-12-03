// SPDX-License-Identifier: GPL-2.0-or-later

// Command writetest is the guided write test, released as
// commander-writetest.exe: it tries the first harmless commands on a
// device that is not ours, one step at a time, asks the tester what they
// see after each, and saves the steps and the answers in one report next
// to the program. Its first and only device is the Elgato Stream Deck XL
// (0fd9:006c): the reads of the device test, a key press it only listens
// for, the brightness at 30 and at 100, one picture on the top-left key
// and one on the bottom-right key, and the logo again. Everything it may
// send is a fixed list (deck.go), checked before every write; it reads no
// serial number, and it sends nothing while Elgato's Stream Deck software
// runs.
// Design: docs/design/write-test.md.
package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/streamdeck"
	"github.com/Bananenbaas/commander/screen/internal/testtool"
)

// version is stamped in by the release build (-X main.version=<tag>).
var version = "dev"

// The texts the tester reads, as approved in docs/design/write-test.md.
const (
	textTitle     = "Commander write test"
	textStart     = "This test changes what your Stream Deck shows: its brightness and two key pictures. It changes nothing that stays: when you start the Stream Deck software again, everything is as before. Close the Stream Deck software first. Type y and press Enter to begin, or n to stop."
	textMakerRuns = "The Stream Deck software is running. Close it, also in the notification area, and press Enter."
	textBefore    = "Step %d of 6: %s. Press Enter to go on, or type stop and press Enter."
	textPressKey  = "Press the top-left key of the Stream Deck."
	textSeen      = "Seen: key %d."
	textNoPress   = "No key press was seen in 20 seconds."
	textAnswers   = "Type y, n or o (something else) and press Enter."
	textDescribe  = "Describe in a few words what you see, and press Enter."
	textWhichKey  = "Which key shows the picture? Type its row and column, counted from the top left (for example 1 1), or none."
	textUpright   = "Is the picture upright? Type y, n or o and press Enter."
	textStopped   = "Stopped. The Stream Deck shows its logo again."
	textDone      = "The report is saved as %s next to this program."
)

// What each step does, for textBefore and the report, and the questions of
// the design's table.
var stepNames = [...]string{
	1: "the program waits for a key press and sends nothing",
	2: "the brightness goes to 30 %",
	3: "the brightness goes to 100 %",
	4: "a red picture with 1 goes to the top-left key",
	5: "a green picture with 32 goes to the bottom-right key",
	6: "the Stream Deck shows its logo again",
}

const (
	askDarker  = "Did the keys get darker?"
	askBright  = "Are the keys bright again?"
	askLogo    = "Is the logo back?"
	askKey     = "Which key shows the picture? (row and column, counted from the top left)"
	askUpright = "Is the picture upright?"
)

// The texts for what the design's table does not cover: a test that ends
// before or outside its steps.
const (
	textNotStarted = "Stopped. Nothing was sent to the Stream Deck."
	textNoDeck     = "No Stream Deck XL found. Plug it in and start the test again."
	textNoAnswer   = "The Stream Deck did not answer. Nothing was changed."
	textUnexpected = "The Stream Deck is not as its documentation describes it. Nothing was changed."
	textFailed     = "The Stream Deck did not take the command. The test ends here."
	textNoProcs    = "Could not check whether the Stream Deck software is running. The test ends here."
)

// The texts after the test, as in the device test
// (docs/design/device-test.md).
const (
	textAsk      = "Open the page to report it on GitHub? Type y or n and press Enter."
	textShown    = "The folder with the report is open. Drag the file into the box on the GitHub page, then press Submit."
	textEnd      = "Press Enter to close."
	textNotSaved = "Could not save the report. It is shown above; copy it from there."
)

// deviceLabel is the device in the report and in the issue's title.
const deviceLabel = "Elgato Stream Deck XL (0fd9:006c)"

// keyWait is how long step 1 listens for a key press.
const keyWait = 20 * time.Second

// freeTextMax is the longest answer in the tester's own words, in
// characters.
const freeTextMax = 200

// system is what the test needs of the computer; tests replace all of it.
type system struct {
	// list lists the HID collections of every connected device.
	list func() ([]device.HIDCollection, error)
	// open opens the Stream Deck's collection.
	open func(c device.HIDCollection) (deck, error)
	// makerRuns reports whether Elgato's Stream Deck software runs.
	makerRuns func() (bool, error)
	// openURL opens a web page in the default browser.
	openURL func(url string) error
	// showFile opens the folder of a file with the file selected.
	showFile func(path string) error
	windows  string    // "Windows 10.0.26200"
	dir      string    // where the report is saved: the program's folder
	now      time.Time // the date of the report
	// clock times the reads and bounds the listening.
	clock func() time.Time
}

// errStop is the tester typing stop, or the input ending.
var errStop = errors.New("stopped by the tester")

// errProcs is a failed look at the running programs.
var errProcs = errors.New("could not check whether the Stream Deck software is running")

// test is one run: the window, the report so far and the Stream Deck.
type test struct {
	sc  *bufio.Scanner
	out io.Writer
	sys system
	rep strings.Builder

	s *session
	d deck
	// one and thirtyTwo are the two pictures as they are uploaded.
	one, thirtyTwo []byte
	// needReset is set once something was sent to the Stream Deck, and
	// cleared when it took the logo command.
	needReset bool
	// resetTried is set when the logo command was sent, taken or not.
	resetTried bool
	// dim is set while the brightness is at 30 by this test.
	dim bool
	// ranAtStart is set when the Stream Deck software ran before the
	// first step.
	ranAtStart bool
}

func (t *test) say(s string) { fmt.Fprintln(t.out, s) }

func (t *test) note(format string, a ...any) { fmt.Fprintf(&t.rep, format+"\n", a...) }

// line reads the tester's next line without the spaces around it. ok is
// false when the input ended.
func (t *test) line() (string, bool) {
	if !t.sc.Scan() {
		return "", false
	}
	return strings.TrimSpace(t.sc.Text()), true
}

func (t *test) end() {
	t.say(textEnd)
	t.sc.Scan()
}

// run is the whole test. It returns the exit code.
func run(in io.Reader, out io.Writer, sys system) int {
	t := &test{sc: bufio.NewScanner(in), out: out, sys: sys}
	t.say(textTitle)
	t.say("")
	t.say(textStart)
	if !t.begin() {
		t.say(textNotStarted)
		t.end()
		return 0
	}
	if err := t.makerClosed(true); err != nil {
		if errors.Is(err, errStop) {
			t.say(textNotStarted)
		} else {
			t.say(textNoProcs)
		}
		t.end()
		return 1
	}
	var err error
	if t.one, t.thirtyTwo, err = keyPictures(); err != nil {
		t.say(err.Error())
		t.end()
		return 1
	}

	cs, _ := sys.list()
	var mine []device.HIDCollection
	for _, c := range cs {
		if c.Vendor == streamdeck.Vendor && c.Product == streamdeck.ProductXL {
			mine = append(mine, c)
		}
	}
	if len(mine) == 0 {
		t.say(textNoDeck)
		t.end()
		return 1
	}

	t.header(mine[0])
	if text := t.connect(mine); text != "" {
		t.say("")
		t.say(text)
		return t.finish()
	}
	steps := []func() error{t.step1, t.step2, t.step3, t.step4, t.step5, t.step6}
	for i, step := range steps {
		err := t.before(i + 1)
		if err == nil {
			err = step()
		}
		if err != nil {
			t.abort(err)
			break
		}
	}
	return t.finish()
}

// begin asks whether to begin until the answer is y or n. stop and the end
// of the input count as n.
func (t *test) begin() bool {
	for {
		l, ok := t.line()
		if !ok {
			return false
		}
		switch strings.ToLower(l) {
		case "y":
			return true
		case "n", "stop":
			return false
		}
		t.say(textStart)
	}
}

// makerClosed returns nil once Elgato's Stream Deck software does not run.
// While it runs, it asks the tester to close it and waits for Enter. It
// returns errStop when the input ends, or when the tester types stop and
// stoppable is set, and errProcs when the running programs cannot be
// listed.
func (t *test) makerClosed(stoppable bool) error {
	for {
		runs, err := t.sys.makerRuns()
		if err != nil {
			if t.rep.Len() > 0 {
				t.note("The running programs could not be listed: %v", err)
			}
			return errProcs
		}
		if !runs {
			return nil
		}
		if t.rep.Len() == 0 {
			// Before the report has its top: header writes the line.
			t.ranAtStart = true
		} else {
			t.note("The Stream Deck software was running: nothing sent, the tester was asked to close it.")
		}
		t.say(textMakerRuns)
		l, ok := t.line()
		if !ok || (stoppable && strings.EqualFold(l, "stop")) {
			return errStop
		}
	}
}

// header writes the top of the report.
func (t *test) header(c device.HIDCollection) {
	t.note("Commander write test %s", version)
	t.note("%s", t.sys.windows)
	t.note("Date %s", t.sys.now.Format("2006-01-02 15:04 -0700"))
	t.note("Device %s, release %04x", deviceLabel, c.Release)
	t.note("")
	t.note("The commands are as Elgato's HID documentation describes them (docs.elgato.com/streamdeck/hid: the General Reference and the Stream Deck XL page).")
	t.note("Only the commands of a fixed list are sent. No serial number is read. Of a key picture only the header of each output report is shown.")
	t.note("Nothing is sent while the Stream Deck software (StreamDeck.exe) runs: the program looks before every step.")
	if t.ranAtStart {
		t.note("The Stream Deck software was running at the start: the tester was asked to close it before anything was sent.")
	}
}

// connect finds and opens the Stream Deck's collection and does step 0,
// the reads of the device test. It returns the text to show when the test
// cannot go on, "" when it can.
func (t *test) connect(mine []device.HIDCollection) string {
	t.note("")
	c, offered, ok := streamdeck.Collection(mine)
	if !ok {
		t.note("No collection with a %d-byte feature report that lists one of the reads: nothing sent.", streamdeck.FeatureLen)
		return textUnexpected
	}
	t.note("Collection: usage page %04x usage %04x, input %d, output %d, feature %d bytes; feature reports % x, output reports % x, input reports % x",
		c.UsagePage, c.Usage, c.InputLen, c.OutputLen, c.FeatureLen,
		offered, c.ReportIDs(device.OutputReport), c.ReportIDs(device.InputReport))
	if c.OutputLen != outputLen || c.InputLen < keyReportLen {
		t.note("The documentation gives output reports of %d bytes and a key press report of at least %d bytes: nothing sent.", outputLen, keyReportLen)
		return textUnexpected
	}

	t.note("")
	t.note("Step 0: the reads of the device test (get feature reports), with the raw answer and the time each took")
	d, err := t.sys.open(c)
	if err != nil {
		t.note("The collection could not be opened: %v", err)
		return textNoAnswer
	}
	t.d = d
	t.s = &session{d: d, offered: offered, list: newAllowed(t.one, t.thirtyTwo), w: &t.rep, clock: t.sys.clock}
	sum, _, answered, answers := streamdeck.ReadAll(t.s.get)
	// The serial number goes through the session as well: the refusal is
	// what keeps it from the device, and the report shows it.
	t.s.get(streamdeck.Serial)
	for _, l := range append(sum, "  serial number: not read") {
		t.note("%s", l)
	}
	if !answered {
		t.note("The Stream Deck answered none of the reads: the test stops, nothing was changed.")
		return textNoAnswer
	}
	if info, ok := answers[streamdeck.UnitInfo]; ok {
		rows, columns, width, height := streamdeck.Layout(info)
		if rows != keyRows || columns != keyColumns || width != keySize || height != keySize {
			t.note("The documentation gives %d rows, %d columns and keys of %d x %d pixels: the test stops, nothing was changed.", keyRows, keyColumns, keySize, keySize)
			return textUnexpected
		}
	}
	t.needReset = true
	return ""
}

// before announces a step, waits for Enter or stop, and makes sure the
// Stream Deck software does not run.
func (t *test) before(n int) error {
	t.note("")
	t.note("Step %d of 6: %s", n, stepNames[n])
	t.say("")
	for {
		t.say(fmt.Sprintf(textBefore, n, stepNames[n]))
		l, ok := t.line()
		if !ok || strings.EqualFold(l, "stop") {
			return errStop
		}
		if l == "" {
			break
		}
	}
	return t.makerClosed(true)
}

// step1 only listens: it asks for a press of the top-left key and says
// which key it saw. It sends nothing.
func (t *test) step1() error {
	if err := t.d.Flush(); err != nil {
		t.note("The queued input reports could not be dropped: %v", err)
	}
	t.note("Nothing is sent. Input reports are read for at most %d seconds; of each the header and the %d key bytes are shown.", int(keyWait/time.Second), keyCount)
	t.say(textPressKey)
	keys, err := t.s.listen(keyWait)
	if err != nil {
		return err
	}
	if len(keys) == 0 {
		t.note("%s", textNoPress)
		t.say(textNoPress)
		return nil
	}
	for _, k := range keys {
		t.note("Seen: key %d (key index %d: row %d, column %d).", k+1, k, k/keyColumns+1, k%keyColumns+1)
	}
	t.say(fmt.Sprintf(textSeen, keys[0]+1))
	return nil
}

func (t *test) step2() error {
	t.note("Set Backlight Brightness, %d %%", brightnessLow)
	if err := t.s.set(brightnessReport(brightnessLow)); err != nil {
		return err
	}
	t.dim = true
	return t.askYNO(askDarker, true)
}

func (t *test) step3() error {
	t.note("Set Backlight Brightness, %d %%", brightnessFull)
	if err := t.s.set(brightnessReport(brightnessFull)); err != nil {
		return err
	}
	t.dim = false
	return t.askYNO(askBright, true)
}

func (t *test) step4() error {
	return t.pictureStep(keyTopLeft, t.one, "red with a white 1")
}

func (t *test) step5() error {
	return t.pictureStep(keyBottomRight, t.thirtyTwo, "green with a white 32")
}

// pictureStep uploads one picture to one key and asks which key shows it
// and whether it is upright.
func (t *test) pictureStep(key byte, picture []byte, what string) error {
	chunks := len(keyImageReports(key, picture))
	t.note("Update Key Image, key index %d (by the documentation row %d, column %d, counted from the top left)", key, int(key)/keyColumns+1, int(key)%keyColumns+1)
	t.note("The picture: %s, %d x %d pixels, a JPEG of %d bytes, turned 180 degrees before sending as the Stream Deck XL page asks, in %d output reports (chunks).", what, keySize, keySize, len(picture), chunks)
	if err := t.s.upload(key, picture); err != nil {
		return err
	}
	t.note("An output report has no answer.")
	return t.askKey()
}

// step6 is the reset: Show Logo.
func (t *test) step6() error {
	t.note("Show Logo")
	if err := t.logo(); err != nil {
		return err
	}
	return t.askYNO(askLogo, true)
}

// logo sends the logo command, the reset of the test.
func (t *test) logo() error {
	t.resetTried = true
	if err := t.s.set(logoReport()); err != nil {
		return err
	}
	t.needReset = false
	return nil
}

// abort ends the test before its last step is done: the tester stopped, or
// the Stream Deck did not take a command. When something was sent and the
// logo command was not yet tried, it is sent once, to put the Stream Deck
// back.
func (t *test) abort(cause error) {
	stopped := errors.Is(cause, errStop)
	t.say("")
	switch {
	case stopped:
		t.note("The tester stopped the test here.")
	case errors.Is(cause, errProcs):
		// Whether the Stream Deck software runs is not known: nothing more
		// is sent.
		t.note("The test ends here, without the reset.")
		t.leftDim()
		t.say(textNoProcs)
		return
	default:
		t.note("The test ends here: the Stream Deck did not take the command or stopped answering.")
		t.say(textFailed)
	}
	reset := !t.needReset
	if t.needReset && !t.resetTried {
		t.note("")
		t.note("Reset: Show Logo")
		// The tester cannot stop the reset; stop counts as Enter here.
		if err := t.makerClosed(false); err != nil {
			t.note("The reset was not sent.")
		} else {
			// Between the two brightness steps the brightness goes back
			// to full first: the logo command does not set it.
			if t.dim {
				t.note("Set Backlight Brightness, %d %%", brightnessFull)
				if err := t.s.set(brightnessReport(brightnessFull)); err == nil {
					t.dim = false
				}
			}
			if err := t.logo(); err == nil {
				reset = true
			} else if stopped {
				t.say(textFailed)
			}
		}
	}
	t.leftDim()
	if stopped && reset {
		t.say(textStopped)
	}
}

// leftDim notes that the test ended between the two brightness steps.
func (t *test) leftDim() {
	if t.dim {
		t.note("The brightness was left at %d %%: the reset does not set it. The Stream Deck software sets its own when it starts.", brightnessLow)
	}
}

// askYNO asks a question with the fixed answers y, n and o, and writes the
// question and the answer in the report. After o it asks for a few words.
// prompt is false when the question's own text already says what to type.
func (t *test) askYNO(question string, prompt bool) error {
	t.note("Question: %s", question)
	if prompt {
		t.say(question)
	}
	for {
		if prompt {
			t.say(textAnswers)
		} else {
			t.say(textUpright)
		}
		l, ok := t.line()
		if !ok {
			return errStop
		}
		switch strings.ToLower(l) {
		case "stop":
			return errStop
		case "y", "n":
			t.note("Answer: %s", strings.ToLower(l))
			return nil
		case "o":
			t.say(textDescribe)
			words, ok := t.line()
			if !ok || strings.EqualFold(words, "stop") {
				return errStop
			}
			t.note("Answer: o (something else), in the tester's words: %s", freeText(words))
			return nil
		}
	}
}

// askKey asks which key shows the picture, and when one does, whether the
// picture is upright.
func (t *test) askKey() error {
	t.note("Question: %s", askKey)
	for {
		t.say(textWhichKey)
		l, ok := t.line()
		if !ok || strings.EqualFold(l, "stop") {
			return errStop
		}
		if strings.EqualFold(l, "none") {
			t.note("Answer: none")
			return nil
		}
		if row, column, ok := parseKey(l); ok {
			t.note("Answer: row %d, column %d", row, column)
			break
		}
	}
	return t.askYNO(askUpright, false)
}

// parseKey reads "2 5" as row 2, column 5; a comma between the numbers
// counts as a space. ok is false for anything that is not a row from 1 to
// 4 and a column from 1 to 8.
func parseKey(s string) (row, column int, ok bool) {
	f := strings.Fields(strings.ReplaceAll(s, ",", " "))
	if len(f) != 2 {
		return 0, 0, false
	}
	for i, p := range []*int{&row, &column} {
		if _, err := fmt.Sscan(f[i], p); err != nil || fmt.Sprint(*p) != f[i] {
			return 0, 0, false
		}
	}
	if row < 1 || row > keyRows || column < 1 || column > keyColumns {
		return 0, 0, false
	}
	return row, column, true
}

// freeText keeps of the tester's own words what may go into the report:
// one line of printable characters, at most freeTextMax of them.
func freeText(s string) string {
	var b strings.Builder
	n := 0
	for _, r := range strings.TrimSpace(s) {
		if r == utf8.RuneError || !unicode.IsPrint(r) {
			continue
		}
		if n == freeTextMax {
			break
		}
		b.WriteRune(r)
		n++
	}
	if b.Len() == 0 {
		return "(nothing typed)"
	}
	return b.String()
}

// reportName is "writetest-2026-12-03-2150.txt".
func reportName(now time.Time) string {
	return fmt.Sprintf("writetest-%s.txt", now.Format("2006-01-02-1504"))
}

// issueURL is the page for a new issue with the title and the body filled
// in.
func issueURL(file string) string {
	return testtool.IssueAddress("Write test: "+deviceLabel, "Drag the report file here: "+file)
}

// finish closes the Stream Deck, saves the report next to the program and
// offers the page for a new issue and the folder with the report, as the
// device test does. It returns the exit code.
func (t *test) finish() int {
	if t.d != nil {
		t.d.Close()
	}
	text := testtool.Scrub(t.rep.String())
	name := reportName(t.sys.now)
	path := filepath.Join(t.sys.dir, name)
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	t.say("")
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		fmt.Fprint(t.out, text)
		t.say("")
		t.say(textNotSaved)
		t.say("")
		t.end()
		return 1
	}
	t.say(fmt.Sprintf(textDone, name))
	t.say("")
	if t.askYes() {
		u := issueURL(name)
		if err := t.sys.openURL(u); err != nil {
			// No browser opened: the address itself, to copy.
			t.say(u)
		}
		if t.sys.showFile != nil && t.sys.showFile(path) == nil {
			t.say(textShown)
		} else {
			// No folder opened: where the file is, to find it.
			t.say(path)
		}
		t.say("")
	}
	t.end()
	return 0
}

// askYes asks whether to open the issue page until the answer is y or n.
// The end of the input counts as n.
func (t *test) askYes() bool {
	for {
		t.say(textAsk)
		l, ok := t.line()
		if !ok {
			return false
		}
		switch strings.ToLower(l) {
		case "y":
			return true
		case "n":
			return false
		}
	}
}
