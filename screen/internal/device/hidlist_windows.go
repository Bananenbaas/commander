// SPDX-License-Identifier: GPL-2.0-or-later

package device

import (
	"fmt"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	procHidPGetButtonCaps = modHID.NewProc("HidP_GetButtonCaps")
	procHidPGetValueCaps  = modHID.NewProc("HidP_GetValueCaps")
)

// Device property keys (devpkey.h).
var (
	keyBusReportedDesc = windows.DEVPROPKEY{
		FmtID: windows.DEVPROPGUID{Data1: 0x540b947e, Data2: 0x8b40, Data3: 0x45bc, Data4: [8]byte{0xa8, 0xa2, 0x6a, 0x0b, 0x89, 0x4c, 0xbd, 0xa2}},
		PID:   4,
	}
	keyDeviceDesc = windows.DEVPROPKEY{
		FmtID: windows.DEVPROPGUID{Data1: 0xa45c254e, Data2: 0xdf1c, Data3: 0x4efd, Data4: [8]byte{0x80, 0x20, 0x67, 0xd1, 0x46, 0xa8, 0x50, 0xe0}},
		PID:   2,
	}
	keyParent = windows.DEVPROPKEY{
		FmtID: windows.DEVPROPGUID{Data1: 0x4340a6c5, Data2: 0x93fa, Data3: 0x4706, Data4: [8]byte{0x97, 0x2c, 0x7b, 0x64, 0x80, 0x08, 0xa5, 0xa7}},
		PID:   8,
	}
)

// ListHID lists every HID collection that is present, with what Windows
// keeps about it: the attributes, the capabilities from the preparsed data
// and the product name recorded when the device was plugged in. Each
// collection is opened without read or write access; no report is read or
// written, and neither the serial number nor any other string is asked of
// the device.
func ListHID() ([]HIDCollection, error) {
	paths, err := listPaths()
	if err != nil {
		return nil, err
	}
	nodes := pnpNodes()
	var out []HIDCollection
	for _, p := range paths {
		c, ok := describeAny(p)
		if !ok {
			continue
		}
		c.Path = p
		c.Interface, c.Number = pathPlace(p)
		c.Name = nodes.name(instanceID(p))
		c.Device = nodes.device(instanceID(p))
		out = append(out, c)
	}
	return out, nil
}

// find reports a function Windows does not have; without it LazyProc.Call
// would panic.
func find(procs ...*windows.LazyProc) error {
	for _, p := range procs {
		if err := p.Find(); err != nil {
			return fmt.Errorf("device: %w", err)
		}
	}
	return nil
}

func listPaths() ([]string, error) {
	if err := find(
		procHidDGetHidGuid, procHidDGetAttributes, procHidDGetPreparsedData, procHidDFreePreparsedData,
		procHidPGetCaps, procHidPGetButtonCaps, procHidPGetValueCaps,
		procSetupDiGetClassDevsW, procSetupDiEnumDeviceInterfaces, procSetupDiGetDeviceInterfaceDetailW, procSetupDiDestroyDeviceInfoList,
	); err != nil {
		return nil, err
	}
	paths, err := hidPaths()
	if err != nil {
		return nil, fmt.Errorf("device: list HID devices: %w", err)
	}
	return paths, nil
}

func (l *Layout) List() ([]HIDCollection, error) {
	paths, err := listPaths()
	if err != nil {
		return nil, err
	}
	var out []HIDCollection
	for _, p := range paths {
		if !matchesID(p, l.Vendor, l.Product) {
			continue
		}
		c, ok := describeAny(p)
		if !ok {
			c = HIDCollection{Vendor: l.Vendor, Product: l.Product, Unread: true}
		}
		c.Path = p
		c.Interface, c.Number = pathPlace(p)
		out = append(out, c)
	}
	return out, nil
}

func (l *Layout) look() ([]HIDCollection, []int, error) {
	cs, err := l.List()
	if err != nil {
		return nil, nil, err
	}
	idx, err := l.Find(cs)
	return cs, idx, err
}

// pnpNodes reads the bus reported description, the description and the
// parent of every present device from Windows' device list. Nil when the
// list cannot be read.
func pnpNodes() pnpTree {
	set, err := windows.SetupDiGetClassDevsEx(nil, "", 0, windows.DIGCF_PRESENT|windows.DIGCF_ALLCLASSES, 0, "")
	if err != nil {
		return nil
	}
	defer set.Close()
	prop := func(data *windows.DevInfoData, key *windows.DEVPROPKEY) string {
		v, err := windows.SetupDiGetDeviceProperty(set, data, key)
		if err != nil {
			return ""
		}
		s, _ := v.(string)
		return s
	}
	tree := pnpTree{}
	for i := 0; ; i++ {
		data, err := windows.SetupDiEnumDeviceInfo(set, i)
		if err != nil {
			// ERROR_NO_MORE_ITEMS ends the list; any other error ends it
			// too, with the names found so far.
			return tree
		}
		id, err := windows.SetupDiGetDeviceInstanceId(set, data)
		if err != nil {
			continue
		}
		tree[strings.ToUpper(id)] = pnpNode{
			bus:    prop(data, &keyBusReportedDesc),
			desc:   prop(data, &keyDeviceDesc),
			parent: strings.ToUpper(prop(data, &keyParent)),
		}
	}
}

// describeAny describes the collection at path, of any device. It opens the
// path without read or write access, which is enough for HidD_GetAttributes,
// HidD_GetPreparsedData and the HidP calls on the preparsed data.
func describeAny(path string) (HIDCollection, bool) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return HIDCollection{}, false
	}
	h, err := windows.CreateFile(p, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OVERLAPPED, 0)
	if err != nil {
		return HIDCollection{}, false
	}
	defer windows.CloseHandle(h)

	attrs := hiddAttributes{size: uint32(unsafe.Sizeof(hiddAttributes{}))}
	r, _, _ := procHidDGetAttributes.Call(uintptr(h), uintptr(unsafe.Pointer(&attrs)))
	if byte(r) == 0 {
		return HIDCollection{}, false
	}
	var pp uintptr
	r, _, _ = procHidDGetPreparsedData.Call(uintptr(h), uintptr(unsafe.Pointer(&pp)))
	if byte(r) == 0 {
		return HIDCollection{}, false
	}
	defer procHidDFreePreparsedData.Call(pp)
	var caps hidpCaps
	r, _, _ = procHidPGetCaps.Call(pp, uintptr(unsafe.Pointer(&caps)))
	if uint32(r) != hidpStatusSuccess {
		return HIDCollection{}, false
	}
	c := HIDCollection{
		Vendor:     attrs.vendorID,
		Product:    attrs.productID,
		Release:    attrs.version,
		UsagePage:  caps.usagePage,
		Usage:      caps.usage,
		InputLen:   int(caps.inputLen),
		OutputLen:  int(caps.outputLen),
		FeatureLen: int(caps.featureLen),
	}
	// The button and value capability counts per report kind, in the order
	// of HIDP_CAPS after NumberLinkCollectionNodes.
	counts := [3][2]uint16{
		InputReport:   {caps.counts[1], caps.counts[2]},
		OutputReport:  {caps.counts[4], caps.counts[5]},
		FeatureReport: {caps.counts[7], caps.counts[8]},
	}
	for kind, n := range counts {
		c.Caps = append(c.Caps, readCaps(procHidPGetButtonCaps, ReportKind(kind), true, n[0], pp)...)
		c.Caps = append(c.Caps, readCaps(procHidPGetValueCaps, ReportKind(kind), false, n[1], pp)...)
	}
	return c, true
}

// readCaps reads n button or value capabilities of one report kind from the
// preparsed data.
func readCaps(proc *windows.LazyProc, kind ReportKind, button bool, n uint16, pp uintptr) []HIDCap {
	if n == 0 {
		return nil
	}
	buf := make([]byte, int(n)*capSize)
	length := n
	r, _, _ := proc.Call(uintptr(kind), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&length)), pp)
	if uint32(r) != hidpStatusSuccess {
		return nil
	}
	out := make([]HIDCap, 0, length)
	for i := range int(min(length, n)) {
		out = append(out, parseCap(kind, button, buf[i*capSize:(i+1)*capSize]))
	}
	return out
}
