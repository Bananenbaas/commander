// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"bytes"
	"encoding/hex"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/streamdeck"
)

// testSession is a session on a fake Stream Deck that lists every report
// id, with the list of the test.
func testSession(t *testing.T) (*session, *fakeDeck, *bytes.Buffer) {
	t.Helper()
	one, thirtyTwo, err := keyPictures()
	if err != nil {
		t.Fatal(err)
	}
	var every []byte
	for id := range 256 {
		every = append(every, byte(id))
	}
	f := &fakeDeck{answers: deckAnswers()}
	var raw bytes.Buffer
	return &session{d: f, offered: every, list: newAllowed(one, thirtyTwo), w: &raw, clock: fixedClock}, f, &raw
}

// The list is the design's: the brightness at 30 and at 100, the logo, and
// the two pictures to their two keys. The bytes are written out here.
func TestAllowedIsTheDesignList(t *testing.T) {
	one, thirtyTwo, err := keyPictures()
	if err != nil {
		t.Fatal(err)
	}
	a := newAllowed(one, thirtyTwo)
	var features []string
	for _, f := range a.features {
		features = append(features, hex.EncodeToString(f))
	}
	if !slices.Equal(features, []string{setBrightness30, setBrightness100, setLogo}) {
		t.Errorf("feature reports %q", features)
	}
	n := len(wantHeaders(0, len(one)))
	if len(a.outputs) != n+len(wantHeaders(31, len(thirtyTwo))) {
		t.Fatalf("%d output reports", len(a.outputs))
	}
	checkUpload(t, a.outputs[:n], 0, one)
	checkUpload(t, a.outputs[n:], 31, thirtyTwo)
	if !slices.Equal(streamdeck.Reads, []byte{0x05, 0x04, 0x07, 0x08, 0x0a}) {
		t.Errorf("the reads are % x", streamdeck.Reads)
	}
}

// TestSendsOnlyTheList offers the session everything else: every report id
// with every command as a feature report and as an output report, every
// brightness, every key, the commands the documentation names and the test
// must not send. Nothing of it reaches the device.
func TestSendsOnlyTheList(t *testing.T) {
	s, f, raw := testSession(t)
	refused := func(what string, err error) {
		t.Helper()
		if !errors.Is(err, errRefused) {
			t.Errorf("%s: %v, want errRefused", what, err)
		}
		if len(f.calls) != 0 {
			t.Fatalf("%s reached the device: %v", what, f.calls)
		}
	}
	featureOf := func(b ...byte) []byte {
		r := make([]byte, 32)
		copy(r, b)
		return r
	}
	outputOf := func(b ...byte) []byte {
		r := make([]byte, 1024)
		copy(r, b)
		return r
	}

	// Feature reports: every id with every command.
	for id := range 256 {
		for cmd := range 256 {
			r := featureOf(byte(id), byte(cmd))
			if hex.EncodeToString(r) == setLogo {
				continue
			}
			refused("set feature report "+hex.EncodeToString(r[:2]), s.set(r))
		}
	}
	// Every brightness but 30 and 100.
	for v := range 256 {
		if v == 30 || v == 100 {
			continue
		}
		refused("brightness", s.set(featureOf(0x03, 0x08, byte(v))))
	}
	// The setters the documentation names and the test leaves alone, and
	// the three of the list with anything changed.
	for what, r := range map[string][]byte{
		"sleep duration, 600 s":     featureOf(0x03, 0x0d, 0x58, 0x02, 0x00, 0x00),
		"sleep duration, off":       featureOf(0x03, 0x0d),
		"fill the LCD":              featureOf(0x03, 0x05, 0xff, 0x00, 0x00),
		"fill a key":                featureOf(0x03, 0x06, 0x00, 0xff, 0x00, 0x00),
		"show a background":         featureOf(0x03, 0x13, 0x00),
		"logo with a byte more":     featureOf(0x03, 0x02, 0x01),
		"brightness 30 and a byte":  featureOf(0x03, 0x08, 0x1e, 0x01),
		"brightness 100 and a byte": featureOf(0x03, 0x08, 0x64, 0x00, 0x00, 0x01),
		"logo, 2 bytes":             {0x03, 0x02},
		"logo, 33 bytes":            append(featureOf(0x03, 0x02), 0x00),
		"brightness 30, 64 bytes":   append(featureOf(0x03, 0x08, 0x1e), make([]byte, 32)...),
		"serial number as a set":    featureOf(0x06),
		"nothing":                   nil,
	} {
		refused(what, s.set(r))
	}

	// Output reports: every id with every command, empty and with the
	// first chunk of a picture behind it.
	chunk := s.list.outputs[0]
	for id := range 256 {
		for cmd := range 256 {
			refused("output report", s.write(outputOf(byte(id), byte(cmd))))
			r := bytes.Clone(chunk)
			r[0], r[1] = byte(id), byte(cmd)
			if id == 0x02 && cmd == 0x07 {
				continue
			}
			refused("a picture as output report "+hex.EncodeToString(r[:2]), s.write(r))
		}
	}
	// The pictures go to their own key only: 1 to key 0, 32 to key 31.
	last := s.list.outputs[len(s.list.outputs)-1]
	for key := range 256 {
		r := bytes.Clone(chunk)
		r[2] = byte(key)
		if key != 0 {
			refused("the picture with 1 to another key", s.write(r))
		}
		r = bytes.Clone(last)
		r[2] = byte(key)
		if key != 31 {
			refused("the picture with 32 to another key", s.write(r))
		}
	}
	other := bytes.Clone(chunk)
	other[imageHeaderLen+20] ^= 0xff
	short := bytes.Clone(chunk)[:64]
	fullScreen := bytes.Clone(chunk)
	fullScreen[1] = 0x08
	background := bytes.Clone(chunk)
	background[1] = 0x0d
	for what, r := range map[string][]byte{
		"another picture to key 0":  other,
		"a short output report":     short,
		"a full-screen picture":     fullScreen,
		"a background":              background,
		"an empty report 02":        outputOf(0x02),
		"an empty key image, key 0": outputOf(0x02, 0x07, 0x00, 0x01),
		"nothing":                   nil,
	} {
		refused(what, s.write(r))
	}
	if n := strings.Count(raw.String(), "refused, not sent"); n == 0 {
		t.Error("the refusals are not in the report")
	}

	// Reads: every report id, on a collection that lists them all. Only
	// the five reads of the device test reach the device; the serial number
	// and the setter id do not.
	for id := range 256 {
		id := byte(id)
		before := len(f.calls)
		_, err := s.get(id)
		if slices.Contains([]byte{0x05, 0x04, 0x07, 0x08, 0x0a}, id) {
			if err != nil || len(f.calls) != before+1 {
				t.Errorf("read %02x: %v", id, err)
			}
			continue
		}
		if !errors.Is(err, errRefused) || len(f.calls) != before {
			t.Errorf("get feature report %02x: %v, calls %v", id, err, f.calls[before:])
		}
	}
	if getAllowed(0x06) || getAllowed(0x03) {
		t.Error("the serial number or the setter id may be read")
	}
	// A read the collection does not list is not sent.
	s.offered = []byte{0x06, 0x03}
	before := len(f.calls)
	for _, id := range []byte{0x05, 0x04, 0x07, 0x08, 0x0a, 0x06, 0x03} {
		if _, err := s.get(id); err == nil {
			t.Errorf("feature report %02x was read", id)
		}
	}
	if len(f.calls) != before {
		t.Errorf("asked %v of a collection that lists none of the reads", f.calls[before:])
	}
}

// What is on the list is sent as it is.
func TestSendsTheList(t *testing.T) {
	s, f, _ := testSession(t)
	for _, r := range s.list.features {
		if err := s.set(r); err != nil {
			t.Errorf("set % x: %v", r[:3], err)
		}
	}
	for _, r := range s.list.outputs {
		if err := s.write(r); err != nil {
			t.Errorf("write % x: %v", r[:8], err)
		}
	}
	if len(f.sets) != 3 || len(f.outs) != len(s.list.outputs) {
		t.Errorf("%d sets, %d output reports", len(f.sets), len(f.outs))
	}
	wroteOnlyTheList(t, f)
}

// Listening only reads: no feature report and no output report.
func TestListenSendsNothing(t *testing.T) {
	s, f, _ := testSession(t)
	f.inputs = [][]byte{keyReport(), {0x01, 0x00}, {}, keyReport(5)}
	keys, err := s.listen(20 * time.Second)
	if err != nil || !slices.Equal(keys, []int{5}) {
		t.Errorf("keys %v, %v", keys, err)
	}
	if !slices.Equal(f.calls, []string{"read", "read", "read", "read"}) {
		t.Errorf("calls %v", f.calls)
	}

	// A device that keeps sending reports without a press does not hold
	// the test.
	s, f, _ = testSession(t)
	f.inputs = slices.Repeat([][]byte{keyReport()}, 1000)
	if keys, err := s.listen(20 * time.Second); err != nil || keys != nil || len(f.calls) != listenMax {
		t.Errorf("keys %v, %v, %d reads", keys, err, len(f.calls))
	}

	// The time is up: nothing more is read.
	s, f, _ = testSession(t)
	now := t0
	s.clock = func() time.Time { now = now.Add(15 * time.Second); return now }
	f.inputs = [][]byte{keyReport(), keyReport(3)}
	if keys, _ := s.listen(20 * time.Second); keys != nil || len(f.calls) != 1 {
		t.Errorf("keys %v, %d reads", keys, len(f.calls))
	}
}

func TestPressedKeys(t *testing.T) {
	if keys, ok := pressedKeys(keyReport(0, 31)); !ok || !slices.Equal(keys, []int{0, 31}) {
		t.Errorf("keys %v, %v", keys, ok)
	}
	// A report that says it has fewer keys, or is shorter, is read no
	// further than it goes.
	if keys, ok := pressedKeys([]byte{0x01, 0x00, 0x02, 0x00, 0x00, 0x01, 0x01}); !ok || !slices.Equal(keys, []int{1}) {
		t.Errorf("keys %v, %v", keys, ok)
	}
	if keys, ok := pressedKeys([]byte{0x01, 0x00, 0x20, 0x00, 0x01}); !ok || !slices.Equal(keys, []int{0}) {
		t.Errorf("keys %v, %v", keys, ok)
	}
	for _, r := range [][]byte{nil, {0x01}, {0x02, 0x00, 0x20, 0x00, 0x01}, {0x01, 0x03, 0x20, 0x00, 0x01}} {
		if _, ok := pressedKeys(r); ok {
			t.Errorf("% x is read as a key press report", r)
		}
	}
}

// near reports whether a pixel is close to a colour: a JPEG does not keep
// the exact values.
func near(got color.Color, want color.RGBA) bool {
	r, g, b, _ := got.RGBA()
	d := func(a uint32, b uint8) int {
		v := int(a>>8) - int(b)
		return max(v, -v)
	}
	return d(r, want.R) < 60 && d(g, want.G) < 60 && d(b, want.B) < 60
}

// The pictures as uploaded are JPEGs of 96 by 96 pixels that show the
// drawn picture turned half a turn.
func TestKeyPictures(t *testing.T) {
	one, thirtyTwo, err := keyPictures()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name    string
		jpeg    []byte
		field   color.RGBA
		white   []image.Point // in the upright picture
		colored []image.Point
	}{
		// The 1 has its flag on the left of the stem and its foot at the
		// bottom; the 3 of 32 is open on the left and the 2 has its foot
		// at the bottom.
		{"1", one, fieldRed,
			[]image.Point{{48, 24}, {40, 32}, {48, 48}, {40, 72}, {56, 72}},
			[]image.Point{{2, 2}, {93, 93}, {56, 32}, {32, 72}, {64, 72}, {40, 48}}},
		{"32", thirtyTwo, fieldGreen,
			[]image.Point{{8, 24}, {40, 32}, {24, 48}, {8, 72}, {56, 72}, {88, 72}, {88, 32}},
			[]image.Point{{2, 2}, {93, 93}, {8, 40}, {48, 48}, {56, 40}, {72, 40}}},
	} {
		t.Logf("%s: a JPEG of %d bytes", c.name, len(c.jpeg))
		if !bytes.HasPrefix(c.jpeg, []byte{0xff, 0xd8}) {
			t.Errorf("%s: not a JPEG", c.name)
		}
		img, err := jpeg.Decode(bytes.NewReader(c.jpeg))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if img.Bounds() != image.Rect(0, 0, 96, 96) {
			t.Errorf("%s: %v, want 96 x 96", c.name, img.Bounds())
		}
		// A point of the upright picture is at the opposite place in the
		// uploaded one.
		at := func(p image.Point) color.Color { return img.At(95-p.X, 95-p.Y) }
		for _, p := range c.white {
			if !near(at(p), digitWhite) {
				t.Errorf("%s: %v is %v, want white", c.name, p, at(p))
			}
		}
		for _, p := range c.colored {
			if !near(at(p), c.field) {
				t.Errorf("%s: %v is %v, want the field colour", c.name, p, at(p))
			}
		}
	}
}

// A picture that is mirrored or turned does not look like the upright one.
func TestPicturesTellUpright(t *testing.T) {
	for _, number := range []string{"1", "32"} {
		img := drawKey(fieldRed, number)
		same := func(to func(x, y int) (int, int)) bool {
			for y := range 96 {
				for x := range 96 {
					tx, ty := to(x, y)
					if img.RGBAAt(x, y) != img.RGBAAt(tx, ty) {
						return false
					}
				}
			}
			return true
		}
		if same(func(x, y int) (int, int) { return 95 - x, y }) ||
			same(func(x, y int) (int, int) { return x, 95 - y }) ||
			same(func(x, y int) (int, int) { return 95 - x, 95 - y }) {
			t.Errorf("%s looks the same mirrored or turned", number)
		}
		turned := rotate180(img)
		if turned.RGBAAt(0, 0) != img.RGBAAt(95, 95) || turned.RGBAAt(10, 80) != img.RGBAAt(85, 15) || rotate180(turned).RGBAAt(40, 32) != img.RGBAAt(40, 32) {
			t.Errorf("%s: rotate180 does not turn half a turn", number)
		}
	}
}
