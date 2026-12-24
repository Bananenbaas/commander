// SPDX-License-Identifier: GPL-2.0-or-later

package appdata

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func smallMB(t *testing.T, n int64) {
	t.Helper()
	old := mib
	mib = n
	pushed.set.Store(false)
	t.Cleanup(func() {
		mib = old
		pushed.set.Store(false)
		pushed.mb.Store(0)
		pushed.none.Store(false)
	})
}

func line(i int) string {
	s := fmt.Sprintf("line %06d ", i)
	return s + strings.Repeat("x", 64-len(stampLayout)-1-len(s)-1) + "\n"
}

func TestLogLimitDefaultAndOldSettings(t *testing.T) {
	roaming, _ := setDirs(t)
	if mb, none, err := LoadLogLimit(); err != nil || mb != 4 || none {
		t.Fatalf("without settings: %d %v %v", mb, none, err)
	}
	writeSettings(t, roaming, "theme = \"dark\"\ncheck_updates = true\n")
	if mb, none, err := LoadLogLimit(); err != nil || mb != 4 || none {
		t.Fatalf("an old settings file: %d %v %v", mb, none, err)
	}
	writeSettings(t, roaming, "log_limit_mb = 1\n")
	if mb, _, _ := LoadLogLimit(); mb != 2 {
		t.Errorf("1 MB by hand reads as %d, want 2", mb)
	}
	writeSettings(t, roaming, "log_limit_mb = 500\n")
	if mb, _, _ := LoadLogLimit(); mb != 128 {
		t.Errorf("500 MB by hand reads as %d, want 128", mb)
	}
	writeSettings(t, roaming, "theme = \"dark\"\n")
	for _, bad := range []int{0, 1, 129, -4} {
		if err := SaveLogLimit(bad); err == nil {
			t.Errorf("SaveLogLimit(%d) was taken", bad)
		}
	}
	for _, mb := range []int{2, 64, 128} {
		if err := SaveLogLimit(mb); err != nil {
			t.Fatal(err)
		}
		if got, _, _ := LoadLogLimit(); got != mb {
			t.Errorf("saved %d, read %d", mb, got)
		}
	}
	if err := SaveLogNoLimit(true); err != nil {
		t.Fatal(err)
	}
	if mb, none, _ := LoadLogLimit(); mb != 128 || !none {
		t.Errorf("after No limit: %d %v, want the limit kept", mb, none)
	}
	if th, _ := LoadTheme(); th != "dark" {
		t.Errorf("theme = %q, want it kept", th)
	}
}

func TestLogParts(t *testing.T) {
	m := int64(1 << 20)
	if p := mainPart(4 * m); p != m {
		t.Errorf("commander.log part at 4 MB: %d, want 1 MB", p)
	}
	if p := windowPart(4 * m); p != m {
		t.Errorf("window.log part at 4 MB: %d, want 1 MB", p)
	}
	for mb := int64(MinLogLimitMB); mb <= MaxLogLimitMB; mb++ {
		limit := mb * m
		if mainShare(limit)+windowShare(limit) != limit {
			t.Errorf("%d MB: the shares add up to %d", mb, mainShare(limit)+windowShare(limit))
		}
		if mainPart(limit) <= 0 || mainPart(limit) > mainShare(limit)/2 || windowPart(limit) <= 0 {
			t.Errorf("%d MB: parts %d and %d", mb, mainPart(limit), windowPart(limit))
		}
	}
}

func TestLogsStayUnderTheLimit(t *testing.T) {
	setDirs(t)
	smallMB(t, 1024)
	SetLogLimit(2, false)
	main, err := OpenLog()
	if err != nil {
		t.Fatal(err)
	}
	defer main.Close()
	win, err := OpenWindowLog()
	if err != nil {
		t.Fatal(err)
	}
	defer win.Close()
	for i := 0; i < 400; i++ {
		fmt.Fprint(main, line(i))
		if i%3 == 0 {
			fmt.Fprint(win, line(i))
		}
		if size := LogsSize(); size > 2*1024 {
			t.Fatalf("after line %d the logs take %d bytes, over the limit of 2048", i, size)
		}
	}
	var all []string
	ps := parts(LogPath())
	for i := len(ps) - 1; i >= 0; i-- {
		all = append(all, readLines(t, partPath(LogPath(), ps[i].n))...)
	}
	all = append(all, readLines(t, LogPath())...)
	for i := 1; i < len(all); i++ {
		if all[i][20:31] <= all[i-1][20:31] {
			t.Fatalf("lines out of order or missing: %q then %q", all[i-1], all[i])
		}
	}
	if last := all[len(all)-1]; !strings.HasPrefix(last[20:], "line 000399") {
		t.Fatalf("the newest line is %q", last)
	}
	if got := len(ps); got != 1 {
		t.Errorf("commander.log has %d older parts at a share of 1024 bytes in parts of 512, want 1", got)
	}
}

func TestLogRotationKeepsEveryLine(t *testing.T) {
	setDirs(t)
	smallMB(t, 1024)
	SetLogLimit(2, true)
	w, err := OpenLog()
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 300; i++ {
		fmt.Fprint(w, line(i))
	}
	w.Close()
	ps := parts(LogPath())
	if len(ps) < 10 {
		t.Fatalf("%d older parts, want many: nothing may be deleted", len(ps))
	}
	n := len(readLines(t, LogPath()))
	for _, p := range ps {
		n += len(readLines(t, partPath(LogPath(), p.n)))
	}
	if n != 300 {
		t.Fatalf("%d lines kept, want all 300", n)
	}
	if LogsSize() <= 2*1024 {
		t.Errorf("the logs take %d bytes: No limit should have let them pass the limit", LogsSize())
	}
}

func TestLowerLimitCleansUpOldestFirst(t *testing.T) {
	setDirs(t)
	smallMB(t, 1024)
	SetLogLimit(16, false)
	w, err := OpenLog()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	for i := 0; i < 115; i++ {
		fmt.Fprint(w, line(i))
	}
	dir := filepath.Dir(LogPath())
	for _, name := range []string{"window.log", "window.log.1", "window.log.2"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(strings.Repeat("w", 900)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	before := parts(LogPath())
	if len(before) == 0 {
		t.Fatal("no older part to clean up")
	}
	SetLogLimit(8, false)
	if size := LogsSize(); size > 8*1024 {
		t.Fatalf("after lowering the logs take %d bytes", size)
	}
	if len(parts(LogPath())) != 0 {
		t.Errorf("commander.log kept %v", parts(LogPath()))
	}
	for _, name := range []string{"window.log", "window.log.1"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("%s was deleted: %v", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "window.log.2")); !os.IsNotExist(err) {
		t.Errorf("the oldest window part stayed: %v", err)
	}
	all := readLines(t, LogPath())
	for _, p := range parts(LogPath()) {
		all = append(readLines(t, partPath(LogPath(), p.n)), all...)
	}
	if len(all) != 3 || !strings.HasPrefix(all[2][20:], "line 000114") {
		t.Fatalf("the newest lines were not kept: %q", all)
	}
	fmt.Fprint(w, line(115))
	cur := readLines(t, LogPath())
	if !strings.HasPrefix(cur[len(cur)-1][20:], "line 000115") {
		t.Fatalf("current = %q", cur)
	}
}

func TestNoLimitDeletesNothing(t *testing.T) {
	setDirs(t)
	smallMB(t, 1024)
	SetLogLimit(2, true)
	w, err := OpenLog()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	for i := 0; i < 100; i++ {
		fmt.Fprint(w, line(i))
	}
	size := LogsSize()
	SetLogLimit(2, true)
	if LogsSize() != size {
		t.Fatalf("No limit deleted: %d bytes before, %d after", size, LogsSize())
	}
	SetLogLimit(2, false)
	if LogsSize() > 2*1024 {
		t.Fatalf("after clearing No limit the logs take %d bytes", LogsSize())
	}
}

func TestLogsSizeCountsTheLogsOnly(t *testing.T) {
	setDirs(t)
	dir := filepath.Dir(LogPath())
	if err := os.MkdirAll(filepath.Join(dir, "WebView2"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]int{
		"commander.log": 10, "commander.log.1": 20, "commander.log.12": 30,
		"window.log": 40, "window.log.1": 50,
		"settings.toml": 1000, "commander.log.old": 1000, "commander.log.0": 1000,
		"WebView2/data": 1000,
	}
	for name, n := range files {
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), make([]byte, n), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got := LogsSize(); got != 150 {
		t.Fatalf("LogsSize = %d, want 150", got)
	}
}

func TestRoundMB(t *testing.T) {
	m := int64(1 << 20)
	for _, c := range []struct {
		n    int64
		want int
	}{{0, 0}, {m - 1, 0}, {m, 1}, {m + m/2 - 1, 1}, {m + m/2, 2}, {4 * m, 4}, {128*m + 10, 128}} {
		if got := RoundMB(c.n); got != c.want {
			t.Errorf("RoundMB(%d) = %d, want %d", c.n, got, c.want)
		}
	}
}

var _ io.Writer = (*logFile)(nil)

func TestARotationKeepsTheLinesItJustMoved(t *testing.T) {
	setDirs(t)
	smallMB(t, 1024)
	SetLogLimit(2, false)
	w, err := OpenLog()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	fmt.Fprint(w, strings.Repeat("x", 4096)+"\n")
	fmt.Fprint(w, line(1))
	if got := readLines(t, LogPath()+".1"); len(got) != 1 || !strings.HasSuffix(got[0], "xxx") {
		t.Fatalf("the part just moved aside = %d lines, want the one long line", len(got))
	}
}

func TestALowerLimitDoesNotSplitALine(t *testing.T) {
	setDirs(t)
	smallMB(t, 1024)
	SetLogLimit(16, false)
	w, err := OpenLog()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	fmt.Fprint(w, strings.Repeat("a", 4096))
	SetLogLimit(2, false)
	fmt.Fprint(w, " and its end\n")
	if got := readLines(t, LogPath()); len(got) != 1 || !strings.HasSuffix(got[0], "aaa and its end") {
		t.Fatalf("the current log holds %d lines, want the one line whole", len(got))
	}
	fmt.Fprint(w, line(1))
	if got := readLines(t, LogPath()+".1"); len(got) != 1 {
		t.Fatalf("the rotation at the next line moved %d lines aside, want 1", len(got))
	}
}
