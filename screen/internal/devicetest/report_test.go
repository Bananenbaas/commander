// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

type reportFile struct {
	bytes.Buffer
	writes int
	closed bool
	failAt int

	failWith error
}

func (r *reportFile) Write(p []byte) (int, error) {
	r.writes++
	if r.failAt > 0 && r.writes >= r.failAt {
		if r.failWith != nil {
			return 0, r.failWith
		}
		return 0, errors.New("disk full")
	}
	return r.Buffer.Write(p)
}

func (r *reportFile) Prepend(summary []byte) error {
	body := bytes.Clone(r.Bytes())
	r.Reset()
	_, err := r.Write(append(summary, body...))
	return err
}

func (r *reportFile) Close() error {
	r.closed = true
	return nil
}

func TestEveryLineIsWrittenAtOnce(t *testing.T) {
	f := &reportFile{}
	r := &report{w: f}
	r.line("one %d", 1)
	if f.String() != "one 1\n" {
		t.Errorf("%q", f.String())
	}
	r.line("two\nthree")
	if f.String() != "one 1\ntwo\nthree\n" || f.writes != 3 || r.err != nil {
		t.Errorf("%q in %d writes, %v", f.String(), f.writes, r.err)
	}
	f.failAt = 1
	r.line("four")
	r.close()
	if !errors.Is(r.err, errNotSaved) || !f.closed {
		t.Errorf("%v, closed %v", r.err, f.closed)
	}
}

func TestPersonalNamesStayOut(t *testing.T) {
	names := []string{"Jane", "JANE-PC", ""}
	for in, want := range map[string]string{
		"jane's fans":               "(name left out)'s fans",
		"seen on jane-pc today":     "seen on (name left out) today",
		"Janeway keyboard":          "Janeway keyboard",
		"red, green":                "red, green",
		`open \\?\hid#vid_1#SER: x`: "open (device path left out) x",
	} {
		if got := hidePersonal(in, names); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestClean(t *testing.T) {
	if got := clean("  two\tfans\x1b[31m\r "); got != "two fans[31m" {
		t.Errorf("%q", got)
	}
	if got := clean(strings.Repeat("\u00e9", wordsMax+5)); len([]rune(got)) != wordsMax {
		t.Errorf("%d characters", len([]rune(got)))
	}
}

func TestCollectionsAreShownWithoutTheirPath(t *testing.T) {
	c := collection(0x1234, 1, device.FeatureReport, 64, 0xcc)
	c.Interface = 1
	got := strings.Join(collectionLines(c), "\n")
	if !strings.Contains(got, "interface 1, usage page ff89 usage 00cc, input 0, output 0, feature 64 bytes\n    feature report cc") {
		t.Errorf("%s", got)
	}
	if strings.Contains(got, "SECRETSERIAL") {
		t.Errorf("the path is shown: %s", got)
	}
}

func TestSourcesUseTheRightWords(t *testing.T) {
	words := regexp.MustCompile("(?i)\u2013|\u2014|\\bplayers?\\b|colour")
	for _, pattern := range []string{"*.go", "../../cmd/devicetest/*.go"} {
		files, err := filepath.Glob(pattern)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			src, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			if w := words.FindString(string(src)); w != "" {
				t.Errorf("%s: %q", f, w)
			}
		}
	}
}
