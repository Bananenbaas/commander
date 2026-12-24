// SPDX-License-Identifier: GPL-2.0-or-later

package gigabyte

import (
	"errors"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

const (
	Vendor    uint16 = 0x048d
	Product   uint16 = 0x8297
	UsagePage uint16 = 0xff89
	Usage     uint16 = 0x00cc

	ReportID  byte = 0xcc
	PacketLen      = 64
)

var (
	ErrNotFound         = errors.New("gigabyte: lighting controller not found")
	ErrMoreThanOne      = errors.New("gigabyte: more than one lighting controller found")
	ErrUnexpectedAnswer = errors.New("gigabyte: unexpected information answer")
	ErrNotIdentified    = errors.New("gigabyte: the controller hasn't been identified yet")
	ErrNoZone           = errors.New("gigabyte: no zone given")
	ErrRefused          = errors.New("gigabyte: refused, not sent")
)

var Layout = &device.Layout{
	Name: "motherboard", Vendor: Vendor, Product: Product,
	Parts: []device.Part{
		{Name: "lighting (0xff89)", UsagePage: UsagePage, Usage: Usage, InputLen: device.AnyLen, OutputLen: device.AnyLen, FeatureLens: []int{PacketLen}, ReportID: ReportID},
	},
	Absent:   ErrNotFound,
	Multiple: ErrMoreThanOne,
}

type Device interface {
	SetFeature(report []byte) error
	GetFeature(report []byte) error
	Close() error
}

type Color struct {
	R, G, B byte
}

func Find(cs []device.HIDCollection) (device.HIDCollection, error) {
	var found []device.HIDCollection
	for _, c := range cs {
		if c.Vendor == Vendor && c.Product == Product {
			found = append(found, c)
		}
	}
	idx, err := Layout.Find(found)
	if err != nil {
		return device.HIDCollection{}, err
	}
	return found[idx[0]], nil
}
