// SPDX-License-Identifier: GPL-2.0-or-later

package standards

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

var (
	tightenFlag = flag.Bool("tighten", false, "lower the entries of standards.toml to today's numbers; never raises or adds one")
	movedFlag   = flag.Bool("moved", false, "let entries follow code that moved or was renamed; their total never rises")
	takeFlag    = flag.String("take", "", "take all numbers again, with -v; the reason is written with every entry that is new or higher")
	sinceFlag   = flag.Bool("since-release", false, "print what is new or higher in standards.toml and wider in layers.md since the last release")
)

const listFile = "standards.toml"

func TestStandards(t *testing.T) {
	list, err := loadList(listFile)
	if err != nil {
		t.Fatal(err)
	}
	tree, err := loadTree(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	tree.use(t, list)
	findings := tree.findings()
	if *tightenFlag || *movedFlag || *takeFlag != "" {
		rewrite(t, &list, findings)
	}
	for _, m := range append(list.problems(), worse(list.Exceptions, findings)...) {
		t.Error(m)
	}
}

func rewrite(t *testing.T, list *List, findings []Finding) {
	t.Helper()
	if wrong := worse(nil, mistakes(findings)); len(wrong) > 0 {
		t.Fatalf("standards.toml was not written; no exception can be made for these, so correct them first:\n%s", strings.Join(wrong, "\n"))
	}
	if *takeFlag != "" && !testing.Verbose() {
		t.Fatal("standards.toml was not written; run -take with -v, so it shows what it raises and adds")
	}
	before := list.Exceptions
	if *movedFlag {
		list.Exceptions, _ = moved(list.Exceptions, findings)
	}
	if *tightenFlag {
		list.Exceptions = tighten(list.Exceptions, findings)
	}
	if *takeFlag != "" {
		list.Exceptions = take(list.Exceptions, findings, *takeFlag, time.Now().Format(time.DateOnly))
	}
	if err := list.save(listFile); err != nil {
		t.Fatal(err)
	}
	for _, line := range append([]string{"standards.toml was written"}, changes(before, list.Exceptions)...) {
		fmt.Println(line)
	}
}

func (tr *tree) use(t *testing.T, list List) {
	t.Helper()
	b, err := os.ReadFile("layers.md")
	if err != nil {
		t.Fatal(err)
	}
	tr.layers = string(b)
	for _, d := range list.Data {
		tr.data = append(tr.data, d.File)
	}
	seen := map[string]int{}
	for _, f := range tr.files {
		seen[f.ext()]++
	}
	if seen[".go"] < 300 || seen[".js"] < 10 || !slices.ContainsFunc(tr.files, func(f *file) bool { return f.rel == styleFile }) {
		t.Fatalf("the checks saw %v and need the whole of screen/ with %s; correct the paths in internal/standards", seen, styleFile)
	}
}

func git(t *testing.T, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func atRelease(t *testing.T, release, name string) string {
	t.Helper()
	if git(t, "ls-tree", "--name-only", release, "--", name) == "" {
		return ""
	}
	return git(t, "show", release+":./"+name)
}

func layersIn(t *testing.T, text string) layers {
	t.Helper()
	l, err := parseLayers(text)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestChangesSinceTheLastRelease(t *testing.T) {
	if !*sinceFlag {
		t.Skip("only with -since-release")
	}
	now, err := loadList(listFile)
	if err != nil {
		t.Fatal(err)
	}
	release := git(t, "describe", "--tags", "--abbrev=0", "--match", "v*")
	var before List
	if text := atRelease(t, release, listFile); text != "" {
		if before, err = parseList(text); err != nil {
			t.Fatal(err)
		}
	}
	lines := append(changes(before.Exceptions, now.Exceptions), dataChanges(before.Data, now.Data)...)
	if text := atRelease(t, release, "layers.md"); text != "" {
		today, err := os.ReadFile("layers.md")
		if err != nil {
			t.Fatal(err)
		}
		lines = append(lines, layerChanges(layersIn(t, text), layersIn(t, string(today)))...)
	} else {
		lines = append(lines, "layers.md is new")
	}
	fmt.Printf("New, higher or wider since %s: %d\n", release, len(lines))
	for _, line := range lines {
		fmt.Println(line)
	}
}
