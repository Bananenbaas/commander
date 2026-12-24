// SPDX-License-Identifier: GPL-2.0-or-later

package device

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const (
	streamInterface  = 1
	controlInterface = 2
)

const busUSB = 0x0003

type hidrawNode struct {
	Name      string
	Interface int
}

func findHidraw(classDir string, resolve func(string) (string, error)) ([]hidrawNode, error) {
	entries, err := os.ReadDir(classDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("device: %w", err)
	}
	var nodes []hidrawNode
	for _, e := range entries {
		dev, err := resolve(filepath.Join(classDir, e.Name(), "device"))
		if err != nil {
			continue
		}
		uevent, err := os.ReadFile(filepath.Join(dev, "uevent"))
		if err != nil {
			continue
		}
		bus, vendor, product, ok := parseHIDID(uevent)
		if !ok || bus != busUSB || vendor != VendorID || product != ProductID {
			continue
		}
		iface, err := usbInterface(dev)
		if err != nil {
			return nil, fmt.Errorf("device: %s: %w", e.Name(), err)
		}
		nodes = append(nodes, hidrawNode{Name: e.Name(), Interface: iface})
	}
	return nodes, nil
}

func pickNodes(nodes []hidrawNode) (stream, control string, err error) {
	for _, n := range nodes {
		var p *string
		switch n.Interface {
		case streamInterface:
			p = &stream
		case controlInterface:
			p = &control
		default:
			continue
		}
		if *p != "" {
			return "", "", ErrMultiple
		}
		*p = "/dev/" + n.Name
	}
	switch {
	case stream == "" && control == "":
		return "", "", ErrNotFound
	case stream == "":
		return "", "", fmt.Errorf("%w: no hidraw node for interface %d", ErrNotFound, streamInterface)
	case control == "":
		return "", "", fmt.Errorf("%w: no hidraw node for interface %d", ErrNotFound, controlInterface)
	}
	return stream, control, nil
}

func parseHIDID(uevent []byte) (bus, vendor, product uint32, ok bool) {
	for line := range bytes.Lines(uevent) {
		v, found := strings.CutPrefix(strings.TrimSpace(string(line)), "HID_ID=")
		if !found {
			continue
		}
		parts := strings.Split(v, ":")
		if len(parts) != 3 {
			return 0, 0, 0, false
		}
		var n [3]uint32
		for i, p := range parts {
			x, err := strconv.ParseUint(p, 16, 32)
			if err != nil {
				return 0, 0, 0, false
			}
			n[i] = uint32(x)
		}
		return n[0], n[1], n[2], true
	}
	return 0, 0, 0, false
}

func usbInterface(dir string) (int, error) {
	for d := dir; ; {
		if b, err := os.ReadFile(filepath.Join(d, "bInterfaceNumber")); err == nil {
			n, err := strconv.ParseUint(strings.TrimSpace(string(b)), 16, 8)
			if err != nil {
				return 0, fmt.Errorf("bad bInterfaceNumber %q in %s", bytes.TrimSpace(b), d)
			}
			return int(n), nil
		}
		if n, ok := interfaceFromName(filepath.Base(d)); ok {
			return n, nil
		}
		parent := filepath.Dir(d)
		if parent == d {
			return 0, fmt.Errorf("no USB interface above %s", dir)
		}
		d = parent
	}
}

var usbInterfaceName = regexp.MustCompile(`^\d+-\d+(?:\.\d+)*:\d+\.(\d+)$`)

func interfaceFromName(name string) (int, bool) {
	m := usbInterfaceName.FindStringSubmatch(name)
	if m == nil {
		return 0, false
	}
	n, err := strconv.Atoi(m[1])
	if err != nil || n > 255 {
		return 0, false
	}
	return n, true
}

const (
	hidiocSFeature = 0x06
	hidiocGFeature = 0x07
)

const maxIoctlLen = 1<<13 - 1

func hidioc(nr byte, n int) uint32 {
	return 0xC0000000 | uint32(n)<<16 | uint32('H')<<8 | uint32(nr)
}
