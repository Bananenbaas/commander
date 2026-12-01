// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !windows

package hidpp

// Open opens the mouse on its cable or receiver. On this system the mouse
// is not supported: it gives ErrUnsupported.
func Open() (*Device, error) {
	return nil, ErrUnsupported
}

// OpenTransport opens the HID++ collections of a device. On this system it
// gives ErrUnsupported.
func OpenTransport(vendor, product uint16) (Transport, error) {
	return nil, ErrUnsupported
}
