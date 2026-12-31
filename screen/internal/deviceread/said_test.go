// SPDX-License-Identifier: GPL-2.0-or-later

package deviceread

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
)

func TestWhatARazerDeviceSaysIsNotSilence(t *testing.T) {
	p := razerProducts[0x025c]
	for status, want := range map[byte]struct {
		said     string
		answered bool
	}{
		razerFailure:      {"the device says: failed", true},
		razerTimeout:      {"the device says: timed out", false},
		razerNotSupported: {"not supported", true},
		0x00:              {"no answer", false},
	} {
		f := &fakeRazer{answer: func(req []byte) []byte {
			a := bytes.Clone(req)
			a[razerStatusAt] = status
			return a
		}}
		sum, answered := readRazer(&bytes.Buffer{}, f, p, Access{Sleep: f.sleep, Clock: fixedClock})
		if answered != want.answered {
			t.Errorf("status %02x: answered %v", status, answered)
		}
		if len(sum) != len(p.Reads) || !strings.HasSuffix(sum[0], ": "+want.said) {
			t.Errorf("status %02x: %q, want %q", status, sum, want.said)
		}
	}
}

func TestNoHeadingWithoutRequests(t *testing.T) {
	for err, unopened := range map[error]bool{device.ErrNoReports: false, errors.New("in use"): true} {
		var raw bytes.Buffer
		res := Requests(&raw, Group(testCollections())[0], Access{OpenHIDPP: func(uint16, uint16) (hidpp.Transport, error) { return nil, err }})
		if strings.Contains(raw.String(), "HID++ requests") || res.Asked || res.Unopened != unopened {
			t.Errorf("%v: %q, %+v", err, raw.String(), res)
		}
	}
}

func TestADeviceThatIsInUseWasNotOpened(t *testing.T) {
	busy := errors.New("in use")
	a := Access{
		OpenFeature: func(device.HIDCollection) (FeatureTransport, error) { return nil, busy },
		OpenReports: func(device.HIDCollection) (ReportTransport, error) { return nil, busy },
	}
	kraken := krakenCollections(0x3012, []byte{0x10, 0x30, 0x74}, []byte{0x11, 0x31, 0x75})
	for _, cs := range [][]device.HIDCollection{kraken, razerMouseCollections(), deckCollections(3, 5)} {
		if res := Requests(&bytes.Buffer{}, Group(cs)[0], a); !res.Unopened {
			t.Errorf("%04x:%04x: %+v", cs[0].Vendor, cs[0].Product, res)
		}
	}
}
