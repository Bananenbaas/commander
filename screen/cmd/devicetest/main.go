// SPDX-License-Identifier: GPL-2.0-or-later

// Command devicetest is the device test, released as
// commander-devicetest.exe: it lists the connected HID devices, reads the
// ones the tester picks one after the other into one report saved next to
// the program, and offers to open the page for a new issue and the folder
// with the report, so the tester drags the file onto the page. It writes
// nothing to any device. The test itself is in internal/devicetest. A
// Logitech device gets only the HID++ reads of its list (allow.go there), a
// Razer keyboard or mouse that OpenRazer lists only the reads of its list
// (razer.go, razer_products.go), a Stream Deck XL only the get feature
// reports of streamdeck.go, a Kraken with a screen only the three requests
// of kraken.go; any other device only what Windows keeps about its HID
// collections.
// Design: docs/design/device-test.md.
package main

// version is stamped in by the release build (-X main.version=<tag>).
var version = "dev"
