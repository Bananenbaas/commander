// SPDX-License-Identifier: GPL-2.0-or-later

package ledger

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLitSurvivesSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	l := &Ledger{}
	if err := l.Save(path); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "lit") {
		t.Fatalf("an empty ledger writes lit: %s", data)
	}
	l.Light(3)
	l.Light(1)
	if l.Untouched() {
		t.Error("a ledger with a lit place is untouched")
	}
	if err := l.Save(path); err != nil {
		t.Fatal(err)
	}
	back, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(back.Lit()); got != "[1 3]" {
		t.Fatalf("lit after load = %s", got)
	}
	if got := fmt.Sprint(back.Clone().Lit()); got != "[1 3]" {
		t.Errorf("lit of a clone = %s", got)
	}
	back.Unlight(1)
	if got := fmt.Sprint(back.Lit()); got != "[3]" {
		t.Errorf("lit after Unlight(1) = %s", got)
	}
	back.ReleaseAll()
	if len(back.Lit()) != 0 || !back.Untouched() {
		t.Errorf("lit after ReleaseAll = %v", back.Lit())
	}
}

func TestLitOutOfRange(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(path, []byte(`{"slots":[],"originals":[],"lit":[5]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("a lit profile 5 loads")
	}
}
