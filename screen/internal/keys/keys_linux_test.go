// SPDX-License-Identifier: GPL-2.0-or-later

//go:build linux

package keys

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
)

func fakeNode(t *testing.T, root, name, vendor, product, keyCaps string) {
	t.Helper()
	dev := filepath.Join(root, name, "device")
	for file, content := range map[string]string{
		"id/vendor":        vendor,
		"id/product":       product,
		"capabilities/key": keyCaps,
	} {
		p := filepath.Join(dev, file)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestFindEventNodes(t *testing.T) {
	root := t.TempDir()
	fakeNode(t, root, "event3", "10f5", "5038", "ffff 0")
	fakeNode(t, root, "event4", "10f5", "5038", "0")
	fakeNode(t, root, "event5", "046d", "c31c", "ffff 0")
	fakeNode(t, root, "event12", "10F5", "5038", "1 2")
	fakeNode(t, root, "mouse0", "10f5", "5038", "ffff 0")
	got, err := findEventNodes(root, "/dev/input")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"/dev/input/event12", "/dev/input/event3"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestFindEventNodesNone(t *testing.T) {
	if _, err := findEventNodes(t.TempDir(), "/dev/input"); err == nil {
		t.Error("no nodes must be an error")
	}
}

func TestReadNodeDropsRepeats(t *testing.T) {
	out := make(chan Event, 8)
	readNode(bytes.NewReader(slices.Concat(event(1, 17, 1), event(1, 17, 2), event(1, 17, 2), event(1, 17, 0))), out, nil)
	close(out)
	var downs []bool
	for e := range out {
		if e.Key != action.W {
			t.Errorf("key %v, want W", e.Key)
		}
		downs = append(downs, e.Down)
	}
	if !slices.Equal(downs, []bool{true, false}) {
		t.Errorf("events down %v, want one press and one release", downs)
	}
}

func TestReadNodeNeverWaitsForItsReader(t *testing.T) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		readNode(bytes.NewReader(slices.Concat(event(1, 17, 1), event(1, 17, 0))), make(chan Event, 1), nil)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("a full channel holds up the reading of the keys")
	}
}
