// SPDX-License-Identifier: GPL-2.0-or-later

package pcinfo

import (
	"fmt"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	pdhDouble      = 0x00000200
	pdhMoreData    = 0x800007d2
	pdhNoData      = 0x800007d5
	pdhInvalidData = 0xc0000bc6
	interfaceUp    = 1
	hardware       = 0x01
	filter         = 0x02
)

var (
	kernel32       = windows.NewLazySystemDLL("kernel32.dll")
	getLocalTime   = kernel32.NewProc("GetLocalTime")
	getSystemTimes = kernel32.NewProc("GetSystemTimes")
	globalMemory   = kernel32.NewProc("GlobalMemoryStatusEx")
	pdh            = windows.NewLazySystemDLL("pdh.dll")
	pdhOpenQuery   = pdh.NewProc("PdhOpenQueryW")
	pdhAddCounter  = pdh.NewProc("PdhAddEnglishCounterW")
	pdhCollect     = pdh.NewProc("PdhCollectQueryData")
	pdhGetArray    = pdh.NewProc("PdhGetFormattedCounterArrayW")
	pdhCloseQuery  = pdh.NewProc("PdhCloseQuery")
)

type memoryStatus struct {
	length, load                                                                     uint32
	total, free, totalPage, freePage, totalVirtual, freeVirtual, freeExtendedVirtual uint64
}

type counterItem struct {
	name   *uint16
	status uint32
	value  float64
}

type counter struct {
	path           string
	query, counter uintptr
	twice          bool
	buf            []counterItem
}

type windowsSource struct{ disks, engines counter }

func newSource() source {
	return &windowsSource{counter{path: `\PhysicalDisk(_Total)\% Idle Time`}, counter{path: `\GPU Engine(*)\Utilization Percentage`}}
}

func LocalTime() time.Time {
	var s windows.Systemtime
	getLocalTime.Call(uintptr(unsafe.Pointer(&s)))
	return time.Date(int(s.Year), time.Month(s.Month), int(s.Day), int(s.Hour), int(s.Minute), int(s.Second), int(s.Milliseconds)*int(time.Millisecond), time.UTC)
}

func (*windowsSource) processor() (idle, total uint64, err error) {
	var i, k, u windows.Filetime
	if ok, _, err := getSystemTimes.Call(uintptr(unsafe.Pointer(&i)), uintptr(unsafe.Pointer(&k)), uintptr(unsafe.Pointer(&u))); ok == 0 {
		return 0, 0, fmt.Errorf("GetSystemTimes: %w", err)
	}
	ticks := func(f windows.Filetime) uint64 { return uint64(f.HighDateTime)<<32 | uint64(f.LowDateTime) }
	return ticks(i), ticks(k) + ticks(u), nil
}

func (*windowsSource) memory() (float64, error) {
	m := memoryStatus{}
	m.length = uint32(unsafe.Sizeof(m))
	if ok, _, err := globalMemory.Call(uintptr(unsafe.Pointer(&m))); ok == 0 {
		return 0, fmt.Errorf("GlobalMemoryStatusEx: %w", err)
	}
	return float64(m.load), nil
}

func (*windowsSource) network() ([]link, error) {
	var table *windows.MibIfTable2
	if err := windows.GetIfTable2Ex(windows.MibIfTableRaw, &table); err != nil {
		return nil, fmt.Errorf("GetIfTable2Ex: %w", err)
	}
	defer windows.FreeMibTable(unsafe.Pointer(table))
	var out []link
	for _, row := range unsafe.Slice(&table.Table[0], table.NumEntries) {
		if row.InterfaceAndOperStatusFlags&(hardware|filter) == hardware && row.OperStatus == interfaceUp {
			out = append(out, link{row.InterfaceLuid, row.InOctets + row.OutOctets, max(row.ReceiveLinkSpeed, row.TransmitLinkSpeed)})
		}
	}
	return out, nil
}

func (s *windowsSource) disk() (float64, bool, error) {
	values, ok, err := s.disks.read()
	return values["_Total"], ok && len(values) == 1, err
}

func (s *windowsSource) gpu() (map[string]float64, bool, error) { return s.engines.read() }

func (s *windowsSource) close() {
	s.disks.close()
	s.engines.close()
}

func pdhError(call string, code uintptr) error {
	return fmt.Errorf("%s: %#x", call, uint32(code))
}

func (c *counter) open() error {
	if err := pdh.Load(); err != nil {
		return err
	}
	if code, _, _ := pdhOpenQuery.Call(0, 0, uintptr(unsafe.Pointer(&c.query))); code != 0 {
		c.query = 0
		return pdhError("PdhOpenQuery", code)
	}
	path, err := windows.UTF16PtrFromString(c.path)
	if err != nil {
		return err
	}
	if code, _, _ := pdhAddCounter.Call(c.query, uintptr(unsafe.Pointer(path)), 0, uintptr(unsafe.Pointer(&c.counter))); code != 0 {
		c.close()
		return pdhError("PdhAddEnglishCounter "+c.path, code)
	}
	return nil
}

func (c *counter) read() (map[string]float64, bool, error) {
	if c.query == 0 {
		if err := c.open(); err != nil {
			return nil, false, err
		}
	}
	if code, _, _ := pdhCollect.Call(c.query); uint32(code) == pdhNoData {
		return nil, false, nil
	} else if code != 0 {
		return nil, false, pdhError("PdhCollectQueryData", code)
	}
	if !c.twice {
		c.twice = true
		return nil, false, nil
	}
	for range 3 {
		size, count := uint32(len(c.buf))*uint32(unsafe.Sizeof(counterItem{})), uint32(0)
		var first unsafe.Pointer
		if len(c.buf) > 0 {
			first = unsafe.Pointer(&c.buf[0])
		}
		code, _, _ := pdhGetArray.Call(c.counter, pdhDouble, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&count)), uintptr(first))
		switch uint32(code) {
		case 0:
			out := make(map[string]float64, count)
			for _, item := range c.buf[:count] {
				if item.status <= 1 {
					out[windows.UTF16PtrToString(item.name)] += item.value
				}
			}
			return out, true, nil
		case pdhMoreData:
			c.buf = make([]counterItem, int(size)/int(unsafe.Sizeof(counterItem{}))+64)
		case pdhInvalidData, pdhNoData:
			return nil, false, nil
		default:
			return nil, false, pdhError("PdhGetFormattedCounterArray", code)
		}
	}
	return nil, false, nil
}

func (c *counter) close() {
	if c.query != 0 {
		pdhCloseQuery.Call(c.query)
		c.query, c.twice = 0, false
	}
}
