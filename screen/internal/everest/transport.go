// SPDX-License-Identifier: GPL-2.0-or-later

package everest

import (
	"bytes"
	"errors"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

var (
	ErrNotFound = errors.New("everest: keyboard not connected")
	ErrTimeout  = device.ErrTimeout
)

var keyboardLayout = &device.Layout{
	Name: "Everest Max", Vendor: Vendor, Product: Product,
	Parts:  []device.Part{{Name: "lighting", UsagePage: 0xff00, Usage: 1, InputLen: 65, OutputLen: 65, FeatureLens: []int{65}}},
	Absent: ErrNotFound, Multiple: errors.New("everest: more than one keyboard connected"),
}

func Find(list []device.HIDCollection) (device.HIDCollection, error) {
	var found []device.HIDCollection
	for _, c := range list {
		if c.Vendor == Vendor && c.Product == Product {
			found = append(found, c)
		}
	}
	idx, err := keyboardLayout.Find(found)
	if err != nil {
		return device.HIDCollection{}, err
	}
	c := found[idx[0]]
	if c.Interface != 3 {
		return device.HIDCollection{}, keyboardLayout.Refuse("the lighting collection is on another interface", found)
	}
	for _, cap := range c.Caps {
		if cap.ReportID != 0 {
			return device.HIDCollection{}, keyboardLayout.Refuse("the lighting collection uses numbered reports", found)
		}
	}
	return c, nil
}

type Transport interface {
	Write([]byte) error
	Read(time.Duration) ([]byte, error)
	Close() error
}

type port struct {
	io     Transport
	answer []byte
}

func (p *port) write(r []byte) error {
	var report [reportLen + 1]byte
	if len(r) != reportLen {
		return errors.New("everest: wrong length")
	}
	copy(report[1:], r)
	answer := p.answer
	p.answer = nil
	if !Allowed(report[1:]) && !dockAllowed(report[1:], answer) {
		return errors.New("everest: refused report")
	}
	return p.io.Write(report[:])
}

func (p *port) read(wait time.Duration) ([]byte, error) {
	b, err := p.io.Read(wait)
	if err != nil || len(b) != reportLen+1 || b[0] != 0 {
		return nil, err
	}
	if bytes.Equal(b[1:5], stateCommand()[:4]) {
		p.answer = bytes.Clone(b[1:])
	}
	return b[1:], nil
}
