// SPDX-License-Identifier: GPL-2.0-or-later

package deviceread

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/answer"
	"github.com/Bananenbaas/commander/screen/internal/answer/answertest"
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
	"github.com/Bananenbaas/commander/screen/internal/streamdeck"
)

func fullest(t *testing.T, name string, r answer.Rule, example []byte, seal func([]byte)) []byte {
	t.Helper()
	accepted := func(b []byte) bool {
		_, err := r.Take(b, len(b))
		return err == nil && bytes.HasPrefix(b, r.Starts)
	}
	if !accepted(example) {
		t.Fatalf("%s: the example isn't accepted: % x", name, example)
	}
	return answertest.Fullest(example, seal, accepted)
}

func noTextIn(t *testing.T, name string, r answer.Rule, b []byte, says func([]byte) string) {
	t.Helper()
	a, err := r.Take(b, len(b))
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if answertest.Find(string(b)) == "" {
		t.Errorf("%s: this answer has no text to find: % x", name, b)
	}
	answertest.Absent(t, name, a.String()+"\n"+says(a.Bytes()))
}

func TestTheFullestAnswerThatCountsShowsNoText(t *testing.T) {
	for _, cmd := range krakenAllowlist {
		want := cmd.answer()
		r := krakenRule(cmd)
		b := fullest(t, krakenReadName(cmd), r, append(want[:], make([]byte, 62)...), nil)
		noTextIn(t, krakenReadName(cmd), r, b, func(a []byte) string { return krakenMeaning(cmd, a) })
	}
	for _, id := range streamdeck.Reads {
		r := streamdeck.Rule(id)
		example := make([]byte, streamDeckLen)
		copy(example, deckAnswers()[id])
		b := fullest(t, streamdeck.ReadName(id), r, example, func(b []byte) { b[0] = id })
		noTextIn(t, streamdeck.ReadName(id), r, b, func(a []byte) string { return streamdeck.Meaning(id, a) })
	}
	seal := func(b []byte) { b[numberLen+razerCRCAt] = razerCRC(b[numberLen:]) }
	for _, dev := range razerExamples() {
		for _, read := range razerProducts[dev.Product].Reads {
			asked := append([]byte{0}, razerReport(read)...)
			example := bytes.Clone(asked)
			example[numberLen+razerStatusAt] = razerSuccess
			r := RazerRule(asked)
			b := fullest(t, razerReadName(read), r, example, seal)
			noTextIn(t, razerReadName(read), r, b, func(a []byte) string { return razerMeaning(read, a[numberLen:]) })
		}
	}
}

func TestEveryAllowedReadSaysWhatItsAnswerMeans(t *testing.T) {
	for id, fns := range allowlist {
		for _, fn := range fns {
			if reply, ok := hidppReplies[id][fn]; !ok || reply.known == 0 && reply.apart == "" && id != featDPI {
				t.Errorf("feature %04x function %d: nothing says which bytes are known", id, fn)
			}
		}
	}
	for _, cmd := range razerAllowlist {
		if _, ok := razerMeans[cmd]; !ok {
			t.Errorf("class %02x id %02x: nothing says which bytes are known", cmd.Class, cmd.ID)
		}
	}
	for _, cmd := range krakenAllowlist {
		if len(krakenKnown[cmd]) == 0 {
			t.Errorf("%s: nothing says which bytes are known", krakenReadName(cmd))
		}
	}
	for _, id := range streamDeckAllowlist {
		if streamdeck.Rule(id).Known == nil {
			t.Errorf("feature report %02x: nothing says which bytes are known", id)
		}
	}
}

func TestAMouseFullOfTextShowsNone(t *testing.T) {
	features := []uint16{featSet, featName, featBattery, featVoltage, featUnified, featControls, featDPI, featRate, featLED, featRGB, featOnboard}
	s := &session{count: 16}
	seal := func(b []byte) { sealed(b) }
	directory := fullest(t, "the directory", s.sectorRule(0), directoryOf(0, 1, 1, 0xff, 0, 2, 0, 0xff), seal)
	profile := fullest(t, "a profile", s.sectorRule(1), sealed(madeUpProfile("Zoe", 160)), seal)
	if answertest.Find(string(directory)) == "" || answertest.Find(string(profile)) == "" {
		t.Error("the memory has no text to find")
	}
	asked := map[uint16]map[byte]bool{}
	f := &hidpp.Fake{Answer: func(req []byte) [][]byte {
		r := answertest.Fill(hidpp.LongLen)
		copy(r, req[:4])
		fn, id := req[3]>>4, featRoot
		if req[2] > 0 {
			id = features[int(req[2])-1]
		}
		if asked[id] == nil {
			asked[id] = map[byte]bool{}
		}
		asked[id][fn] = true
		switch {
		case id == featRoot && fn == 0:
			for i, x := range features {
				if x == uint16(req[4])<<8|uint16(req[5]) {
					r[4] = byte(i + 1)
				}
			}
		case id == featRoot:
			r[4], r[5], r[6] = 4, 2, req[6]
		case id == featSet && fn == 0:
			r[4] = byte(len(features))
		case id == featSet:
			x := features[req[4]-1]
			r[4], r[5] = byte(x>>8), byte(x)
		case id == featOnboard && fn == 0:
			copy(r[4:], []byte{1, 4, 1, 5, 1, 6, 16, 0, 255})
		case id == featOnboard && fn == onboardRead:
			sector := profile
			if req[5] == 0 {
				sector = directory
			}
			copy(r[4:], sector[int(req[6])<<8|int(req[7]):])
		case id == featLED && fn == 0:
			copy(r[4:], []byte{2, 0, 3, 0, 0})
		case hidppReplies[id][fn].echo > 0:
			copy(r[4:], req[4:6])
		}
		return [][]byte{r}
	}}
	var raw bytes.Buffer
	res := Requests(&raw, logitechExamples()[0], Access{OpenHIDPP: func(uint16, uint16) (hidpp.Transport, error) { return f, nil }, Clock: fixedClock})
	text := raw.String() + strings.Join(res.Summary, "\n") + "\n" + res.Name
	answertest.Absent(t, "the report", text)
	for _, sector := range []string{"0000", "0001", "0002"} {
		if !strings.Contains(text, "  sector "+sector+": read whole, its CRC matches") {
			t.Errorf("sector %s wasn't read:\n%s", sector, text)
		}
	}
	for id, fns := range allowlist {
		for _, fn := range fns {
			if !asked[id][fn] {
				t.Errorf("feature %04x function %d wasn't asked", id, fn)
			}
		}
	}
}

func TestEveryReaderHasExamplesItTakes(t *testing.T) {
	a := Access{
		OpenHIDPP:   func(uint16, uint16) (hidpp.Transport, error) { return nil, device.ErrNoReports },
		OpenFeature: func(device.HIDCollection) (FeatureTransport, error) { return nil, device.ErrClosed },
		OpenReports: func(device.HIDCollection) (ReportTransport, error) { return nil, device.ErrClosed },
	}
	for i, r := range readers() {
		if len(r.examples()) == 0 {
			t.Errorf("reader %d has no example", i+1)
		}
		for _, dev := range r.examples() {
			for j, o := range readers() {
				if o.takes(dev, a) != (i == j) {
					t.Errorf("reader %d and the example %04x:%04x of reader %d", j+1, dev.Vendor, dev.Product, i+1)
				}
			}
		}
	}
}
