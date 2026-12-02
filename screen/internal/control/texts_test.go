// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// forbiddenWords are the words docs/UI-TEXT.md replaced: no text a player
// reads may use them again. The same list guards the window's pages, in
// internal/gui.
var forbiddenWords = []string{
	"Commander profiles",
	"keyboard defaults",
	"Keyboard defaults",
	"Put Commander profiles back",
	"Apply buttons",
	"Buttons applied",
	"Putting the",
	"factory layout",
	"Do not restore",
	"Do not reset",
	"Keep the defaults",
	"No newer version was found",
	"Writing buttons",
	"Writing lighting",
	"as it left the factory",
	"leave it alone",
	"leaves the KB7 alone",
	"the loop is not running",
	"go back on the KB7",
	// The third round of texts (2026-12-01).
	"loop ended unexpectedly",
	"uploaded",
	"Uploading",
	"never changed this keyboard",
	"saved as the defaults",
	"save the default settings. Nothing",
	"old Commander was put back",
	"mouse defaults could not be saved",
	"it is left alone",
	"already on the keyboard",
	"before using the keyboard",
	"way to put the layouts",
}

// textDirs are the packages whose strings reach a player: the status and
// progress lines and the call results (here), the notes and errors of the
// supervisor, the errors and notes of saving the default settings and of
// the work on the keyboard (access, apply) and on the mouse (mouse), which
// the supervisor, the window and kb7screen pass on, the tray, its
// notifications and tooltip (cmd/commander), the output of kb7screen and
// the plugins' status and the text of a button whose plugin is off (plugin),
// and the battery's tooltips (battery). Relative to this package.
var textDirs = []string{
	"../battery",
	".",
	"../supervisor",
	"../access",
	"../apply",
	"../mouse",
	"../../cmd/commander",
	"../../cmd/kb7screen",
	"../displaypad",
	"../plugin",
}

// forbiddenAllowed are string literals that hold a forbidden word and are
// not read by a player, by file (as path.Base) and literal. Each needs a
// reason. It is empty: call names and JSON fields such as putProfilesBack
// or restKind hold none of the words as written.
var forbiddenAllowed = map[string]map[string]string{}

// TestTextsAvoidTheOldWords keeps the words the text guide replaced out of
// what Commander and kb7screen say: no string literal of the program files
// of textDirs holds one. Comments are not texts and are not looked at, nor
// are tests.
func TestTextsAvoidTheOldWords(t *testing.T) {
	fset := token.NewFileSet()
	seen := map[string]bool{}
	for _, dir := range textDirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			path := filepath.Join(dir, name)
			f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			seen[name] = true
			ast.Inspect(f, func(n ast.Node) bool {
				lit, ok := n.(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					return true
				}
				text, err := strconv.Unquote(lit.Value)
				if err != nil {
					t.Errorf("%s: %v", fset.Position(lit.Pos()), err)
					return true
				}
				for _, word := range forbiddenWords {
					if !strings.Contains(text, word) {
						continue
					}
					if _, ok := forbiddenAllowed[name][text]; ok {
						continue
					}
					t.Errorf("%s: %q holds %q, which docs/UI-TEXT.md replaced", fset.Position(lit.Pos()), text, word)
				}
				return true
			})
		}
	}
	// The files with the most texts must be among those read, the tray
	// menu's (main_windows.go) on every system.
	for _, want := range []string{"control.go", "supervisor.go", "access.go", "apply.go", "defaults.go", "save.go", "restore.go", "commander.go", "main_windows.go", "main.go", "cli.go", "text.go"} {
		if !seen[want] {
			t.Errorf("%s was not read", want)
		}
	}
}
