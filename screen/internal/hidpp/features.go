// SPDX-License-Identifier: GPL-2.0-or-later

package hidpp

import (
	"errors"
	"fmt"
)

// pingByte is sent with the protocol version request and comes back in its
// answer.
const pingByte = 0xaa

// Ping asks for the protocol version (root function 1). An answer means the
// device is there and speaks HID++ 2.0 or later.
func (d *Device) Ping() (major, minor byte, err error) {
	r, err := d.Request(0x00, 1, 0x00, 0x00, pingByte)
	if err != nil {
		return 0, 0, err
	}
	if r[2] != pingByte {
		return 0, 0, fmt.Errorf("hidpp: the ping came back as %02x", r[2])
	}
	return r[0], r[1], nil
}

// Feature returns the index of a feature by its id (root function 0). The
// answer, also that the feature is missing (ErrNoFeature), is kept for the
// life of d.
func (d *Device) Feature(id uint16) (index byte, err error) {
	if id == 0x0000 {
		return 0, nil // root is always at index 0
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	ix, ok := d.features[id]
	if !ok {
		r, err := d.request(0x00, 0, byte(id>>8), byte(id))
		if err != nil {
			return 0, err
		}
		ix = r[0]
		d.features[id] = ix
	}
	if ix == 0 {
		return 0, fmt.Errorf("%w: %04x", ErrNoFeature, id)
	}
	return ix, nil
}

// FeatureInfo is one entry of the device's feature list.
type FeatureInfo struct {
	Index byte
	ID    uint16
	Type  byte
}

// Features lists every feature of the device (feature set functions 0 and
// 1), index 1 first.
func (d *Device) Features() ([]FeatureInfo, error) {
	ix, err := d.Feature(FeatureSet)
	if err != nil {
		return nil, err
	}
	r, err := d.Request(ix, 0)
	if err != nil {
		return nil, err
	}
	n := r[0]
	out := make([]FeatureInfo, 0, n)
	for i := byte(1); i <= n && i != 0; i++ {
		r, err := d.Request(ix, 1, i)
		if err != nil {
			return out, err
		}
		out = append(out, FeatureInfo{Index: i, ID: uint16(r[0])<<8 | uint16(r[1]), Type: r[2]})
	}
	return out, nil
}

// Name returns the device's name (0005 functions 0 and 1).
func (d *Device) Name() (string, error) {
	ix, err := d.Feature(FeatureName)
	if err != nil {
		return "", err
	}
	r, err := d.Request(ix, 0)
	if err != nil {
		return "", err
	}
	n := int(r[0])
	var name []byte
	for len(name) < n {
		part, err := d.Request(ix, 1, byte(len(name)))
		if err != nil {
			return "", err
		}
		name = append(name, part...)
	}
	name = name[:n]
	if len(name) == 0 {
		return "", errors.New("hidpp: the device has an empty name")
	}
	return string(name), nil
}
