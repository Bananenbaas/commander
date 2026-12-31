// SPDX-License-Identifier: GPL-2.0-or-later

package standards

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const (
	root         = "../../.."
	pretendTag   = "pretend"
	pretendAsset = "commander-devices-" + pretendTag
)

var builtWhen = regexp.MustCompile(`(?m)^//go:build (.*)$`)

func eachFile(t *testing.T, dir string, look func(rel, text string)) {
	t.Helper()
	err := filepath.WalkDir(filepath.Join(root, dir), func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() {
			return nil
		}
		text, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		look(filepath.ToSlash(rel), string(text))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestThePretendDevicesAreOnlyInATestVersion(t *testing.T) {
	var tagged, named []string
	eachFile(t, "screen", func(rel, text string) {
		if !strings.HasSuffix(rel, ".go") || strings.HasPrefix(rel, "screen/internal/standards/") {
			return
		}
		if m := builtWhen.FindStringSubmatch(text); m != nil && strings.Contains(m[1], pretendTag) {
			tagged = append(tagged, rel+": "+strings.TrimSpace(m[1]))
		}
		if strings.Contains(text, pretendAsset) {
			named = append(named, rel)
		}
	})
	const at = "screen/cmd/commander/"
	if want := []string{
		at + "pretend_off.go: !pretend", at + "pretend_on.go: pretend", at + "pretend_on_test.go: pretend",
		at + "pretend_on_windows_test.go: pretend", at + "pretend_test.go: !pretend", at + "pretend_windows_test.go: !pretend",
	}; !slices.Equal(tagged, want) {
		t.Errorf("built only with or without the tag: %q, want %q", tagged, want)
	}
	if want := []string{
		at + "pretend_on.go", at + "pretend_on_test.go", at + "pretend_on_windows_test.go", at + "pretend_test.go", at + "pretend_windows_test.go",
	}; !slices.Equal(named, want) {
		t.Errorf("the pretend program is named in %q, want %q", named, want)
	}
}

func TestNoReleaseIsBuiltWithTags(t *testing.T) {
	looked := 0
	look := func(rel, text string) {
		looked++
		for _, line := range strings.Split(text, "\n") {
			if strings.Contains(line, "-tags") && !strings.Contains(line, "go vet") || strings.Contains(line, "GOFLAGS") {
				t.Errorf("%s: %s", rel, strings.TrimSpace(line))
			}
		}
	}
	eachFile(t, ".github", look)
	eachFile(t, "installer", look)
	text, err := os.ReadFile(filepath.Join(root, "docs", "DEVELOPMENT.md"))
	if err != nil {
		t.Fatal(err)
	}
	look("docs/DEVELOPMENT.md", string(text))
	if looked < 10 {
		t.Errorf("only %d files were looked at", looked)
	}
}
