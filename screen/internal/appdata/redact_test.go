// SPDX-License-Identifier: GPL-2.0-or-later

package appdata

import (
	"log"
	"os"
	"strings"
	"testing"
)

// setHome makes home the profile folder of the redaction for the test.
func setHome(t *testing.T, home string) {
	t.Helper()
	old := userHome
	userHome = func() (string, error) { return home, nil }
	redactor.Store(nil)
	t.Cleanup(func() {
		userHome = old
		redactor.Store(nil)
	})
}

// writeThrough writes text through a real log file in a temp folder and
// returns what is in the file without its stamp.
func writeThrough(t *testing.T, text string) string {
	t.Helper()
	l, err := openLogAt(t.TempDir()+string(os.PathSeparator)+"x.log", false)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if _, err := l.Write([]byte(text)); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(l.path)
	if err != nil {
		t.Fatal(err)
	}
	return unstamp(string(b))
}

// unstamp removes the date and time in front of every line.
func unstamp(s string) string {
	lines := strings.SplitAfter(s, "\n")
	for i, ln := range lines {
		if len(ln) > len(stampLayout) {
			lines[i] = ln[len(stampLayout)+1:]
		}
	}
	return strings.Join(lines, "")
}

func TestRedactNothingToReplace(t *testing.T) {
	for _, home := range []string{"", "C:", "C:\\", "/", "abc"} {
		setHome(t, home)
		in := "dir C:\\Users\\name\\x /home/name and " + home + "\n"
		if got := writeThrough(t, in); got != in {
			t.Errorf("home %q: got %q, want the line unchanged", home, got)
		}
	}
}

func TestRedactNoMatchKeepsLine(t *testing.T) {
	setHome(t, "/home/ann")
	in := []byte("nothing to see here\n")
	if out := redact(in); &out[0] != &in[0] {
		t.Error("a line with no match was copied")
	}
}

func TestRedactSeveralAndBoundary(t *testing.T) {
	home, sep := "/home/ann", "/"
	if homeFoldsCase {
		home, sep = "C:\\Users\\ann", "\\"
	}
	setHome(t, home)
	tok := homeToken
	cases := []struct{ in, want string }{
		{"config " + home + sep + "x\n", "config " + tok + sep + "x\n"},
		{"at " + home + "\n", "at " + tok + "\n"},
		{"at " + home, "at " + tok},
		{"a " + home + " b " + home + sep + "c " + home + "\n", "a " + tok + " b " + tok + sep + "c " + tok + "\n"},
		{"path \"" + home + sep + "x\" and '" + home + "'\n", "path \"" + tok + sep + "x\" and '" + tok + "'\n"},
		{home + "a" + sep + "x\n", home + "a" + sep + "x\n"},
		{home + "na\n", home + "na\n"},
		{"no match\n", "no match\n"},
	}
	for _, c := range cases {
		if got := writeThrough(t, c.in); got != c.want {
			t.Errorf("%q: got %q, want %q", c.in, got, c.want)
		}
	}
}

func TestRedactRestOfPathStays(t *testing.T) {
	if !homeFoldsCase {
		setHome(t, "/home/name")
		if got, want := writeThrough(t, "/home/name/.config/Commander\n"), "~/.config/Commander\n"; got != want {
			t.Errorf("got %q, want %q", got, want)
		}
		// Case matters outside Windows.
		if got := writeThrough(t, "/HOME/NAME/x\n"); got != "/HOME/NAME/x\n" {
			t.Errorf("a different case matched: %q", got)
		}
		return
	}
	setHome(t, "C:\\Users\\name")
	cases := []struct{ in, want string }{
		{"C:\\Users\\name\\AppData\\Roaming\\Commander\n", "%USERPROFILE%\\AppData\\Roaming\\Commander\n"},
		{"c:\\USERS\\Name\\x\n", "%USERPROFILE%\\x\n"},
		{"C:/Users/name/x\n", "%USERPROFILE%/x\n"},
		{"C:/Users\\name/x\n", "%USERPROFILE%/x\n"},
		{"folder \"C:\\\\Users\\\\name\\\\AppData\"\n", "folder \"%USERPROFILE%\\\\AppData\"\n"},
		{"open C:\\Users\\name: no\n", "open C:\\Users\\name: no\n"},
		{"C:\\Users\\name\\a and c:/users/NAME and C:\\\\Users\\\\name\n", "%USERPROFILE%\\a and %USERPROFILE% and %USERPROFILE%\n"},
		{"C:\\Users\\names\\x\n", "C:\\Users\\names\\x\n"},
		{"D:\\Users\\name\\x\n", "D:\\Users\\name\\x\n"},
	}
	for _, c := range cases {
		if got := writeThrough(t, c.in); got != c.want {
			t.Errorf("%q: got %q, want %q", c.in, got, c.want)
		}
	}
}

func TestRedactBoundaryAnn(t *testing.T) {
	if !homeFoldsCase {
		t.Skip("Windows paths")
	}
	setHome(t, "C:\\Users\\ann")
	if got, in := writeThrough(t, "C:\\Users\\anna\\x\n"), "C:\\Users\\anna\\x\n"; got != in {
		t.Errorf("anna matched: %q", got)
	}
}

// A line given in pieces: the stamp stays in front of the line only, and a
// folder inside one piece is replaced.
func TestRedactLineInPieces(t *testing.T) {
	home := "/home/ann"
	if homeFoldsCase {
		home = "C:\\Users\\ann"
	}
	setHome(t, home)
	l, err := openLogAt(t.TempDir()+string(os.PathSeparator)+"x.log", false)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	for _, piece := range []string{"first " + home + "\\", "x second ", home + "\nnext\n"} {
		if n, err := l.Write([]byte(piece)); err != nil || n != len(piece) {
			t.Fatalf("Write(%q) = %d, %v", piece, n, err)
		}
	}
	b, _ := os.ReadFile(l.path)
	got := unstamp(string(b))
	if want := "first " + homeToken + "\\x second " + homeToken + "\nnext\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestEveryLogKindRedacts(t *testing.T) {
	home := "/home/ann"
	if homeFoldsCase {
		home = "C:\\Users\\ann"
	}
	setHome(t, home)
	setDirs(t)
	SetLogDetail(LogDetailed)
	t.Cleanup(func() { SetLogDetail(LogNormal); SetDetailLog(nil) })

	main, err := OpenLog()
	if err != nil {
		t.Fatal(err)
	}
	win, err := OpenWindowLog()
	if err != nil {
		t.Fatal(err)
	}
	log.New(main, "", 0).Printf("main %s", home)
	SetDetailLog(log.New(main, "", 0).Printf)
	Detailf("detail %s", home)
	log.New(win, "", 0).Printf("window %s", home)
	main.Close()
	win.Close()

	for path, wants := range map[string][]string{
		LogPath():       {"main " + homeToken, "detail " + homeToken},
		WindowLogPath(): {"window " + homeToken},
	} {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), home) {
			t.Errorf("%s holds the profile folder: %q", path, b)
		}
		for _, w := range wants {
			if !strings.Contains(string(b), w) {
				t.Errorf("%s lacks %q: %q", path, w, b)
			}
		}
	}
}
