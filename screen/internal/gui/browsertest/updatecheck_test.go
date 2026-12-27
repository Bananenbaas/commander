// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import "testing"

func init() { comparedTests = append(comparedTests, TestUpdateCheckThatFails) }

func TestUpdateCheckThatFails(t *testing.T) {
	const later = "Could not check for updates. Try again later."
	fails := func(why string) object { return object{"error": why} }
	each(t, map[string]struct {
		call, why, says string
		do              func(*page)
	}{
		"without internet":       {"checkUpdate", "checkUpdate: Check your internet connection and try again.", "Could not check for updates. Check your internet connection and try again.", clicking(keyed("checkUpdate"))},
		"for another reason":     {"checkUpdate", "checkUpdate: Try again later.", later, clicking(keyed("checkUpdate"))},
		"while another one runs": {"checkUpdate", "checkUpdate: An update check or install is already running.", "Could not check for updates. An update check or install is already running.", clicking(keyed("checkUpdate"))},
		"without Commander":      {"checkUpdate", "context canceled", later, clicking(keyed("checkUpdate"))},
		"when the page opens":    {"update", "bridge: connection closed", later, func(p *page) { p.visitTab("updates", "") }},
	}, func(t *testing.T, c struct {
		call, why, says string
		do              func(*page)
	}) {
		p := open(t, screen{})
		if c.call == "checkUpdate" {
			p.visitTab("updates", "")
		}
		p.next(c.call, fails(c.why))
		c.do(p)
		same(t, "the errors", p.seen().Errors, []string{c.says})
	})
}
