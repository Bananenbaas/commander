// SPDX-License-Identifier: GPL-2.0-or-later

package device

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func changed(cs []HIDCollection, release uint16, change func([]HIDCollection)) []HIDCollection {
	out := slices.Clone(cs)
	for i := range out {
		out[i].Release = release
	}
	if change != nil {
		change(out)
	}
	return out
}

func layoutErr(t *testing.T, cs []HIDCollection) *LayoutError {
	t.Helper()
	_, err := kb7Layout.Find(cs)
	var le *LayoutError
	if !errors.As(err, &le) || !errors.Is(err, ErrNotFound) || errors.Is(err, ErrMultiple) {
		t.Fatalf("err = %v, want a LayoutError that counts as not found", err)
	}
	return le
}

func TestOnlyCollectionsOfTheDeviceItself(t *testing.T) {
	const ours, second, unread, foreign, half, elsewhere = `\\?\hid#vid_10f5&pid_5038&mi_02&col04#1`, `\\?\hid#vid_10f5&pid_5038&mi_02&col05#1`,
		`\\?\hid#vid_10f5&pid_5038&mi_02&col06#1`, `\\?\hid#vid_10f5&pid_5038&mi_02&col04#2`, `\\?\hid#vid_10f5&pid_5038&mi_02&col05#2`, `\\?\hid#vid_1234&pid_5678#1`
	l := &Layout{Vendor: 0x10f5, Product: 0x5038}
	describe := func(p string) (HIDCollection, bool) {
		switch p {
		case ours, second:
			return HIDCollection{Vendor: 0x10f5, Product: 0x5038, UsagePage: 0xff01}, true
		case unread:
			return HIDCollection{}, false
		case foreign:
			return HIDCollection{Vendor: 0x10f5, Product: 0x5039, UsagePage: 0xff01}, true
		case half:
			return HIDCollection{Vendor: 0x1234, Product: 0x5038}, false
		}
		t.Errorf("described %s", p)
		return HIDCollection{}, false
	}
	got := l.among([]string{foreign, ours, half, second, elsewhere, unread}, describe)
	want := []HIDCollection{
		{Path: ours, Vendor: 0x10f5, Product: 0x5038, UsagePage: 0xff01, Interface: 2, Number: 4},
		{Path: second, Vendor: 0x10f5, Product: 0x5038, UsagePage: 0xff01, Interface: 2, Number: 5},
		{Path: unread, Vendor: 0x10f5, Product: 0x5038, Unread: true, Interface: 2, Number: 6},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	if got := l.among([]string{foreign, half}, describe); got != nil {
		t.Errorf("only another device: %+v", got)
	}
}

func TestUnknownReleaseWithTheSameLayoutOpens(t *testing.T) {
	for _, cs := range [][]HIDCollection{kb7Collections, kb7Collections0141} {
		if _, err := kb7Layout.Find(changed(cs, 0x0142, nil)); err != nil {
			t.Errorf("release 0142 laid out as measured: %v", err)
		}
	}
}

func TestIssue30WithOneMoreReportChanged(t *testing.T) {
	le := layoutErr(t, changed(kb7Collections0141, 0x0142, func(cs []HIDCollection) { cs[8].InputLen = 9 }))
	if le.Release != 0x0142 || le.Version != "1.42" || le.Known || len(le.Found) != 9 {
		t.Errorf("%+v", le)
	}
	if want := "device: KB7 not found: no notification (0xff01) collection with the expected reports"; le.Error() != want {
		t.Errorf("%q, want %q", le.Error(), want)
	}
	want := "no notification (0xff01) collection with the expected reports; release 0142 lists" +
		" interface 0 ff90:ff00 in 65 out 65 feature 65," +
		" interface 1 ff00:0001 in 65 out 65 feature 65," +
		" interface 2 collection 1 ff02:0001 in 12 out 0 feature 0," +
		" interface 2 collection 2 ff03:0001 in 0 out 0 feature 1044," +
		" interface 2 collection 3 0001:0006 in 21 out 0 feature 0," +
		" interface 2 collection 4 000c:0001 in 4 out 0 feature 0," +
		" interface 2 collection 5 0001:0080 in 2 out 0 feature 0," +
		" interface 2 collection 6 ff01:0001 in 9 out 0 feature 0," +
		" interface 3 0001:0006 in 9 out 2 feature 0"
	if le.Details() != want {
		t.Errorf("details\n got %s\nwant %s", le.Details(), want)
	}
}

func TestAPartTwiceOnOneDeviceIsNotTwoDevices(t *testing.T) {
	extra := kb7Collections[4]
	extra.Number = 9
	le := layoutErr(t, append(slices.Clone(kb7Collections), extra))
	if le.Problem != "more than one notification (0xff01) collection" {
		t.Errorf("problem %q", le.Problem)
	}
}

func TestTwoRefusedDevicesStayMoreThanOne(t *testing.T) {
	half := kb7Collections[:3]
	if _, err := kb7Layout.Find(append(slices.Clone(half), half...)); !errors.Is(err, ErrMultiple) {
		t.Errorf("err = %v, want ErrMultiple", err)
	}
}

func TestVersionOnlyWhereItWasMeasured(t *testing.T) {
	cs := []HIDCollection{{UsagePage: 1, Usage: 6, Release: 0x0110}}
	var le *LayoutError
	if _, err := HIDPP("G703", 1, 2).Find(cs); !errors.As(err, &le) || le.Version != "" || le.Release != 0x0110 {
		t.Errorf("%+v", le)
	}
}

type look struct {
	after time.Duration
	err   error
	want  Refusal
}

func TestJudge(t *testing.T) {
	at := func(cs []HIDCollection) error { _, err := kb7Layout.Find(cs); return err }
	short := func(cs []HIDCollection) { cs[4].InputLen = 7 }
	refused := at(changed(kb7Collections, 0x0142, short))
	other := at(changed(kb7Collections, 0x0142, func(cs []HIDCollection) { cs[6].InputLen = 7 }))
	known := at(changed(kb7Collections, 0x0141, short))
	unread := at(changed(kb7Collections, 0x0142, func(cs []HIDCollection) { cs[4] = HIDCollection{Interface: 2, Number: 3, Unread: true} }))
	reversed := changed(kb7Collections, 0x0142, short)
	slices.Reverse(reversed)
	s := time.Second
	firmware, incomplete, none := Refusal{Kind: Firmware, Version: "1.42"}, Refusal{Kind: Incomplete}, Refusal{}
	for name, tt := range map[string]struct {
		looks []look
		log   string
	}{
		"ten seconds": {[]look{{0, refused, none}, {4 * s, refused, none}, {4 * s, refused, none}, {2*s - 1, refused, none}, {1, refused, firmware}, {2 * s, refused, firmware}},
			"KB7: connected, but Commander doesn't support its firmware yet: no notification (0xff01) collection"},
		"another order":     {[]look{{0, refused, none}, {5 * s, at(reversed), none}, {5 * s, refused, firmware}}, "release 0142 lists"},
		"known release":     {[]look{{0, known, none}, {5 * s, known, none}, {5 * s, known, incomplete}}, "KB7: connected, but not all of it is there"},
		"unread":            {[]look{{0, unread, none}, {5 * s, unread, none}, {5 * s, unread, none}, {5 * s, unread, none}}, "interface 2 collection 3 unreadable"},
		"changes":           {[]look{{0, refused, none}, {5 * s, other, none}, {4 * s, other, none}, {4 * s, other, none}, {2 * s, other, firmware}}, "touch (0xff02)"},
		"a gap":             {[]look{{0, refused, none}, {4 * s, refused, none}, {5*s + 1, refused, none}, {5 * s, refused, none}, {5 * s, refused, firmware}}, "KB7"},
		"clock set back":    {[]look{{0, refused, none}, {5 * s, refused, none}, {-time.Hour, refused, none}, {5 * s, refused, none}, {5 * s, refused, firmware}}, "KB7"},
		"gone in between":   {[]look{{0, refused, none}, {5 * s, ErrNotFound, none}, {4 * s, refused, none}, {4 * s, refused, none}}, ""},
		"opens":             {[]look{{0, refused, none}, {5 * s, refused, none}, {5 * s, refused, firmware}, {s, nil, none}, {s, refused, none}}, "KB7"},
		"unplugged":         {[]look{{0, refused, none}, {5 * s, refused, none}, {5 * s, refused, firmware}, {s, ErrNotFound, none}}, "KB7"},
		"held by a program": {[]look{{0, refused, none}, {5 * s, refused, none}, {5 * s, errors.New("access denied"), none}}, ""},
		"two devices":       {[]look{{0, ErrMultiple, none}, {5 * s, ErrMultiple, none}, {5 * s, ErrMultiple, none}}, ""},
		"later looks":       {[]look{{0, refused, none}, {5 * s, refused, none}, {5 * s, refused, firmware}, {time.Hour, refused, firmware}, {time.Hour, other, none}}, "KB7"},
	} {
		t.Run(name, func(t *testing.T) {
			now := time.Unix(1000, 0)
			var log []string
			j := &Judge{Now: func() time.Time { return now }, Logf: func(f string, a ...any) { log = append(log, fmt.Sprintf(f, a...)) }}
			for i, l := range tt.looks {
				now = now.Add(l.after)
				if got := j.See(l.err); got != l.want || j.Refusal() != l.want || j.Of(l.err) != l.want {
					t.Fatalf("look %d: %+v, want %+v", i, got, l.want)
				}
			}
			if tt.log == "" {
				if len(log) != 0 {
					t.Errorf("logged %q, want nothing", log)
				}
			} else if len(log) != 1 || !strings.Contains(log[0], tt.log) {
				t.Errorf("logged %q, want one line with %q", log, tt.log)
			}
		})
	}
}

func TestJudgeOfAnotherError(t *testing.T) {
	now := time.Unix(1000, 0)
	j := &Judge{Now: func() time.Time { return now }}
	_, refused := kb7Layout.Find(kb7Collections[:3])
	if j.Undecided() {
		t.Error("undecided before a look")
	}
	for range 3 {
		j.See(refused)
		now = now.Add(5 * time.Second)
		if got := j.Undecided(); got != (now.Unix() < 1015) {
			t.Errorf("undecided = %v at %v", got, now.Unix())
		}
	}
	if j.Of(refused).Kind != Incomplete {
		t.Error("the error that was judged isn't known")
	}
	_, half := kb7Layout.Find(kb7Collections[:2])
	for _, err := range []error{nil, ErrNotFound, half} {
		if j.Of(err) != (Refusal{}) {
			t.Errorf("Of(%v) = %+v", err, j.Of(err))
		}
	}
}

func TestDetailsHoldNoPathOrName(t *testing.T) {
	cs := slices.Clone(kb7Collections[:3])
	for i := range cs {
		cs[i].Path, cs[i].Name = `\\?\hid#vid_10f5&pid_5038#SERIAL1`, "NAME1"
	}
	le := layoutErr(t, cs)
	for _, text := range []string{le.Details(), le.Error()} {
		if strings.Contains(text, "SERIAL1") || strings.Contains(text, "NAME1") {
			t.Errorf("%q shows what a device path or name holds", text)
		}
	}
}
