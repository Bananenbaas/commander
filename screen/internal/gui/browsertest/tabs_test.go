// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"strings"
	"testing"
	"time"
)

func init() { comparedTests = append(comparedTests, TestKeysInARowOfTabs) }

func TestKeysInARowOfTabs(t *testing.T) {
	p := open(t, screen{})
	for _, at := range window {
		last := len(at.tabs) - 1
		if last < 1 {
			continue
		}
		p.run(at.page, func(t *testing.T) {
			p.visitTab(at.page, at.tabs[0])
			for _, step := range []struct {
				key string
				to  int
			}{{"ArrowRight", 1}, {"End", last}, {"ArrowRight", 0}, {"ArrowLeft", last}, {"ArrowLeft", last - 1}, {"Home", 0}} {
				p.press(step.key, 0)
				p.forward(time.Second)
				p.focus("after "+step.key, "tab:"+at.tabs[step.to])
				same(t, "the open tab after "+step.key, p.seen().Tab, at.tabs[step.to])
			}
			p.press("Tab", 0)
			if got := p.seen().Focus; got == "" || strings.HasPrefix(got, "tab:") {
				t.Errorf("Tab went to %q, want what is under the row", got)
			}
		})
	}
}
