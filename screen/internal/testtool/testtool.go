// SPDX-License-Identifier: GPL-2.0-or-later

// Package testtool holds what the test programs for testers (the device
// test, cmd/devicetest, and the write test, cmd/writetest) share around
// their report: the page for a new issue, keeping device paths out of the
// report, and on Windows opening the browser and the folder with the
// report. No device code.
package testtool

import (
	"net/url"
	"regexp"
	"strings"
)

// IssuePage is where a new issue is opened.
const IssuePage = "https://github.com/Bananenbaas/commander/issues/new"

// IssueAddress is the new-issue page with this title and body.
func IssueAddress(title, body string) string {
	v := url.Values{}
	v.Set("title", title)
	v.Set("body", body)
	// Encode writes a space as "+"; %20 is read as a space everywhere. A
	// "+" of the text itself is %2B by then.
	return IssuePage + "?" + strings.ReplaceAll(v.Encode(), "+", "%20")
}

// devicePath matches a Windows device path or instance id, which can carry
// a serial number. None should reach a report; Scrub makes sure.
var devicePath = regexp.MustCompile(`(?i)(\\\\[?.]\\\S*|\b(hid|usb|bth|bthle|bthledevice|swd)[\\#]\S*)`)

// Scrub replaces anything that looks like a device path or instance id.
func Scrub(s string) string {
	return devicePath.ReplaceAllString(s, "(device path left out)")
}
