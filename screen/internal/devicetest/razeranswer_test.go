// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"slices"
	"strings"
	"testing"
)

func summed(t *testing.T, line string) []byte {
	t.Helper()
	b := filled(t, 91, line)
	b[89] = 0
	for _, v := range b[3:89] {
		b[89] ^= v
	}
	return b
}

func namedRead(t *testing.T, d Device, name string) Read {
	t.Helper()
	i := slices.IndexFunc(d.Reads, func(r Read) bool { return r.Name == name })
	if i < 0 {
		t.Fatalf("%s has no read %q", d.Name, name)
	}
	return d.Reads[i]
}

func TestWhichAnswersOfARazerDeviceCount(t *testing.T) {
	const another = "it belongs to another command"
	mouse, keyboard := deviceOf(t, 0x1532, 0x0099), deviceOf(t, 0x1532, 0x0287)
	bright, dpi, mode := namedRead(t, mouse, "stored brightness of LED 01"), namedRead(t, mouse, textDPI), namedRead(t, mouse, textDeviceMode)
	fine, color := namedRead(t, keyboard, textPollingRate), *mouse.Zones[0].Shows[0].Packets[0].Reply
	for _, c := range []struct {
		name, answer, want string
		of                 Read
	}{
		{"the brightness", "00 02 1f 00 00 00 03 0f 84 01 01 b2", "", bright},
		{"another transaction", "00 02 ff 00 00 00 03 0f 84 01 01 b2", another, bright},
		{"more packets to come", "00 02 1f 00 01 00 03 0f 84 01 01 b2", another, bright},
		{"another protocol", "00 02 1f 00 00 02 03 0f 84 01 01 b2", another, bright},
		{"another class", "00 02 1f 00 00 00 03 03 84 01 01 b2", another, bright},
		{"another command", "00 02 1f 00 00 00 03 0f 83 01 01 b2", another, bright},
		{"another LED", "00 02 1f 00 00 00 03 0f 84 01 04 b2", another, bright},
		{"another place", "00 02 1f 00 00 00 03 0f 84 00 01 b2", another, bright},
		{"another size", "00 02 1f 00 00 00 02 0f 84 01 01 b2", "it has 2 bytes and not 3", bright},
		{"busy", "00 01 1f 00 00 00 03 0f 84 01 01", "the device says: busy", bright},
		{"failed", "00 03 1f 00 00 00 03 0f 84 01 01", "the device says: failed", bright},
		{"not supported, of another size", "00 05 1f 00 00 00 00 04 85", "the device says: not supported", dpi},
		{"the mode of the mouse", "00 02 1f 00 00 00 02 00 84 03", "", mode},
		{"a mode of one byte", "00 02 1f 00 00 00 01 00 84 03", "", mode},
		{"a mode of three bytes", "00 02 1f 00 00 00 03 00 84 03", "it has 3 bytes and not 2", mode},
		{"the finer polling rate", "00 02 1f 00 00 00 02 00 c0 00 02", "", fine},
		{"a color", "00 02 1f 00 00 00 26 0f 03 00 00 00 00 0a ff", "", color},
		{"a color of another size", "00 02 1f 00 00 00 05 0f 03", "", color},
		{"a color that is still busy", "00 01 1f 00 00 00 26 0f 03", "the device says: busy", color},
	} {
		got := ""
		if err := c.of.Check(summed(t, c.answer)); err != nil {
			got = err.Error()
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	wrong := summed(t, "00 02 1f 00 00 00 03 0f 84 01 01 b2")
	wrong[11]++
	if err := bright.Check(wrong); err == nil || err.Error() != "its checksum is wrong" {
		t.Errorf("a wrong checksum: %v", err)
	}
	for _, d := range razerDevices() {
		for _, r := range d.answers() {
			if err := r.Check(r.Example); err != nil {
				t.Errorf("%s, the example of %q: %v", d.Name, r.Name, err)
			}
		}
	}
}

func TestAnAnswerToAnotherProgramStaysOut(t *testing.T) {
	b := razerBench(t)
	b.setup = func(f *Fake) {
		serial := summed(t, "00 02 1f 00 00 00 16 00 82 53 45 52 49 41 4c 37 37")
		for i := range f.reads {
			f.reads[i].Example = serial
		}
	}
	b.press("1", "", "n", "n", "n", "n", "n", "")
	if code := b.run(); code != 0 {
		t.Fatalf("code %d\n%s", code, b.out.String())
	}
	line := "read feature report 00 02 1f 00 00 00 16 00 82 + 82 bytes left out\n"
	if n := strings.Count(b.report.String(), line); n != 2*8+3*2*2 {
		t.Errorf("%d answers with only their first bytes, want 28:\n%s", n, b.report.String())
	}
	wants(t, "report", b.report.String(), "Not the expected answer: it belongs to another command\n")
}
