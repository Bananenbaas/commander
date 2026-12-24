// SPDX-License-Identifier: GPL-2.0-or-later

package testtool

import (
	"net/url"
	"regexp"
	"strings"
)

const IssuePage = "https://github.com/Bananenbaas/commander/issues/new"

func IssueAddress(title, body string) string {
	v := url.Values{}
	v.Set("title", title)
	v.Set("body", body)
	return IssuePage + "?" + strings.ReplaceAll(v.Encode(), "+", "%20")
}

var devicePath = regexp.MustCompile(`(?i)(\\\\[?.]\\\S*|\b(hid|usb|bth|bthle|bthledevice|swd)[\\#]\S*)`)

func Scrub(s string) string {
	return devicePath.ReplaceAllString(s, "(device path left out)")
}
