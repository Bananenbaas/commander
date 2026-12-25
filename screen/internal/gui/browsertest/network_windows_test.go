// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"encoding/binary"
	"fmt"
	"net"
	"net/netip"
	"os"
	"slices"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	tcpOwnerAll = 5
	udpOwner    = 1
)

var (
	iphlpapi = windows.NewLazySystemDLL("iphlpapi.dll")
	tcpTable = iphlpapi.NewProc("GetExtendedTcpTable")
	udpTable = iphlpapi.NewProc("GetExtendedUdpTable")
)

var socketTables = []struct {
	name                           string
	proc                           *windows.LazyProc
	family, class                  uintptr
	row, local, remote, owner, len int
}{
	{"tcp", tcpTable, windows.AF_INET, tcpOwnerAll, 24, 4, 12, 20, 4},
	{"tcp", tcpTable, windows.AF_INET6, tcpOwnerAll, 56, 0, 24, 52, 16},
	{"udp", udpTable, windows.AF_INET, udpOwner, 12, 0, -1, 8, 4},
	{"udp", udpTable, windows.AF_INET6, udpOwner, 28, 0, -1, 24, 16},
}

func (p *process) sockets() ([]socket, error) {
	pids, err := p.members()
	if err != nil {
		return nil, err
	}
	return socketsOf(pids)
}

func socketsOf(pids []int) ([]socket, error) {
	var out []socket
	for _, table := range socketTables {
		size := uint32(1 << 16)
		var data []byte
		for {
			data = make([]byte, size)
			code, _, _ := table.proc.Call(uintptr(unsafe.Pointer(&data[0])), uintptr(unsafe.Pointer(&size)), 0, table.family, table.class, 0)
			if code == 0 {
				break
			}
			if windows.Errno(code) != windows.ERROR_INSUFFICIENT_BUFFER {
				return nil, fmt.Errorf("listing the %s sockets: %w", table.name, windows.Errno(code))
			}
			size += 1 << 12
		}
		rows := data[4:]
		for range binary.LittleEndian.Uint32(data) {
			row := rows[:table.row]
			rows = rows[table.row:]
			if !slices.Contains(pids, int(binary.LittleEndian.Uint32(row[table.owner:]))) {
				continue
			}
			end := func(at int) netip.AddrPort {
				if at < 0 {
					return netip.AddrPort{}
				}
				addr, _ := netip.AddrFromSlice(row[at : at+table.len])
				port := at + table.len
				if table.len == 16 {
					port += 4
				}
				return netip.AddrPortFrom(addr.Unmap(), binary.BigEndian.Uint16(row[port:]))
			}
			out = append(out, socket{table.name, end(table.local), end(table.remote)})
		}
	}
	return out, nil
}

func TestSocketsAreSeen(t *testing.T) {
	for _, at := range []string{"127.0.0.1:0", "[::1]:0"} {
		listener, err := net.Listen("tcp", at)
		if err != nil {
			t.Fatal(err)
		}
		defer listener.Close()
		tcp, err := net.Dial("tcp", listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		defer tcp.Close()
		udp, err := net.ListenPacket("udp", at)
		if err != nil {
			t.Fatal(err)
		}
		defer udp.Close()
		list, err := socketsOf([]int{os.Getpid()})
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []socket{
			{"tcp", netip.MustParseAddrPort(tcp.LocalAddr().String()), netip.MustParseAddrPort(tcp.RemoteAddr().String())},
			{kind: "udp", local: netip.MustParseAddrPort(udp.LocalAddr().String())},
		} {
			if !slices.Contains(list, want) {
				t.Errorf("%v is not in %v", want, list)
			}
		}
	}
}
