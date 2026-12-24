// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"flag"
	"fmt"
	"regexp"
	"runtime"
	"sync"
)

type known struct {
	where, kind, what, why string
}

var knownFaults = []known{
	{
		where: "question: factory reset .*",
		kind:  "sticks out",
		what:  "div.row.bacts > button.btn.danger in dialog.work.gdialog > div.row.bacts",
		why:   "the button repeats the device's name on one line, and a long name is wider than the question",
	},
}

var knownBehavior = []struct{ at, why string }{
	{"window opens on the G703", "nothing asks for the mouse when its page is the first one, so only its heading shows until the window gets the focus or the page is opened from another one"},
	{"settings not read", "a read that fails while older settings are there says nothing, and the older ones stay"},
	{"KB7 save asked again fails", "plainText takes only names of letters off an error, so the call's own name saveToKB7 shows"},
}

var foundAgain sync.Map

func isKnown(where string, f fault) bool {
	for i, k := range knownFaults {
		if k.kind == f.Kind && k.what == f.What && regexp.MustCompile("^(?:"+k.where+")$").MatchString(where) {
			foundAgain.Store(i, true)
			return true
		}
	}
	return false
}

func repaired() []string {
	if runtime.GOOS != "windows" || flag.Lookup("test.run").Value.String() != "" || flag.Lookup("test.skip").Value.String() != "" {
		return nil
	}
	var out []string
	for i, k := range knownFaults {
		if _, ok := foundAgain.Load(i); !ok {
			out = append(out, fmt.Sprintf("take a repaired fault off the list of known faults: %s, %s %s", k.where, k.kind, k.what))
		}
	}
	return out
}
