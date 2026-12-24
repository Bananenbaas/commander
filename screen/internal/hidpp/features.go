// SPDX-License-Identifier: GPL-2.0-or-later

package hidpp

import (
	"errors"
	"fmt"
)

const pingByte = 0xaa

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

func (d *Device) Feature(id uint16) (index byte, err error) {
	if id == 0x0000 {
		return 0, nil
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

type FeatureInfo struct {
	Index byte
	ID    uint16
	Type  byte
}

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
