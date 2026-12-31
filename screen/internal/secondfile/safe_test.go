// SPDX-License-Identifier: GPL-2.0-or-later

package secondfile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestADownloadThatIsReplacedIsNotPutInPlace(t *testing.T) {
	b := newBench(t)
	b.o.Client = afterIt{b.client, func() {
		for _, path := range b.downloads() {
			os.WriteFile(path, []byte("evil"), 0o644)
		}
	}}
	if got := b.Fetch(t.Context()); got != Failed {
		t.Errorf("Fetch = %q", got)
	}
	if data, err := os.ReadFile(b.at(ownName)); err == nil {
		t.Errorf("the file in place holds %q", data)
	}
	noted(t)
}

func TestAFileOfSomeoneElseUnderANotedNameStays(t *testing.T) {
	b := newBench(t)
	b.write(t, ownName, ownData)
	b.Keep()
	b.write(t, ownName, "mine")
	b.startNext().Tidy()
	b.holds(t, map[string]string{ownName: "mine"})
	noted(t)
}

func TestAWrongFileInTheWayIsKeptAlsoWhenItsNameWasNoted(t *testing.T) {
	b := newBench(t)
	b.write(t, ownName, ownData)
	b.Keep()
	b.write(t, ownName, "mine")
	if got := b.Fetch(t.Context()); got != Fetched {
		t.Errorf("Fetch = %q\n%s", got, b.log)
	}
	aside, _ := filepath.Glob(b.at(ownName + ".old*"))
	if len(aside) != 1 {
		t.Fatalf("set aside as %q", aside)
	}
	if data, _ := os.ReadFile(aside[0]); string(data) != "mine" {
		t.Errorf("%s holds %q", aside[0], data)
	}
}
