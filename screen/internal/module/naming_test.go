// SPDX-License-Identifier: GPL-2.0-or-later

package module

import "testing"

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
		// A given name keeps its case, also at the start of a sentence.
		{DeviceName{Name: "my board", Given: true}, "my board", "my board", "my board", "my board's", "my board's"},
		{DeviceName{Name: "Sam's pad", Given: true}, "Sam's pad", "Sam's pad", "Sam's pad", "Sam's pad's", "Sam's pad's"},
		{DeviceName{Name: "Keys", Given: true}, "Keys", "Keys", "Keys", "Keys's", "Keys's"},
		// The product's name in another case is a name the user gave.
		{DeviceName{Name: "kb7", Given: true}, "kb7", "kb7", "kb7", "kb7's", "kb7's"},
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
	// The product's name in another case is kept as typed.
	if err := r.Rename("kb7", "kb7"); err != nil {
		t.Fatal(err)
	}
	if got := r.DeviceName("kb7"); got != (DeviceName{Name: "kb7", Given: true}) || got.AtStart() != "kb7" {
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
