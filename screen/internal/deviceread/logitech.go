// SPDX-License-Identifier: GPL-2.0-or-later

package deviceread

import (
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/g703"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
)

// logitechVendor is Logitech's USB vendor id.
const logitechVendor = 0x046d

// Device indexes: a device on its cable answers as ff; a receiver has its
// devices at 1 to 6.
const (
	cableIndex     = 0xff
	firstPairIndex = 1
	lastPairIndex  = 6
)

// pingByte comes back in the answer to the protocol version request.
const pingByte = 0xaa

// Bounds on counts a device gives, so a strange answer cannot make the test
// send thousands of requests.
const (
	maxFeatures = 64
	maxControls = 32
	maxSensors  = 4
	maxZones    = 16
	maxEffects  = 16
	maxSectors  = 16
	maxSector   = 4096
)

// readHIDPP reads what answers on a transport: first as a device on its
// cable (index ff), else as a receiver, each of the indexes 1 to 6. It
// writes the request lines to raw and returns the summary lines and the
// name of each device that answered, "" for one that gave none.
func readHIDPP(raw io.Writer, t hidpp.Transport, wait time.Duration, clock func() time.Time) (sum, names []string) {
	try := func(ix byte) bool {
		fmt.Fprintf(raw, "device index %02x\n", ix)
		d := hidpp.New(t, ix)
		if wait > 0 {
			d.Wait = wait
		}
		s := newSession(d, raw, clock)
		r, err := s.ask(featRoot, 1, 0x00, 0x00, pingByte)
		if err != nil || r[2] != pingByte || r[0] < 2 {
			return false
		}
		s.note("device index %02x: HID++ %d.%d", ix, r[0], r[1])
		s.readAll()
		sum, names = append(sum, s.sum...), append(names, s.name)
		return true
	}
	if try(cableIndex) {
		return sum, names
	}
	for ix := byte(firstPairIndex); ix <= lastPairIndex; ix++ {
		try(ix)
	}
	return sum, names
}

// readAll reads every feature of the list the device has.
func (s *session) readAll() {
	s.readFeatureSet()
	for _, f := range []struct {
		id   uint16
		read func()
	}{
		{featName, s.readName},
		{featBattery, s.readBattery},
		{featVoltage, s.readVoltage},
		{featUnified, s.readUnified},
		{featControls, s.readControls},
		{featDPI, s.readDPI},
		{featRate, s.readRate},
		{featLED, s.readLED},
		{featRGB, s.readRGB},
		{featOnboard, s.readOnboard},
	} {
		if s.list != nil && !slices.Contains(s.order, f.id) {
			continue // not in the feature set: no need to ask root
		}
		if s.lookup(f.id) {
			f.read()
		}
	}
}

func (s *session) readFeatureSet() {
	if !s.lookup(featSet) {
		return
	}
	r, err := s.ask(featSet, 0)
	if err != nil {
		return
	}
	n := min(int(r[0]), maxFeatures)
	list := map[byte]uint16{}
	var order []uint16
	for i := 1; i <= n; i++ {
		r, err := s.ask(featSet, 1, byte(i))
		if err != nil {
			return // an incomplete list is not used
		}
		id := uint16(r[0])<<8 | uint16(r[1])
		list[byte(i)] = id
		order = append(order, id)
	}
	list[0] = featRoot
	s.list, s.order = list, order
	s.note("  features: %d", len(order))
	for i, id := range order {
		n := fmt.Sprintf("    %02x %04x", i+1, id)
		if name := featureName(id); name != "" {
			n += " " + name
		}
		s.note("%s", n)
	}
}

func (s *session) readName() {
	r, err := s.ask(featName, 0)
	if err != nil {
		return
	}
	n := int(r[0])
	var name []byte
	for len(name) < n {
		part, err := s.ask(featName, 1, byte(len(name)))
		if err != nil {
			break
		}
		name = append(name, part...)
	}
	name = name[:min(len(name), n)]
	if len(name) > 0 {
		s.name = printable(name)
		s.note("  name: %s", s.name)
	}
	if r, err := s.ask(featName, 2); err == nil {
		s.note("  type: %s", deviceKind(r[0]))
	}
}

func (s *session) readBattery() {
	if r, err := s.ask(featBattery, 0); err == nil {
		s.note("  battery (1000): %d%%, next level %d%%, %s", r[0], r[1], batteryStatus(r[2]))
	}
}

func (s *session) readVoltage() {
	r, err := s.ask(featVoltage, 0)
	if err != nil {
		return
	}
	mv := uint16(r[0])<<8 | uint16(r[1])
	level := "no level while charging"
	if !g703.Charging(r[2]) {
		level = "level not known for this voltage"
		if p, ok := g703.BatteryPercent(mv); ok {
			level = fmt.Sprintf("about %d%% (Solaar's table)", p)
		}
	}
	s.note("  battery (1001): %d mV, flags %02x, %s", mv, r[2], level)
}

func (s *session) readUnified() {
	r, err := s.ask(featUnified, 1)
	if err != nil {
		return
	}
	levels := map[byte]string{8: "full", 4: "good", 2: "low", 1: "critical"}
	level := levels[r[1]]
	if level == "" {
		level = fmt.Sprintf("level %02x", r[1])
	}
	s.note("  battery (1004): %d%%, %s, status %02x", r[0], level, r[2])
}

func (s *session) readControls() {
	r, err := s.ask(featControls, 0)
	if err != nil {
		return
	}
	n := min(int(r[0]), maxControls)
	s.note("  reprogrammable controls (1b04): %d", r[0])
	for i := range n {
		r, err := s.ask(featControls, 1, byte(i))
		if err != nil {
			return
		}
		s.note("    control %04x: task %04x, flags %04x, position %d, group %d, group mask %02x",
			uint16(r[0])<<8|uint16(r[1]), uint16(r[2])<<8|uint16(r[3]),
			uint16(r[8])<<8|uint16(r[4]), r[5], r[6], r[7])
	}
}

func (s *session) readDPI() {
	r, err := s.ask(featDPI, 0)
	if err != nil {
		return
	}
	n := min(int(r[0]), maxSensors)
	s.note("  DPI sensors (2201): %d", r[0])
	for sensor := range n {
		if r, err := s.ask(featDPI, 1, byte(sensor)); err == nil {
			var words []uint16
			for i := 1; i+1 < len(r); i += 2 {
				w := uint16(r[i])<<8 | uint16(r[i+1])
				if w == 0 {
					break
				}
				words = append(words, w)
			}
			c, err := g703.ParseDPIList(words)
			switch {
			case err != nil:
				s.note("    sensor %d: DPI list not understood", sensor)
			case c.Values != nil:
				s.note("    sensor %d: DPI %s", sensor, joinInts(c.Values))
			default:
				s.note("    sensor %d: DPI %d to %d in steps of %d", sensor, c.Min, c.Max, c.Step)
			}
		}
		if r, err := s.ask(featDPI, 2, byte(sensor)); err == nil {
			s.note("    sensor %d: DPI now %d, default %d", sensor,
				uint16(r[1])<<8|uint16(r[2]), uint16(r[3])<<8|uint16(r[4]))
		}
	}
}

func (s *session) readRate() {
	if r, err := s.ask(featRate, 0); err == nil {
		ms := g703.RatesMillis(r[0])
		hz := make([]uint16, len(ms))
		ints := make([]uint16, len(ms))
		for i, m := range ms {
			ints[i] = uint16(m)
			hz[i] = uint16(1000 / int(m))
		}
		s.note("  report rates (8060): %s ms (%s Hz)", joinInts(ints), joinInts(hz))
	}
	if r, err := s.ask(featRate, 1, 0x00); err == nil {
		s.note("  report rate now: %d ms", r[0])
	}
}

func (s *session) readLED() {
	r, err := s.ask(featLED, 0)
	if err != nil {
		return
	}
	n := min(int(r[0]), maxZones)
	s.note("  color LED effects (8070): %d zones", r[0])
	for z := range n {
		r, err := s.ask(featLED, 1, byte(z))
		if err != nil {
			return
		}
		s.note("    zone %d: location %04x, %d effects", r[0], uint16(r[1])<<8|uint16(r[2]), r[3])
	}
}

// readRGB reads the RGB effects info (8071 function 0) as libratbag asks
// it: the device (ff ff 00), each zone (zone ff 00), each effect of a zone
// (zone effect 00).
func (s *session) readRGB() {
	r, err := s.ask(featRGB, 0, 0xff, 0xff, 0x00)
	if err != nil {
		return
	}
	zones := min(int(r[2]), maxZones)
	s.note("  RGB effects (8071): %d zones", r[2])
	for z := range zones {
		r, err := s.ask(featRGB, 0, byte(z), 0xff, 0x00)
		if err != nil {
			continue
		}
		effects := min(int(r[4]), maxEffects)
		var ids []string
		for e := range effects {
			if r, err := s.ask(featRGB, 0, byte(z), byte(e), 0x00); err == nil {
				ids = append(ids, fmt.Sprintf("%04x", uint16(r[2])<<8|uint16(r[3])))
			}
		}
		line := fmt.Sprintf("    zone %d: location %04x, %d effects", z, uint16(r[2])<<8|uint16(r[3]), r[4])
		if len(ids) > 0 {
			line += ", effect ids read: " + strings.Join(ids, " ")
		}
		s.note("%s", line)
	}
}

func (s *session) readOnboard() {
	desc, err := s.ask(featOnboard, 0)
	if err == nil {
		size := int(desc[7])<<8 | int(desc[8])
		s.note("  onboard profiles (8100): memory model %d, profile format %d, macro format %d, %d profiles (%d out of the box), %d buttons, %d sectors of %d bytes",
			desc[0], desc[1], desc[2], desc[3], desc[4], desc[5], desc[6], size)
		if size >= readChunk && size <= maxSector {
			s.size = size
		}
	}
	if r, err := s.ask(featOnboard, 2); err == nil {
		mode := map[byte]string{hidpp.ModeOnboard: "the device's own memory", hidpp.ModeHost: "software in charge"}[r[0]]
		if mode == "" {
			mode = "not known"
		}
		s.note("  onboard mode: %02x, %s", r[0], mode)
	}
	if r, err := s.ask(featOnboard, 4); err == nil {
		s.note("  current profile: sector %04x", uint16(r[0])<<8|uint16(r[1]))
	}
	if s.size == 0 {
		return
	}
	dir, ok := s.readSector(0x0000)
	if !ok {
		return
	}
	var entries []string
	for o := 0; o+4 <= len(dir)-2 && len(entries) < maxSectors; o += 4 {
		if dir[o] == 0xff && dir[o+1] == 0xff {
			break
		}
		sector := uint16(dir[o])<<8 | uint16(dir[o+1])
		state := "not enabled"
		if dir[o+2] != 0 {
			state = "enabled"
		}
		entries = append(entries, fmt.Sprintf("%04x %s", sector, state))
		if sector != 0x0000 && sector != 0xffff {
			s.allow[sector] = true
		}
	}
	s.note("  directory: %s", strings.Join(entries, ", "))
	listed := make([]uint16, 0, len(s.allow))
	for sector := range s.allow {
		listed = append(listed, sector)
	}
	slices.Sort(listed)
	for _, sector := range listed {
		s.readSector(sector)
	}
}

// readSector reads a sector whole, 16 bytes at a time; the last read
// starts at the size minus 16. The first error ends it.
func (s *session) readSector(sector uint16) ([]byte, bool) {
	data := make([]byte, s.size)
	for off := 0; off < s.size; off += readChunk {
		off = min(off, s.size-readChunk)
		r, err := s.ask(featOnboard, onboardRead, byte(sector>>8), byte(sector), byte(off>>8), byte(off))
		if err != nil {
			s.note("  sector %04x: not read whole", sector)
			return nil, false
		}
		copy(data[off:], r[:readChunk])
	}
	stored := uint16(data[s.size-2])<<8 | uint16(data[s.size-1])
	crc := "does not match"
	if g703.CRC(data[:s.size-2]) == stored {
		crc = "matches"
	}
	s.note("  sector %04x: read whole, its CRC %s", sector, crc)
	return data, true
}

// printable keeps the printable ASCII of a name the device gave.
func printable(b []byte) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r > 0x7e {
			return -1
		}
		return r
	}, string(b))
}

func joinInts(v []uint16) string {
	s := make([]string, len(v))
	for i, x := range v {
		s[i] = fmt.Sprint(x)
	}
	return strings.Join(s, ", ")
}

// deviceKind names the answer of 0005 function 2 as Solaar does
// (DEVICE_KIND in lib/logitech_receiver/hidpp20_constants.py).
func deviceKind(b byte) string {
	kinds := []string{"keyboard", "remote control", "numpad", "mouse", "touchpad", "trackball", "presenter", "receiver"}
	if int(b) < len(kinds) {
		return kinds[b]
	}
	return fmt.Sprintf("kind %02x", b)
}

// batteryStatus names byte 2 of 1000 function 0 as libratbag does (enum
// hidpp20_battery_status in src/hidpp20.h).
func batteryStatus(b byte) string {
	st := []string{"discharging", "recharging", "charging in final state", "charge complete",
		"recharging below optimal speed", "invalid battery type", "thermal error", "other charging error"}
	if int(b) < len(st) {
		return st[b]
	}
	return fmt.Sprintf("status %02x", b)
}

// featureName names a feature id as Solaar does (SupportedFeature in
// lib/logitech_receiver/hidpp20_constants.py); "" for one not in this
// table.
func featureName(id uint16) string {
	return featureNames[id]
}

var featureNames = map[uint16]string{
	0x0000: "ROOT", 0x0001: "FEATURE_SET", 0x0002: "FEATURE_INFO", 0x0003: "DEVICE_FW_VERSION",
	0x0004: "DEVICE_UNIT_ID", 0x0005: "DEVICE_NAME", 0x0006: "DEVICE_GROUPS", 0x0007: "DEVICE_FRIENDLY_NAME",
	0x0008: "KEEP_ALIVE", 0x0020: "CONFIG_CHANGE", 0x0021: "CRYPTO_ID", 0x0080: "WIRELESS_SIGNAL_STRENGTH",
	0x00c0: "DFUCONTROL_LEGACY", 0x00c1: "DFUCONTROL_UNSIGNED", 0x00c2: "DFUCONTROL_SIGNED",
	0x00c3: "DFUCONTROL", 0x00d0: "DFU",
	0x1000: "BATTERY_STATUS", 0x1001: "BATTERY_VOLTAGE", 0x1004: "UNIFIED_BATTERY", 0x1010: "CHARGING_CONTROL",
	0x1300: "LED_CONTROL", 0x1802: "DEVICE_RESET", 0x1805: "OOBSTATE", 0x1806: "CONFIG_DEVICE_PROPS",
	0x1814: "CHANGE_HOST", 0x1815: "HOSTS_INFO", 0x1981: "BACKLIGHT", 0x1982: "BACKLIGHT2",
	0x1983: "BACKLIGHT3", 0x1990: "ILLUMINATION", 0x1b00: "REPROG_CONTROLS", 0x1b04: "REPROG_CONTROLS_V4",
	0x1b05: "FULL_KEY_CUSTOMIZATION", 0x1b10: "CONTROL_LIST", 0x1bc0: "REPORT_HID_USAGE",
	0x1c00: "PERSISTENT_REMAPPABLE_ACTION", 0x1d4b: "WIRELESS_DEVICE_STATUS", 0x1df0: "REMAINING_PAIRING",
	0x1e00: "ENABLE_HIDDEN_FEATURES", 0x1f1f: "FIRMWARE_PROPERTIES", 0x1f20: "ADC_MEASUREMENT",
	0x2001: "LEFT_RIGHT_SWAP", 0x2100: "VERTICAL_SCROLLING", 0x2110: "SMART_SHIFT", 0x2111: "SMART_SHIFT_ENHANCED",
	0x2120: "HI_RES_SCROLLING", 0x2121: "HIRES_WHEEL", 0x2130: "LOWRES_WHEEL", 0x2150: "THUMB_WHEEL",
	0x2200: "MOUSE_POINTER", 0x2201: "ADJUSTABLE_DPI", 0x2202: "EXTENDED_ADJUSTABLE_DPI",
	0x2205: "POINTER_SPEED", 0x2230: "ANGLE_SNAPPING", 0x2240: "SURFACE_TUNING", 0x2250: "XY_STATS",
	0x2251: "WHEEL_STATS", 0x2400: "HYBRID_TRACKING",
	0x40a0: "FN_INVERSION", 0x40a2: "NEW_FN_INVERSION", 0x4100: "ENCRYPTION", 0x4220: "LOCK_KEY_STATE",
	0x4520: "KEYBOARD_LAYOUT", 0x4521: "KEYBOARD_DISABLE_KEYS", 0x4530: "DUALPLATFORM", 0x4531: "MULTIPLATFORM",
	0x8010: "GKEY", 0x8020: "MKEYS", 0x8030: "MR", 0x8040: "BRIGHTNESS_CONTROL", 0x8051: "LOGI_MODIFIERS",
	0x8060: "REPORT_RATE", 0x8061: "EXTENDED_ADJUSTABLE_REPORT_RATE", 0x8070: "COLOR_LED_EFFECTS",
	0x8071: "RGB_EFFECTS", 0x8080: "PER_KEY_LIGHTING", 0x8081: "PER_KEY_LIGHTING_V2", 0x8090: "MODE_STATUS",
	0x8100: "ONBOARD_PROFILES", 0x8101: "PROFILE_MANAGEMENT", 0x8110: "MOUSE_BUTTON_SPY",
	0x8111: "LATENCY_MONITORING", 0x8300: "SIDETONE", 0x8310: "EQUALIZER", 0x8320: "HEADSET_OUT",
}
