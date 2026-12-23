// SPDX-License-Identifier: GPL-2.0-or-later

package module

import (
	"sync"
	"testing"
)

// TestRegistryDeviceNameWhileRenamed: a rename at the same time never
// gives a name the user gave without Given, or the product's with it.
func TestRegistryDeviceNameWhileRenamed(t *testing.T) {
	r, err := NewRegistry([]Module{mod("kb7", 1)}, Settings{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 2000; i++ {
			name := "My board"
			if i%2 == 1 {
				name = ""
			}
			if err := r.Rename("kb7", name); err != nil {
				t.Error(err)
				return
			}
		}
	}()
	for i := 0; i < 2000; i++ {
		n := r.DeviceName("kb7")
		if (n.Name == "KB7") == n.Given || (n.Name != "KB7" && n.Name != "My board") {
			t.Fatalf("read during a rename: %+v", n)
		}
	}
	wg.Wait()
}

// TestDeviceNamePositions pins the four positions of a device's name in a
// text, for the product's name and for names a user gave.
func TestDeviceNamePositions(t *testing.T) {
	for _, c := range []struct {
		n                                  DeviceName
		bare, in, start, poss, possAtStart string
	}{
		{DeviceName{Name: "KB7"}, "KB7", "the KB7", "The KB7", "the KB7's", "The KB7's"},
		{DeviceName{Name: "DisplayPad"}, "DisplayPad", "the DisplayPad", "The DisplayPad", "the DisplayPad's", "The DisplayPad's"},
		{DeviceName{Name: "My board", Given: true}, "My board", "My board", "My board", "My board's", "My board's"},
		// A given name is capitalized at the start of a sentence only.
		{DeviceName{Name: "my board", Given: true}, "my board", "my board", "My board", "my board's", "My board's"},
		{DeviceName{Name: "Sam's pad", Given: true}, "Sam's pad", "Sam's pad", "Sam's pad", "Sam's pad's", "Sam's pad's"},
		{DeviceName{Name: "my mouse", Given: true}, "my mouse", "my mouse", "My mouse", "my mouse's", "My mouse's"},
		{DeviceName{Name: "iPhone", Given: true}, "iPhone", "iPhone", "IPhone", "iPhone's", "IPhone's"},
		{DeviceName{Name: "3 keys", Given: true}, "3 keys", "3 keys", "3 keys", "3 keys's", "3 keys's"},
		{DeviceName{Name: "\U0001F3AE pad", Given: true}, "\U0001F3AE pad", "\U0001F3AE pad", "\U0001F3AE pad", "\U0001F3AE pad's", "\U0001F3AE pad's"},
		{DeviceName{Name: "\u00e9clair", Given: true}, "\u00e9clair", "\u00e9clair", "\u00c9clair", "\u00e9clair's", "\u00c9clair's"},
		{DeviceName{}, "", "the ", "The ", "the 's", "The 's"},
		{DeviceName{Name: "Keys", Given: true}, "Keys", "Keys", "Keys", "Keys's", "Keys's"},
		// The product's name in another case is a name the user gave.
		{DeviceName{Name: "kb7", Given: true}, "kb7", "kb7", "Kb7", "kb7's", "Kb7's"},
		{DeviceName{Name: "Clavier rapide", Given: true}, "Clavier rapide", "Clavier rapide", "Clavier rapide", "Clavier rapide's", "Clavier rapide's"},
		{DeviceName{Name: "Écran 2", Given: true}, "Écran 2", "Écran 2", "Écran 2", "Écran 2's", "Écran 2's"},
		{DeviceName{Name: "キーボード", Given: true}, "キーボード", "キーボード", "キーボード", "キーボード's", "キーボード's"},
	} {
		got := [5]string{c.n.Bare(), c.n.InSentence(), c.n.AtStart(), c.n.Possessive(), c.n.PossessiveAtStart()}
		want := [5]string{c.bare, c.in, c.start, c.poss, c.possAtStart}
		if got != want {
			t.Errorf("%+v:\n got %q\nwant %q", c.n, got, want)
		}
	}
}

// TestRegistryDeviceName: the registry's name of a device, given or not,
// as the texts take it.
func TestRegistryDeviceName(t *testing.T) {
	r, err := NewRegistry([]Module{mod("kb7", 1)}, Settings{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := r.DeviceName("kb7"); got != (DeviceName{Name: "KB7"}) || got.AtStart() != "The KB7" {
		t.Fatalf("product: %+v", got)
	}
	// The product's name in another case is kept as typed, but for the start of a sentence.
	if err := r.Rename("kb7", "kb7"); err != nil {
		t.Fatal(err)
	}
	if got := r.DeviceName("kb7"); got != (DeviceName{Name: "kb7", Given: true}) || got.AtStart() != "Kb7" {
		t.Fatalf("kb7: %+v", got)
	}
	if err := r.Rename("kb7", " My board "); err != nil {
		t.Fatal(err)
	}
	if got := r.DeviceName("kb7"); got.InSentence() != "My board" || got.Possessive() != "My board's" {
		t.Fatalf("given: %+v", got)
	}
	if err := r.Rename("kb7", "KB7"); err != nil {
		t.Fatal(err)
	}
	if got := r.DeviceName("kb7"); got.InSentence() != "the KB7" {
		t.Fatalf("back to the product: %+v", got)
	}
	if got := r.DeviceName("gone"); got != (DeviceName{}) {
		t.Fatalf("not built in: %+v", got)
	}
	var none *Registry
	if got := none.DeviceName("kb7"); got != (DeviceName{}) {
		t.Fatalf("no registry: %+v", got)
	}
}
