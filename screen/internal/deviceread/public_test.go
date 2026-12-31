// SPDX-License-Identifier: GPL-2.0-or-later

package deviceread

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/answer/answertest"
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/g703"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
)

func directoryOf(entries ...byte) []byte {
	b := bytes.Repeat([]byte{0xff}, 255)
	copy(b, entries)
	return sealed(b)
}

func sealed(sector []byte) []byte {
	crc := g703.CRC(sector[:253])
	sector[253], sector[254] = byte(crc>>8), byte(crc)
	return sector
}

func memoryReads(m *hidpp.FakeMouse) (sectors []uint16) {
	for _, r := range m.Requests() {
		if r.Feature == featOnboard && r.Function == onboardRead {
			if s := uint16(r.Params[0])<<8 | uint16(r.Params[1]); len(sectors) == 0 || sectors[len(sectors)-1] != s {
				sectors = append(sectors, s)
			}
		}
	}
	return sectors
}

func readMouse(m *hidpp.FakeMouse, change func(req []byte, out [][]byte) [][]byte) string {
	f := m.Transport()
	if inner := f.Answer; change != nil {
		f.Answer = func(req []byte) [][]byte { return change(req, inner(req)) }
	}
	var raw bytes.Buffer
	sum, _ := readHIDPP(&raw, f, Access{Clock: fixedClock})
	return raw.String() + strings.Join(sum, "\n") + "\n"
}

func TestAMemoryTheTestDoesNotKnowIsNotRead(t *testing.T) {
	for name, change := range map[string]func(*hidpp.FakeMouse){
		"another format": func(m *hidpp.FakeMouse) { m.Description[1] = 5 },
		"another memory": func(m *hidpp.FakeMouse) { m.Description[0] = 2 },
		"another length": func(m *hidpp.FakeMouse) { m.Description[8] = 0xf0 },
	} {
		m := hidpp.NewFakeMouse()
		change(m)
		m.Sectors[0] = answertest.Fill(255)
		text := readMouse(m, nil)
		answertest.Absent(t, name, text)
		if got := memoryReads(m); len(got) != 0 {
			t.Errorf("%s: read sectors %04x", name, got)
		}
		if !strings.Contains(text, textMemoryLeftOut+"\n") {
			t.Errorf("%s: the report doesn't say it", name)
		}
	}
}

func TestADirectoryThatIsNoListOfProfilesIsNotFollowed(t *testing.T) {
	wrong := directoryOf(0x00, 0x01, 0x01, 0xff)
	wrong[254]++
	for name, directory := range map[string][]byte{
		"a wrong checksum":  wrong,
		"text":              sealed(answertest.Fill(255)),
		"a sector too high": directoryOf(0x41, 0x42, 0x01, 0xff),
		"a strange state":   directoryOf(0x00, 0x01, 0x43, 0xff),
	} {
		m := hidpp.NewFakeMouse()
		m.Sectors[0] = directory
		text := readMouse(m, nil)
		answertest.Absent(t, name, text)
		if got := memoryReads(m); len(got) != 1 || got[0] != 0 {
			t.Errorf("%s: read sectors %04x, want only the directory", name, got)
		}
		if strings.Contains(text, "41 42") || strings.Contains(text, "4142") || strings.Contains(text, "  directory:") {
			t.Errorf("%s: the directory is in the report:\n%s", name, text)
		}
	}
}

func TestALateAnswerWithTheNameOfAProfileShowsNothing(t *testing.T) {
	m := hidpp.NewFakeMouse()
	m.Sectors[0] = directoryOf(0x00, 0x01, 0x01, 0xff)
	profile := madeUpProfile("", 160)
	copy(profile[160:], answertest.Fill(48))
	m.Sectors[1] = sealed(profile)
	text := readMouse(m, func(req []byte, out [][]byte) [][]byte {
		if req[2] == 8 && req[3]>>4 == onboardRead && req[5] == 1 && req[7] == 0 {
			copy(out[0][4:], profile[160:176])
		}
		return out
	})
	answertest.Absent(t, "the report", text)
}

func TestAShortAnswerOfTheMemoryIsNoAnswer(t *testing.T) {
	m := hidpp.NewFakeMouse()
	m.Sectors[0] = directoryOf(0x00, 0x01, 0x01, 0xff)
	text := readMouse(m, func(req []byte, out [][]byte) [][]byte {
		if req[2] == 8 && req[3]>>4 == onboardRead {
			out[0] = append([]byte{hidpp.ReportShort}, out[0][1:7]...)
		}
		return out
	})
	if !strings.Contains(text, "  sector 0000: not read whole\n") || strings.Contains(text, "  directory:") {
		t.Errorf("a short answer counts:\n%s", text)
	}
}

func razerText(t *testing.T, change func(answer []byte)) (string, *fakeRazer) {
	f := &fakeRazer{answer: func(req []byte) []byte {
		a := bytes.Clone(req)
		a[razerStatusAt] = razerSuccess
		copy(a[razerArgsAt+2:], answertest.Fill(70))
		a[razerCRCAt] = razerCRC(a)
		change(a)
		return a
	}}
	out, text, _ := runRazer(t, razerMouseCollections(), f)
	return out + text, f
}

func TestARazerAnswerThatIsNotOursShowsNothing(t *testing.T) {
	seal := func(a []byte) { a[razerCRCAt] = razerCRC(a) }
	for name, change := range map[string]func([]byte){
		"another transaction": func(a []byte) { a[razerTxAt]++ },
		"another protocol":    func(a []byte) { a[4] = 2; seal(a) },
		"a wrong checksum":    func(a []byte) { a[razerCRCAt]++ },
		"another command":     func(a []byte) { a[razerIDAt] = 0x82; seal(a) },
		"another size":        func(a []byte) { a[razerSizeAt] = 0; seal(a) },
		"failed":              func(a []byte) { a[razerStatusAt] = razerFailure },
		"busy":                func(a []byte) { a[razerStatusAt] = razerBusy },
		"not supported":       func(a []byte) { a[razerStatusAt] = razerNotSupported },
	} {
		text, _ := razerText(t, change)
		answertest.Absent(t, name, text)
		if strings.Contains(text, " answer 0") || strings.Contains(text, " of 255") {
			t.Errorf("%s: an answer counts:\n%s", name, text)
		}
	}
	text, _ := razerText(t, func(a []byte) {
		if a[razerClassAt] == 0x0f {
			a[razerArgsAt+1] = 0x07
			a[razerCRCAt] = razerCRC(a)
		}
	})
	if strings.Contains(text, "brightness of LED 04, logo (0f 84): 83") {
		t.Error("the brightness of another LED counts")
	}
	answertest.Absent(t, "another LED", text)
}

func TestAStreamDeckAnswerUnderAnotherNumberShowsNothing(t *testing.T) {
	serial := append([]byte{0x06, 0x0c}, answertest.Fill(30)...)
	f := &fakeDeck{answers: map[byte][]byte{}}
	for _, id := range designStreamDeck {
		f.answers[id] = serial
	}
	out, text, _ := runDeck(t, deckCollections(allDeckIDs...), f)
	answertest.Absent(t, "the report", out+text)
	f = &fakeDeck{answers: map[byte][]byte{5: deckAnswers()[5][:10], 8: deckAnswers()[8][:4], 10: {10, 4}}}
	if _, text, _ = runDeck(t, deckCollections(allDeckIDs...), f); strings.Contains(text, "  firmware (05): 1.") || strings.Contains(text, "rows") || strings.Contains(text, " s\n") {
		t.Errorf("a short answer counts:\n%s", text)
	}
}

func TestAReportThatIsPassedOverShowsNothing(t *testing.T) {
	f := &fakeKraken{answer: func(req []byte) [][]byte {
		return append([][]byte{answertest.Fill(64), {0x53, 0x45}}, krakenAnswers(req)...)
	}}
	_, text, _ := runKraken(t, []device.HIDCollection(krakenCollections(0x3012, krakenOutIDs, krakenInIDs)), f)
	answertest.Absent(t, "the report", text)
	if strings.Contains(text, "53 45") {
		t.Error("the first bytes of another report are shown")
	}
}

func TestTheChipNumberOfAKrakenStaysOut(t *testing.T) {
	f := &fakeKraken{answer: func(req []byte) [][]byte {
		a := krakenAnswers(req)[0]
		copy(a[2:14], bytes.Repeat([]byte{0xc7}, 12))
		return [][]byte{a}
	}}
	_, text, _ := runKraken(t, krakenCollections(0x3012, krakenOutIDs, krakenInIDs), f)
	if strings.Contains(text, "c7") || strings.Contains(text, "199") {
		t.Errorf("bytes 2 to 13 are the chip number:\n%s", text)
	}
}
