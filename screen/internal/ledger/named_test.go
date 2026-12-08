// SPDX-License-Identifier: GPL-2.0-or-later

package ledger

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestNamedSurvivesSave: the profiles whose names apply manages are saved
// and loaded, and a ledger without them writes the file as before.
func TestNamedSurvivesSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	l := &Ledger{}
	if err := l.Save(path); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "named") {
		t.Fatalf("an empty ledger writes named: %s", data)
	}
	l.Name(2)
	l.Name(0)
	if l.Untouched() {
		t.Error("a ledger with a managed name is untouched")
	}
	if err := l.Save(path); err != nil {
		t.Fatal(err)
	}
	back, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(back.Named()); got != "[0 2]" {
		t.Fatalf("named after load = %s", got)
	}
	if got := fmt.Sprint(back.Clone().Named()); got != "[0 2]" {
		t.Errorf("named of a clone = %s", got)
	}
	back.Unname(0)
	if got := fmt.Sprint(back.Named()); got != "[2]" {
		t.Errorf("named after Unname(0) = %s", got)
	}
	back.ReleaseAll()
	if len(back.Named()) != 0 || !back.Untouched() {
		t.Errorf("named after ReleaseAll = %v", back.Named())
	}
}

func TestNamedOutOfRange(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(path, []byte(`{"slots":[],"originals":[],"named":[5]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("a named profile 5 loads")
	}
}
