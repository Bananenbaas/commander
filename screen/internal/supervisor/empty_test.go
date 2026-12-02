// SPDX-License-Identifier: GPL-2.0-or-later

package supervisor

import "testing"

// A new, empty configuration folder starts with nothing set up: layout.Load
// gives a configuration without profiles and the loop runs with it, without
// an error and without the red dot of Failed.
func TestEmptyFolderStartsWithNothingSetUp(t *testing.T) {
	f := newFake()
	opts := f.options()
	opts.Load = nil // layout.Load, on the real, empty folder
	s, err := New(t.TempDir(), opts)
	if err != nil {
		t.Fatal(err)
	}
	serve(t, s)
	eventually(t, "Running", func() bool { return f.last().Phase == Running && f.nStarts() == 1 })
	if st := f.last(); st.Err != "" {
		t.Fatalf("Err = %q in an empty folder", st.Err)
	}
	f.mu.Lock()
	cfg := f.starts[0]
	f.mu.Unlock()
	if len(cfg.Profiles) != 0 || len(cfg.Games) != 0 {
		t.Fatalf("the loop got %+v, want no profiles", cfg)
	}
}
