// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !windows

package hidpp

func Open() (*Device, error) {
	return nil, ErrUnsupported
}

func OpenTransport(vendor, product uint16) (Transport, error) {
	return nil, ErrUnsupported
}
