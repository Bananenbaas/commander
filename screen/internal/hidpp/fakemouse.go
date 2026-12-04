// SPDX-License-Identifier: GPL-2.0-or-later

package hidpp

import (
	"bytes"
	"slices"
	"sync"
)

// HID++ 2.0 error codes the fake mouse gives.
const (
	codeInvalidArgument = 2
	codeInvalidFeature  = 6
	codeInvalidFunction = 7
)

// codeUnknownDevice is the receiver's HID++ 1.0 error for a device index
// nothing is paired at, as our G703's receiver gave it for indexes 2 to 6.
const codeUnknownDevice = 8

// Request is one request a FakeMouse received, decoded.
type Request struct {
	Feature  uint16 // the feature's id; 0000 for root
	Function byte
	Params   [16]byte
}

// FakeMouse answers as the G703 measured on 2026-11-30 and 2026-12-01
// does. Each Device it gives has a transport of its own, as each opening of
// the real mouse does; the mouse behind them is the same.
//
// Set the fields before the first request, or while no request runs.
type FakeMouse struct {
	// Off: the receiver answers for a device that is not there, with a
	// HID++ 1.0 error with OffCode.
	Off     bool
	OffCode byte
	// Silent: nothing answers.
	Silent bool

	Major, Minor byte     // 4, 2
	Name         string   // "G703 LIGHTSPEED Wireless Gaming Mouse w/ HERO"
	Features     []uint16 // by index, index 1 first: the 28 measured
	Description  [16]byte // 01 04 01 05 01 06 10 00 ff 0a 04 00 ...
	Mode         byte     // 01
	Current      uint16   // 0001
	Sectors      map[uint16][]byte
	// Zones holds the effect ids of each zone of the RGB effects (8071),
	// by position: 0000, 0001, 0003 and 000a for both zones, as measured.
	Zones [][]uint16
	// LampControl and LampPower are what functions 5 and 8 of the RGB
	// effects read: 00 (the mouse in control) and 01 (active), as our G703
	// read on 2026-12-04 after both were set. While the Logitech LampArray
	// Service ran it read 02 and 03.
	LampControl byte
	LampPower   byte
	// Canned holds the 16 answer bytes of other features, by id and function.
	Canned map[uint16]map[byte][]byte
	// Noise is put in front of every answer: other software's traffic.
	Noise [][]byte
	// Fail gives the request with this number (from 0) a HID++ 2.0 error
	// with the code.
	Fail map[int]byte
	// Stored, when set, decides what the memory holds after a write. nil:
	// the data written.
	Stored func(sector uint16, data []byte) []byte

	mu         sync.Mutex
	requests   []Request
	modesSet   []byte
	transports []*Fake
	pending    *pendingWrite
}

// pendingWrite is a write between its start and its end call.
type pendingWrite struct {
	sector         uint16
	offset, length int
	data           []byte
}

// measuredFeatures are the features our G703 listed, index 1 first.
var measuredFeatures = []uint16{
	0x0001, 0x0003, 0x0005, 0x1d4b, 0x0020, 0x1001, 0x8071, 0x8100,
	0x8110, 0x8060, 0x2201, 0x00c2, 0x1802, 0x1803, 0x1805, 0x1806,
	0x1811, 0x1830, 0x1890, 0x1891, 0x18a1, 0x1801, 0x18b1, 0x1df3,
	0x1e00, 0x1eb0, 0x1863, 0x1e22,
}

// measuredEffects are the effect ids each zone of our G703 listed on
// 2026-12-01 (rgb 2026-12-01 in docs/G703.md).
var measuredEffects = []uint16{0x0000, 0x0001, 0x0003, 0x000a}

// measuredAnswers are the answers our G703 gave on 2026-12-01
// (g703 measure, g703-measure-2026-12-01-1.txt), the 16 parameter bytes, by
// feature and function: the battery voltage (10 5b, flags 00), the sensor
// count, the DPI list of sensor 0 (00 00 64 e0 32 64) and the report rate
// flags (8b).
func measuredAnswers() map[uint16]map[byte][]byte {
	p := func(b ...byte) []byte {
		out := make([]byte, chunk)
		copy(out, b)
		return out
	}
	return map[uint16]map[byte][]byte{
		FeatureBatteryVoltage: {batteryVoltage: p(0x10, 0x5b, 0x00)},
		FeatureAdjustableDPI: {
			dpiSensorCount: p(0x01),
			dpiList:        p(0x00, 0x00, 0x64, 0xe0, 0x32, 0x64),
		},
		FeatureReportRate: {rateList: p(0x8b)},
	}
}

// NewFakeMouse returns a fake with the measured values and no sectors.
// Canned holds the answers measured on 2026-12-01 for the battery, the DPI
// list and the report rates.
func NewFakeMouse() *FakeMouse {
	return &FakeMouse{
		// What the receiver answers for a mouse that is switched off is not
		// measured yet. 9 is the HID++ 1.0 resource error, which Solaar
		// takes as a device that is not reachable.
		OffCode:     0x09,
		Major:       4,
		Minor:       2,
		Name:        "G703 LIGHTSPEED Wireless Gaming Mouse w/ HERO",
		Features:    slices.Clone(measuredFeatures),
		Description: [16]byte{0x01, 0x04, 0x01, 0x05, 0x01, 0x06, 0x10, 0x00, 0xff, 0x0a, 0x04},
		Mode:        ModeOnboard,
		Current:     0x0001,
		Sectors:     map[uint16][]byte{},
		Zones:       [][]uint16{slices.Clone(measuredEffects), slices.Clone(measuredEffects)},
		LampControl: LampControlMouse,
		LampPower:   LampPowerActive,
		Canned:      measuredAnswers(),
	}
}

// Transport returns a new connection to the mouse.
func (m *FakeMouse) Transport() *Fake {
	f := &Fake{Answer: m.answer}
	m.mu.Lock()
	m.transports = append(m.transports, f)
	m.mu.Unlock()
	return f
}

// Transports returns every connection made, in order.
func (m *FakeMouse) Transports() []*Fake {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.transports)
}

// Device returns the mouse at index 1 on a new connection.
func (m *FakeMouse) Device() *Device {
	return New(m.Transport(), MouseIndex)
}

// Requests returns every request received, in order.
func (m *FakeMouse) Requests() []Request {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.requests)
}

// ModesSet returns the onboard modes the mouse took (function 1 of the
// onboard profiles), in order. A request that failed or got no answer is
// not among them.
func (m *FakeMouse) ModesSet() []byte {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.modesSet)
}

// Writes returns the requests that change what the mouse keeps or which
// profile it uses: functions 3, 6, 7 and 8 of the onboard profiles. The
// mode changes of function 1 are in ModesSet.
func (m *FakeMouse) Writes() []Request {
	var out []Request
	for _, r := range m.Requests() {
		if r.Feature == FeatureOnboardProfiles {
			switch r.Function {
			case onboardSelect, onboardWriteStart, onboardWriteData, onboardWriteEnd:
				out = append(out, r)
			}
		}
	}
	return out
}

// answer is the mouse and its receiver answering one report.
func (m *FakeMouse) answer(req []byte) [][]byte {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(req) != LongLen || req[0] != ReportLong {
		return nil // the real receiver would not take it either
	}
	device, index, fn := req[1], req[2], req[3]
	var params [16]byte
	copy(params[:], req[4:])
	n := len(m.requests)
	id, known := m.featureID(index)
	m.requests = append(m.requests, Request{Feature: id, Function: fn >> 4, Params: params})

	if m.Silent {
		return nil
	}
	out := make([][]byte, 0, len(m.Noise)+1)
	for _, r := range m.Noise {
		out = append(out, bytes.Clone(r))
	}
	legacy := func(code byte) [][]byte {
		return append(out, []byte{ReportShort, device, 0x8f, index, fn, code, 0x00})
	}
	fail := func(code byte) [][]byte {
		r := make([]byte, LongLen)
		r[0], r[1], r[2], r[3], r[4], r[5] = ReportLong, device, 0xff, index, fn, code
		return append(out, r)
	}
	if device != MouseIndex {
		return legacy(codeUnknownDevice)
	}
	if m.Off {
		return legacy(m.OffCode)
	}
	if code, ok := m.Fail[n]; ok {
		return fail(code)
	}
	if !known {
		return fail(codeInvalidFeature)
	}
	answer, code := m.handle(id, fn>>4, params)
	if code != 0 {
		return fail(code)
	}
	r := make([]byte, LongLen)
	r[0], r[1], r[2], r[3] = ReportLong, device, index, fn
	copy(r[4:], answer)
	return append(out, r)
}

// featureID returns the id of the feature at index.
func (m *FakeMouse) featureID(index byte) (uint16, bool) {
	if index == 0 {
		return 0x0000, true
	}
	if int(index) > len(m.Features) {
		return 0, false
	}
	return m.Features[index-1], true
}

// handle answers a request to a feature the mouse has: the answer's
// parameters, or a HID++ 2.0 error code.
func (m *FakeMouse) handle(id uint16, fn byte, p [16]byte) ([]byte, byte) {
	switch id {
	case 0x0000:
		switch fn {
		case 0:
			want := uint16(p[0])<<8 | uint16(p[1])
			for i, f := range m.Features {
				if f == want {
					return []byte{byte(i + 1)}, 0
				}
			}
			return []byte{0}, 0
		case 1:
			return []byte{m.Major, m.Minor, p[2]}, 0
		}
	case FeatureSet:
		switch fn {
		case 0:
			return []byte{byte(len(m.Features))}, 0
		case 1:
			i := int(p[0])
			if i < 1 || i > len(m.Features) {
				return nil, codeInvalidArgument
			}
			f := m.Features[i-1]
			return []byte{byte(f >> 8), byte(f)}, 0
		}
	case FeatureName:
		switch fn {
		case 0:
			return []byte{byte(len(m.Name))}, 0
		case 1:
			off := int(p[0])
			if off > len(m.Name) {
				return nil, codeInvalidArgument
			}
			return []byte(m.Name[off:min(off+chunk, len(m.Name))]), 0
		}
	case FeatureOnboardProfiles:
		return m.onboard(fn, p)
	case FeatureRGBEffects:
		return m.rgb(fn, p)
	}
	if a, ok := m.Canned[id][fn]; ok {
		return a, 0
	}
	return nil, codeInvalidFunction
}

// onboard answers the onboard profiles feature. Function 1 sets Mode to
// 01 or 02 and is recorded for ModesSet; another value is refused.
func (m *FakeMouse) onboard(fn byte, p [16]byte) ([]byte, byte) {
	sector := uint16(p[0])<<8 | uint16(p[1])
	switch fn {
	case onboardDescription:
		return m.Description[:], 0
	case onboardSetMode:
		if p[0] != ModeOnboard && p[0] != ModeHost {
			return nil, codeInvalidArgument
		}
		m.Mode = p[0]
		m.modesSet = append(m.modesSet, p[0])
		return nil, 0
	case onboardMode:
		return []byte{m.Mode}, 0
	case onboardCurrent:
		return []byte{byte(m.Current >> 8), byte(m.Current)}, 0
	case onboardSelect:
		m.Current = sector
		return nil, 0
	case onboardRead:
		off := int(p[2])<<8 | int(p[3])
		s, ok := m.Sectors[sector]
		if !ok || off+chunk > len(s) {
			return nil, codeInvalidArgument
		}
		return s[off : off+chunk], 0
	case onboardWriteStart:
		m.pending = &pendingWrite{
			sector: sector,
			offset: int(p[2])<<8 | int(p[3]),
			length: int(p[4])<<8 | int(p[5]),
		}
		return nil, 0
	case onboardWriteData:
		if m.pending == nil {
			return nil, codeInvalidArgument
		}
		m.pending.data = append(m.pending.data, p[:]...)
		return nil, 0
	case onboardWriteEnd:
		w := m.pending
		m.pending = nil
		if w == nil || len(w.data) < w.length {
			return nil, codeInvalidArgument
		}
		data := w.data[:w.length]
		if m.Stored != nil {
			data = m.Stored(w.sector, bytes.Clone(data))
		}
		s := bytes.Clone(m.Sectors[w.sector])
		if need := w.offset + len(data); len(s) < need {
			s = append(s, make([]byte, need-len(s))...)
		}
		copy(s[w.offset:], data)
		m.Sectors[w.sector] = s
		return nil, 0
	}
	return nil, codeInvalidFunction
}

// rgb answers the RGB effects feature: function 0 for the device, a zone
// and an effect as our G703 answered on 2026-12-01, and function 1, which
// lights a zone and answers nothing. The bytes after an effect's id are
// the measured ones for effects 2 and 3, zeros for the others. Functions 5
// and 8 read and set LampControl and LampPower.
func (m *FakeMouse) rgb(fn byte, p [16]byte) ([]byte, byte) {
	zone, what := p[0], p[1]
	switch fn {
	case rgbInfo:
		if zone == rgbAll {
			return []byte{0xff, 0x00, byte(len(m.Zones)), 0x00, 0x0b, 0x00, 0x04}, 0
		}
		if int(zone) >= len(m.Zones) {
			return nil, codeInvalidArgument
		}
		effects := m.Zones[zone]
		if what == rgbAll {
			location := uint16(zone) + 1
			return []byte{zone, 0x00, byte(location >> 8), byte(location), byte(len(effects))}, 0
		}
		if int(what) >= len(effects) {
			return nil, codeInvalidArgument
		}
		id := effects[what]
		out := []byte{zone, what, byte(id >> 8), byte(id)}
		switch id {
		case 0x0003:
			out = append(out, 0xc0, 0x05, 0x03, 0xe0)
		case 0x000a:
			out = append(out, 0xc0, 0x01, 0x1e, 0x0b)
		}
		return out, 0
	case rgbZoneEffect:
		if int(zone) >= len(m.Zones) || int(what) >= len(m.Zones[zone]) {
			return nil, codeInvalidArgument
		}
		return nil, 0
	case rgbControl:
		// The get answers 00, who is in control, 06, as measured. A set
		// is kept; what the mouse answers to it is not interpreted.
		switch p[0] {
		case rgbGet:
			return []byte{0x00, m.LampControl, rgbControlEnd}, 0
		case rgbSet:
			m.LampControl = p[1]
			return nil, 0
		}
		return nil, codeInvalidArgument
	case rgbPower:
		switch p[0] {
		case rgbGet:
			return []byte{0x00, m.LampPower}, 0
		case rgbSet:
			m.LampPower = p[1]
			return nil, 0
		}
		return nil, codeInvalidArgument
	}
	return nil, codeInvalidFunction
}
