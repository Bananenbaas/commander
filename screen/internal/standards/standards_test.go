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
	takeFlag    = flag.String("take", "", "take all numbers again; the reason is written with every entry that is new or higher")
	sinceFlag   = flag.Bool("since-release", false, "print the entries that are new or higher since the last release")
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
	if *tightenFlag || *takeFlag != "" {
		list.Exceptions = tighten(list.Exceptions, findings)
		if *takeFlag != "" {
			list.Exceptions = take(list.Exceptions, findings, *takeFlag, time.Now().Format(time.DateOnly))
		}
		if err := list.save(listFile); err != nil {
			t.Fatal(err)
		}
	}
	for _, m := range append(list.problems(), worse(list.Exceptions, findings)...) {
		t.Error(m)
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
	if git(t, "ls-tree", "--name-only", release, "--", listFile) != "" {
		if before, err = parseList(git(t, "show", release+":./"+listFile)); err != nil {
			t.Fatal(err)
		}
	}
	lines := changes(before.Exceptions, now.Exceptions)
	fmt.Printf("Exceptions new or higher since %s: %d\n", release, len(lines))
	for _, line := range lines {
		fmt.Println(line)
	}
}
