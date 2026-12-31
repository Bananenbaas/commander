// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/answer/answertest"
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/deviceread"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
)

type pilot struct {
	b    *bench
	read int
	keys int
}

func (p *pilot) Next(ctx context.Context, wait time.Duration) (Line, error) {
	if wait == time.Millisecond {
		return Line{}, errQuiet
	}
	if p.keys++; p.keys > 3000 || ctx.Err() != nil {
		return Line{}, errStopped
	}
	new := p.b.out.String()[p.read:]
	p.read = p.b.out.Len()
	p.b.now = p.b.now.Add(3 * time.Second)
	text := ""
	for _, c := range [][2]string{
		{"Which devices do you want", "all"}, {"with spaces between them, or all", "all"}, {textAsk, "y"}, {"What are the brand", answertest.Text},
		{"You can also type all or none", "all"}, {textHowToAnswer, "5"}, {textYesNoOther, "o"}, {textDescribe, answertest.Text},
		{textDeckWhichHow, "1 1"}, {textColorList, "1"}, {textWhere, answertest.Text}, {textAllLights, answertest.Text}, {"type s and press Enter", "s"},
	} {
		if strings.Contains(new, c[0]) {
			text = c[1]
		}
	}
	return Line{Text: text, At: p.b.now}, nil
}

type manner struct {
	name   string
	answer func(d Device, r Read, length int) []byte
}

func sealFor(d Device) func([]byte) {
	if d.Vendor == razerVendor {
		return func(b []byte) { b[razerChecksumAt] = razerSum(b) }
	}
	return nil
}

func manners() []manner {
	return []manner{
		{"only text", func(_ Device, _ Read, length int) []byte { return answertest.Fill(length) }},
		{"text after the right start", func(d Device, r Read, length int) []byte {
			b := answertest.Fill(length)
			copy(b, r.Example[:min(len(r.Example), max(9, len(r.Answer.Bytes)))])
			if seal := sealFor(d); seal != nil {
				seal(b)
			}
			return b
		}},
		{"the most text that still counts", func(d Device, r Read, length int) []byte {
			example := make([]byte, length)
			if copy(example, r.Example) == 0 {
				copy(example, r.Answer.Bytes)
			}
			rule := r.rule()
			return answertest.Fullest(example, sealFor(d), func(b []byte) bool {
				_, err := rule.Take(b, length)
				return err == nil && (rule.Is == nil || rule.Is(b)) && (bytes.HasPrefix(b, rule.Starts) || rule.ZeroNumber && b[0] == 0)
			})
		}},
	}
}

func fullOf(m manner, d Device, c device.HIDCollection) *Fake {
	f := NewFake(d, c)
	f.reads = nil
	for _, r := range d.answers() {
		length := c.InputLen
		if r.Answer.Kind == device.FeatureReport {
			length = c.FeatureLen
		}
		if r.Example == nil {
			r.Example = r.Answer.Bytes
		}
		r.Example = m.answer(d, r, length)
		f.reads = append(f.reads, r)
	}
	for _, p := range d.packets() {
		if p.Reply != nil {
			r := *p.Reply
			r.Ask, r.Example = p, p.Reply.Example
			length := c.InputLen
			if r.Answer.Kind == device.FeatureReport {
				length = c.FeatureLen
			}
			if r.Example == nil {
				r.Example = r.Answer.Bytes
			}
			r.Example = m.answer(d, r, length)
			f.reads = append(f.reads, r)
		}
	}
	f.Queue = nil
	for _, l := range d.listens() {
		b := answertest.Fill(c.InputLen)
		copy(b, l.Example)
		b[4] = 1
		f.Queue = append(f.Queue, answertest.Fill(c.InputLen), b)
	}
	return f
}

func walkBench(t *testing.T, m manner, d Device, others ...Device) *bench {
	b := newBench(t, append([]Device{d}, others...)...)
	for i := range b.cs {
		b.cs[i].Path = fmt.Sprintf(`\\?\hid#vid_1234#%s#%d`, answertest.Text, i)
	}
	b.lighting = WindowsLighting{All: TurnedOff, This: TurnedOff}
	b.sys.In = &pilot{b: b}
	b.sys.Open = func(c device.HIDCollection, _ Use) (Handle, error) {
		for _, x := range append([]Device{d}, others...) {
			if x.takes(c) {
				f := fullOf(m, x, c)
				b.fakes = append(b.fakes, f)
				return f, nil
			}
		}
		return nil, errors.New("no such device")
	}
	return b
}

func walked(t *testing.T, name string, b *bench) {
	t.Helper()
	Run(context.Background(), b.sys)
	if len(b.urls) == 0 {
		t.Errorf("%s: the run ended before the page for an issue:\n%s", name, b.out.String())
	}
	for where, text := range map[string]string{"report": b.report.String(), "screen": b.out.String(), "address of the issue": strings.Join(b.urls, "\n")} {
		answertest.Absent(t, name+", the "+where, text)
	}
}

func TestNoAnswerBringsItsTextIntoTheReport(t *testing.T) {
	for _, m := range manners() {
		for _, d := range slices.Concat(AllDevices(), boardExamples()) {
			name := fmt.Sprintf("%s (%04x:%04x), %s", d.Name, d.Vendor, d.Product, m.name)
			b := walkBench(t, m, d)
			if d.ReadOnly {
				b.sys.Devices, b.sys.BoardMaker = nil, exampleMaker(d.Vendor)
			}
			walked(t, name, b)
			if got := 0; len(d.Reads) > 0 {
				for _, f := range b.fakes {
					got += f.Reads
				}
				if got < len(d.Reads) {
					t.Errorf("%s: only %d answers were read", name, got)
				}
			}
		}
		for _, cooler := range watched(AllDevices()) {
			name := fmt.Sprintf("watching %s, %s", cooler.Name, m.name)
			b := walkBench(t, m, deviceOf(t, 0x1e71, 0x2012), cooler)
			b.sys.Devices = b.sys.Devices[:1]
			walked(t, name, b)
			if !slices.ContainsFunc(b.fakes, func(f *Fake) bool { return f.c.Product == cooler.Product && f.Reads > 0 }) {
				t.Errorf("%s: the pump wasn't read", name)
			}
		}
	}
}

func TestNoReaderBringsItsTextIntoTheReport(t *testing.T) {
	for name, start := range map[string]func(request, answer []byte){
		"only text": func([]byte, []byte) {},
		"text after the right start": func(request, a []byte) {
			switch {
			case len(request) == razerLen:
				copy(a, request[:11])
				a[1] = razerDone
				a[razerChecksumAt] = razerSum(a)
			case request[0] < 0x10:
				a[0] = request[0]
			default:
				a[0], a[1] = request[0]+1, request[1]
			}
		},
	} {
		for _, dev := range deviceread.Examples() {
			b := newBench(t)
			b.cs = dev.Collections
			b.sys.In = &pilot{b: b}
			b.reads(func(request []byte) []byte {
				a := answertest.Fill(max(dev.Collections[0].FeatureLen, dev.Collections[0].InputLen))
				start(request, a)
				return a
			})
			b.sys.Access.OpenHIDPP = func(uint16, uint16) (hidpp.Transport, error) {
				return &hidpp.Fake{Answer: func(req []byte) [][]byte {
					a := answertest.Fill(hidpp.LongLen)
					if name != "only text" {
						copy(a, req[:7])
						a[4], a[5] = 4, 2
					}
					return [][]byte{a}
				}}, nil
			}
			walked(t, fmt.Sprintf("%s (%04x:%04x), %s", dev.Name, dev.Vendor, dev.Product, name), b)
			answers := strings.Count(b.report.String(), "answer") + strings.Count(b.report.String(), "error")
			if answers == 0 {
				t.Errorf("%s: nothing was asked", dev.Name)
			}
		}
	}
}

func TestNoErrorBringsItsTextIntoTheReport(t *testing.T) {
	odd := &fs.PathError{Op: "open", Path: `D:\Support of ` + answertest.Text + `\mouse ` + answertest.Text + `.txt`, Err: errors.New(`no access to \\?\hid#vid_1532#` + answertest.Text)}
	for _, dev := range deviceread.Examples()[:3] {
		b := newBench(t)
		b.cs = dev.Collections
		b.sys.In = &pilot{b: b}
		b.sys.Access.Clock = b.sys.Now
		b.sys.Access.OpenHIDPP = func(uint16, uint16) (hidpp.Transport, error) { return nil, odd }
		b.sys.Access.OpenFeature = func(device.HIDCollection) (deviceread.FeatureTransport, error) { return nil, odd }
		walked(t, "an error of "+dev.Name, b)
	}
	for _, change := range []func(*bench){
		func(b *bench) {
			b.sys.Open = func(device.HIDCollection, Use) (Handle, error) { return nil, odd }
		},
		func(b *bench) { b.sys.Programs = func() ([]string, error) { return nil, odd } },
		func(b *bench) { b.lightingErr = odd },
		func(b *bench) {
			b.setup = func(f *Fake) { f.OnSend = func([]byte) error { return odd } }
		},
		func(b *bench) {
			b.setup = func(f *Fake) { f.OnGet = func([]byte) error { return odd } }
		},
	} {
		b := gigabyteBench(t, 0x5711)
		b.cs = append(b.cs, lampArray(0x5711))
		b.sys.In = &pilot{b: b}
		change(b)
		walked(t, "an error of a board", b)
	}
	b := newBench(t)
	b.sys.List = func() ([]device.HIDCollection, error) { return nil, odd }
	b.sys.In = &pilot{b: b}
	Run(context.Background(), b.sys)
	answertest.Absent(t, "the report of an error of the list", b.report.String()+b.out.String())
}
