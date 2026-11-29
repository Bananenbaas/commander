// SPDX-License-Identifier: GPL-2.0-or-later

package standard

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/proto"
)

// measured holds the SHA-256 of every factory file, as the read of
// 2026-11-29 wrote them down.
var measured = map[string]string{
	"names.bin":      "7ec0dc021d6a32a2b779da8621a77110b1d368b8bf38082bdb77f2b6d39d41d0",
	"p0-buttons.bin": "929422cc3306131d0be75d3f29a9a34c3ec3a1f70a4965a82db28ee7bc49b714",
	"p0-types.bin":   "df24b51a2f2e966f14de399419da9958afb3f4a6bb68d651cdb5581c4481462a",
	"p0-lights.bin":  "51fee154a42643585a5790c00892f86593f06368ab71611827103d5f6dc5de0f",
	"p1-buttons.bin": "6fabb6b70b6508c35574c3529469b54dff10abf8e846ab49baee634e25652f8c",
	"p1-types.bin":   "5b260249379888bdf2abebe558465f634a1d1fc3f47c9a3801ed793cc8752132",
	"p1-lights.bin":  "d7038b8c00c75263eb54b76f5411e920025fc28a59be5dcd4a65e0e001b9bc0b",
	"p2-buttons.bin": "bb950236c2e97d1aa3b2d3a82ddd16f7b06c42a0e17b8c076769fe7e3fffb829",
	"p2-types.bin":   "7f54a751663e3b924dff1d20dec56c619119d5af3e8bf0946e679fb245d0b562",
	"p2-lights.bin":  "1c31e6f7c3acc571b74a66468beec13085dbfafb533469634b5dfc1916ec1910",
	"p3-buttons.bin": "56daa10663e3ab818391f10eb1bb03af4a63f9abf9b40e777617a194c9c275cd",
	"p3-types.bin":   "06955cdf8f61e96bd1a165e983d6b94fc7d8206d5c4c3156a304d640660fa857",
	"p3-lights.bin":  "a07c23cd4d8e4186bf7138e3b80da84385c41a7b46a157a076522136eeff0227",
	"p4-buttons.bin": "fc3bf8e5fa7a31302e3c0fbe1cf0ed97cc6c7ec322316c6636614f701bd1f4d0",
	"p4-types.bin":   "1231572df19b8f9504d0129e887fb06eb506bdeb2803df0ccb4019a5bf35f5c6",
	"p4-lights.bin":  "ce8627a6d25a1b515b7f0f0a77a808866461611a8f59299659786912f7f3ca55",
}

// embedded returns one factory file as it is built in.
func embedded(t *testing.T, name string) []byte {
	t.Helper()
	data, err := factoryFS.ReadFile("factory/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestFactoryFilesAreTheMeasuredOnes(t *testing.T) {
	names := fileNames()
	if len(names) != len(measured) {
		t.Fatalf("%d file names, want %d", len(names), len(measured))
	}
	for _, name := range names {
		sum := sha256.Sum256(embedded(t, name))
		if got := hex.EncodeToString(sum[:]); got != measured[name] {
			t.Errorf("%s: sha256 %s, want %s", name, got, measured[name])
		}
	}
}

func TestFactoryParses(t *testing.T) {
	s := Factory()
	if err := s.Check(); err != nil {
		t.Fatal(err)
	}
	for i := range Profiles {
		if got, want := s.Names.Name(i), fmt.Sprintf("DEFAULT %02d", i+1); got != want {
			t.Errorf("name %d = %q, want %q", i, got, want)
		}
	}
	labels := []string{"PRINT", "SCR LK", "BREAK", "INS", "HOME", "PGUP", "DEL", "END", "PGDOWN"}
	for p := range Profiles {
		for i := 0; i < 3; i++ {
			if e := s.Buttons[p].Entry(i); e != (proto.Entry29{}) {
				t.Errorf("profile %d entry %d = %+v, want the zero entry", p, i, e)
			}
		}
		for i, label := range labels {
			want := proto.Entry29{Key: byte(0x46 + i), Kind: 0x0c, Label: label}
			if e := s.Buttons[p].Entry(3 + i); e != want {
				t.Errorf("profile %d entry %d = %+v, want %+v", p, 3+i, e, want)
			}
		}
		if b := s.Lights[p].Brightness(); b != 100 {
			t.Errorf("profile %d brightness = %d, want 100", p, b)
		}
		if int(s.Buttons[p].Profile()) != p || int(s.Types[p].Profile()) != p || int(s.Lights[p].Profile()) != p {
			t.Errorf("profile %d: tables name profiles %d, %d and %d", p, s.Buttons[p].Profile(), s.Types[p].Profile(), s.Lights[p].Profile())
		}
	}
}

// The five profiles are embedded each on their own because the tables differ
// in more than the profile number: the lighting table also in bytes 4 and 7.
// The last two offsets of each list are the sum.
func TestFactoryProfilesDifferOnlyAsMeasured(t *testing.T) {
	for _, c := range []struct {
		kind    string
		offsets []int
	}{
		{"buttons", []int{3, 582, 583}},
		{"types", []int{2, 162, 163}},
		{"lights", []int{3, 4, 7, 346, 347}},
	} {
		first := embedded(t, "p0-"+c.kind+".bin")
		for p := 1; p < Profiles; p++ {
			other := embedded(t, fmt.Sprintf("p%d-%s.bin", p, c.kind))
			if len(other) != len(first) {
				t.Fatalf("%s: profile %d has %d bytes, profile 0 has %d", c.kind, p, len(other), len(first))
			}
			var differ []int
			for i := range first {
				if first[i] != other[i] {
					differ = append(differ, i)
				}
			}
			for _, i := range differ {
				if !slices.Contains(c.offsets, i) {
					t.Errorf("%s: profiles 0 and %d differ at offset %d, outside %v", c.kind, p, i, c.offsets)
				}
			}
			if !slices.Contains(differ, c.offsets[0]) {
				t.Errorf("%s: profiles 0 and %d hold the same profile number", c.kind, p)
			}
		}
	}
}

func TestFactoryGivesFreshCopies(t *testing.T) {
	a := Factory()
	if err := a.Names.SetName(0, "CHANGED"); err != nil {
		t.Fatal(err)
	}
	if err := a.Buttons[1].SetEntry(5, proto.AppEntry(3, "x")); err != nil {
		t.Fatal(err)
	}
	if err := a.Types[2].SetType(5, proto.AppType); err != nil {
		t.Fatal(err)
	}
	if err := a.Lights[3].SetBrightness(1); err != nil {
		t.Fatal(err)
	}
	b := Factory()
	if b.Names.Name(0) != "DEFAULT 01" {
		t.Errorf("name 0 = %q after another copy was changed", b.Names.Name(0))
	}
	if !bytes.Equal(b.Buttons[1].Bytes(), embedded(t, "p1-buttons.bin")) ||
		!bytes.Equal(b.Types[2].Bytes(), embedded(t, "p2-types.bin")) ||
		!bytes.Equal(b.Lights[3].Bytes(), embedded(t, "p3-lights.bin")) {
		t.Error("a change to one Factory result shows in the next")
	}
}

func TestKind(t *testing.T) {
	if got := Kind(Factory()); got != KindFactory {
		t.Errorf("Kind(Factory()) = %q, want %q", got, KindFactory)
	}
	for _, c := range []struct {
		name   string
		change func(s *Snapshot) error
	}{
		{"a button entry", func(s *Snapshot) error { return s.Buttons[4].SetEntry(3, proto.AppEntry(1, "")) }},
		{"a type entry", func(s *Snapshot) error { return s.Types[0].SetType(3, proto.AppType) }},
		{"a brightness", func(s *Snapshot) error { return s.Lights[2].SetBrightness(50) }},
		{"a name", func(s *Snapshot) error { return s.Names.SetName(2, "SC") }},
	} {
		s := Factory()
		if err := c.change(s); err != nil {
			t.Fatal(err)
		}
		if got := Kind(s); got != KindFound {
			t.Errorf("after changing %s: Kind = %q, want %q", c.name, got, KindFound)
		}
	}
	// The names are equal; only the bytes after their NULs differ.
	if got := Kind(Builtin()); got != KindFactory {
		t.Errorf("Kind(Builtin()) = %q, want %q", got, KindFactory)
	}
}

func TestBuiltinNamesAreZeroFilled(t *testing.T) {
	s := Builtin()
	b := s.Names.Bytes()
	for i := range Profiles {
		want := fmt.Sprintf("DEFAULT %02d", i+1)
		if got := s.Names.Name(i); got != want {
			t.Errorf("name %d = %q, want %q", i, got, want)
		}
		field := b[2+20*i : 2+20*(i+1)]
		for j := len(want); j < len(field); j++ {
			if field[j] != 0 {
				t.Errorf("name %d: byte %d of its field is 0x%02x, want 0", i, j, field[j])
			}
		}
	}
	if bytes.Equal(b, Factory().Names.Bytes()) {
		t.Error("the builtin names table equals the measured one; the test checks nothing")
	}
	if err := s.Check(); err != nil {
		t.Error(err)
	}
}

func TestCheckRefusesAMissingOrMisplacedTable(t *testing.T) {
	s := Factory()
	s.Lights[3] = nil
	if err := s.Check(); err == nil || !strings.Contains(err.Error(), "profile 3") {
		t.Errorf("a nil table: err = %v, want one naming profile 3", err)
	}
	s = Factory()
	s.Buttons[1] = s.Buttons[0]
	if err := s.Check(); err == nil || !strings.Contains(err.Error(), "profile 1") {
		t.Errorf("a table of another profile: err = %v, want one naming profile 1", err)
	}
	s = Factory()
	s.Names = nil
	if err := s.Check(); err == nil {
		t.Error("a missing names table passes Check")
	}
	var none *Snapshot
	if err := none.Check(); err == nil {
		t.Error("a nil snapshot passes Check")
	}
}
