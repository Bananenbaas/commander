// SPDX-License-Identifier: GPL-2.0-or-later

package gigabyte

import (
	"errors"
	"slices"
	"strings"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

const (
	Vendor    uint16 = 0x048d
	Product   uint16 = 0x8297
	UsagePage uint16 = 0xff89
	Usage     uint16 = 0x00cc

	ReportID  byte = 0xcc
	PacketLen      = 64

	BoardName = "X570 AORUS MASTER"
)

var (
	ErrOtherBoard       = errors.New("gigabyte: not an " + BoardName)
	ErrNotFound         = errors.New("gigabyte: lighting controller not found")
	ErrMoreThanOne      = errors.New("gigabyte: more than one lighting controller found")
	ErrOtherReports     = errors.New("gigabyte: the controller doesn't list the expected 64-byte feature report")
	ErrUnexpectedAnswer = errors.New("gigabyte: unexpected information answer")
	ErrNotIdentified    = errors.New("gigabyte: the controller hasn't been identified yet")
	ErrNoZone           = errors.New("gigabyte: no zone given")
	ErrRefused          = errors.New("gigabyte: refused, not sent")
)

type Device interface {
	SetFeature(report []byte) error
	GetFeature(report []byte) error
	Close() error
}

type Color struct {
	R, G, B byte
}

type Zone struct {
	Name  string
	index byte
	strip bool
}

func Zones() []Zone {
	return []Zone{
		{Name: "D_LED1/D_LED2", index: 5, strip: true},
		{Name: "I/O Cover", index: 6, strip: true},
		{Name: "PCI-E Accent", index: 3},
		{Name: "LED_C1/LED_C2", index: 4},
	}
}

func CheckBoard(name string) error {
	if strings.TrimSpace(name) != BoardName {
		return ErrOtherBoard
	}
	return nil
}

func Find(cs []device.HIDCollection) (device.HIDCollection, error) {
	var found []device.HIDCollection
	for _, c := range cs {
		if c.Vendor == Vendor && c.Product == Product && c.UsagePage == UsagePage && c.Usage == Usage {
			found = append(found, c)
		}
	}
	switch {
	case len(found) == 0:
		return device.HIDCollection{}, ErrNotFound
	case len(found) > 1:
		return device.HIDCollection{}, ErrMoreThanOne
	case found[0].FeatureLen != PacketLen || !slices.Contains(found[0].ReportIDs(device.FeatureReport), ReportID):
		return device.HIDCollection{}, ErrOtherReports
	}
	return found[0], nil
}
