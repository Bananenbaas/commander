// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/gif"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/apply"
	"github.com/Bananenbaas/commander/screen/internal/defaults"
	"github.com/Bananenbaas/commander/screen/internal/light"
	"github.com/Bananenbaas/commander/screen/internal/proto"
)

func TestParseArgs(t *testing.T) {
	ok := []struct {
		args []string
		want command
	}{
		{[]string{"check"}, command{name: "check"}},
		{[]string{"read", "--profile", "2"}, command{name: "read", profile: 2}},
		{[]string{"read", "-profile=0"}, command{name: "read"}},
		{[]string{"preview", "cfg"}, command{name: "preview", config: "cfg"}},
		{[]string{"preview", "cfg", "--out", "o"}, command{name: "preview", config: "cfg", out: "o"}},
		{[]string{"preview", "--out", "o", "cfg"}, command{name: "preview", config: "cfg", out: "o"}},
		{[]string{"light-preview", "cfg", "--profile", "1"}, command{name: "light-preview", config: "cfg", profile: 1}},
		{[]string{"light-preview", "--out", "o.gif", "cfg", "--profile", "3"}, command{name: "light-preview", config: "cfg", profile: 3, out: "o.gif"}},
		{[]string{"apply", "cfg"}, command{name: "apply", config: "cfg"}},
		{[]string{"apply", "cfg", "--full"}, command{name: "apply", config: "cfg", full: true}},
		{[]string{"apply", "--full", "cfg"}, command{name: "apply", config: "cfg", full: true}},
		{[]string{"restore", "cfg", "--profile", "4"}, command{name: "restore", config: "cfg", profile: 4}},
		{[]string{"restore", "--profile", "1", "cfg"}, command{name: "restore", config: "cfg", profile: 1}},
		{[]string{"run", "cfg"}, command{name: "run", config: "cfg"}},
		{[]string{"keytest"}, command{name: "keytest", seconds: 20}},
		{[]string{"keytest", "--seconds", "1"}, command{name: "keytest", seconds: 1}},
		{[]string{"keytest", "--seconds=120"}, command{name: "keytest", seconds: 120}},
		{[]string{"audio"}, command{name: "audio"}},
		{[]string{"defaults", "cfg"}, command{name: "defaults", config: "cfg"}},
	}
	for _, c := range ok {
		got, err := parseArgs(c.args)
		if err != nil || got != c.want {
			t.Errorf("%v: got %+v, %v; want %+v", c.args, got, err, c.want)
		}
	}

	bad := [][]string{
		nil,
		{"frobnicate"},
		{"check", "cfg"},
		{"audio", "cfg"},
		{"audio", "--seconds", "5"},
		{"check", "--full"},
		{"read"},
		{"read", "--profile", "5"},
		{"read", "--profile", "-1"},
		{"read", "--profile", "x"},
		{"read", "--profile", "1", "cfg"},
		{"preview"},
		{"preview", "a", "b"},
		{"preview", "cfg", "--profile", "1"},
		{"light-preview", "cfg"},
		{"light-preview", "--profile", "1"},
		{"light-preview", "cfg", "--profile", "1", "--full"},
		{"light-preview", "a", "b", "--profile", "1"},
		{"apply"},
		{"apply", "cfg", "--out", "o"},
		{"restore", "cfg"},
		{"restore", "--profile", "1"},
		{"run", "cfg", "--full"},
		{"run", "cfg", "--nope"},
		{"keytest", "--seconds", "0"},
		{"keytest", "--seconds", "121"},
		{"keytest", "cfg"},
		{"check", "--seconds", "5"},
		{"defaults"},
		{"defaults", "cfg", "--full"},
		{"defaults", "cfg", "--profile", "1"},
	}
	for _, args := range bad {
		if c, err := parseArgs(args); err == nil {
			t.Errorf("%v: accepted as %+v", args, c)
		}
	}

	for _, args := range [][]string{{"-h"}, {"--help"}, {"help"}, {"apply", "--help"}, {"run", "-h"}} {
		if _, err := parseArgs(args); !errors.Is(err, errHelp) {
			t.Errorf("%v: err = %v, want help", args, err)
		}
	}
	for _, args := range [][]string{{"--version"}, {"version"}} {
		if _, err := parseArgs(args); !errors.Is(err, errVersion) {
			t.Errorf("%v: err = %v, want version", args, err)
		}
	}
}

func TestParseBackgroundAndClearLaunchers(t *testing.T) {
	ok := []struct {
		args []string
		want command
	}{
		{[]string{"background", "bg.png"}, command{name: "background", config: "bg.png"}},
		{[]string{"clear-launchers", "cfg", "--profile", "2"}, command{name: "clear-launchers", config: "cfg", profile: 2}},
		{[]string{"clear-launchers", "--profile=0", "cfg"}, command{name: "clear-launchers", config: "cfg"}},
	}
	for _, c := range ok {
		got, err := parseArgs(c.args)
		if err != nil || got != c.want {
			t.Errorf("%v: got %+v, %v; want %+v", c.args, got, err, c.want)
		}
	}
	bad := []struct {
		args []string
		want string // part of the error
	}{
		{[]string{"background"}, "needs an image file"},
		{[]string{"background", "a.png", "b.png"}, "takes one image file"},
		{[]string{"background", "bg.png", "--profile", "1"}, "does not take --profile"},
		{[]string{"background", "bg.png", "--full"}, "does not take --full"},
		{[]string{"clear-launchers", "cfg"}, "needs --profile N"},
		{[]string{"clear-launchers", "--profile", "1"}, "needs a config folder"},
		{[]string{"clear-launchers", "cfg", "--profile", "5"}, "--profile must be 0 to 4"},
		{[]string{"clear-launchers", "a", "b", "--profile", "1"}, "takes one config folder"},
		{[]string{"clear-launchers", "cfg", "--profile", "1", "--full"}, "does not take --full"},
	}
	for _, c := range bad {
		_, err := parseArgs(c.args)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%v: err %v, want one with %q", c.args, err, c.want)
		}
	}
}

func TestUsageFitsEightyColumns(t *testing.T) {
	for i, line := range strings.Split(usageText, "\n") {
		if n := len([]rune(line)); n > 80 {
			t.Errorf("usage line %d is %d columns: %q", i+1, n, line)
		}
	}
}

func TestVersion(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := realMain([]string{"--version"}, &out, &errOut); code != 0 {
		t.Fatalf("version exit code %d", code)
	}
	if out.String() != "kb7screen dev\n" || errOut.Len() != 0 {
		t.Fatalf("version output: %q, stderr %q", out.String(), errOut.String())
	}
}

func TestHelpAndErrorsExitCodes(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := realMain([]string{"--help"}, &out, &errOut); code != 0 {
		t.Fatalf("help exit code %d", code)
	}
	if !strings.Contains(out.String(), "Usage:") || errOut.Len() != 0 {
		t.Fatalf("help output: %q, stderr %q", out.String(), errOut.String())
	}
	out.Reset()
	if code := realMain([]string{"bogus"}, &out, &errOut); code != 1 {
		t.Fatalf("bad command exit code %d", code)
	}
	if !strings.HasPrefix(errOut.String(), "kb7screen: ") {
		t.Fatalf("stderr: %q", errOut.String())
	}
}

func TestFinishReportsAStop(t *testing.T) {
	stoppedErr := fmt.Errorf("%w (%w)", apply.ErrStopped, context.Canceled)
	saved := func() error { return nil }
	disk := errors.New("disk full")
	full := func() error { return disk }
	var out bytes.Buffer

	if err := finish(&out, apply.Report{}, stoppedErr, saved, errApplyStopped); err != errApplyStopped {
		t.Fatalf("stopped and saved: %v, want %v", err, errApplyStopped)
	}
	if err := finish(&out, apply.Report{}, stoppedErr, saved, errRestoreStopped); err != errRestoreStopped {
		t.Fatalf("restore stopped and saved: %v, want %v", err, errRestoreStopped)
	}
	// Without a saved ledger the stop is not reported as a clean one.
	err := finish(&out, apply.Report{}, stoppedErr, full, errApplyStopped)
	if !errors.Is(err, apply.ErrStopped) || !errors.Is(err, disk) || strings.Contains(err.Error(), "the ledger is saved") {
		t.Fatalf("stopped, save failed: %v", err)
	}
	other := errors.New("keyboard gone")
	if err := finish(&out, apply.Report{}, other, saved, errApplyStopped); err != other {
		t.Fatalf("other error: %v", err)
	}
	if err := finish(&out, apply.Report{}, nil, saved, errApplyStopped); err != nil {
		t.Fatalf("success: %v", err)
	}
}

func TestPrintReportStoredLighting(t *testing.T) {
	var out bytes.Buffer
	printReport(&out, apply.Report{Lighting: []byte{0, 3}})
	want := "stored lighting written: profile 0\nstored lighting written: profile 3\n"
	if got := out.String(); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestPrintReportRenamed(t *testing.T) {
	var out bytes.Buffer
	printReport(&out, apply.Report{Renamed: []apply.Rename{{Profile: 2, Name: "TEST"}}})
	if got, want := out.String(), "profile 2 renamed to TEST\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestBackgroundUploadRunsToTheEnd(t *testing.T) {
	var out bytes.Buffer
	ran := false
	if err := uploadBackground(context.Background(), &out, func() error { ran = true; return nil }); err != nil || !ran {
		t.Fatalf("plain upload: ran %v, %v", ran, err)
	}
	if !strings.Contains(out.String(), "Done.") {
		t.Errorf("output %q", out.String())
	}

	// A stop asked during the upload lets it finish, then says so.
	ctx, cancel := context.WithCancel(context.Background())
	out.Reset()
	finished := false
	err := uploadBackground(ctx, &out, func() error { cancel(); finished = true; return nil })
	if !finished || err != errBackgroundStopped {
		t.Fatalf("stopped during the upload: finished %v, %v", finished, err)
	}
	if strings.Contains(out.String(), "Done.") {
		t.Errorf("a stopped upload printed Done: %q", out.String())
	}

	// A stop asked before the upload sends nothing.
	ran = false
	err = uploadBackground(ctx, &out, func() error { ran = true; return nil })
	if ran || err != errBackgroundNotStarted {
		t.Fatalf("stopped before the upload: ran %v, %v", ran, err)
	}

	// An upload error is returned as it is, even after a stop.
	ctx, cancel = context.WithCancel(context.Background())
	gone := errors.New("keyboard gone")
	if err := uploadBackground(ctx, &out, func() error { cancel(); return gone }); err != gone {
		t.Fatalf("upload error: %v", err)
	}
}

const testLayout = `
profile = 1

[[button]]
page = 1
position = 0
title = "Alpha"
action = ["F5"]

[[button]]
page = 1
position = 4
title = "Beta"
color = "#FFAA00"
action = ["LCtrl+C"]
`

func testConfig(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "game.toml"), []byte(testLayout), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestPreview(t *testing.T) {
	dir := testConfig(t)
	var out, errOut bytes.Buffer
	if code := realMain([]string{"preview", dir}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	prev := filepath.Join(dir, "previews")
	entries, err := os.ReadDir(prev)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if got, want := strings.Join(names, ","), "1-1-0.png,1-1-4.png,panel-1.png"; got != want {
		t.Fatalf("files %s, want %s", got, want)
	}

	f, err := os.Open(filepath.Join(prev, "1-1-0.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 142 || b.Dy() != 148 {
		t.Fatalf("button picture is %v", b)
	}
	// The picture keeps its transparency: the corner outside the frame is clear.
	if _, _, _, a := img.At(0, 0).RGBA(); a != 0 {
		t.Fatalf("corner alpha %d, want 0", a)
	}

	pf, err := os.Open(filepath.Join(prev, "panel-1.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer pf.Close()
	panel, err := png.Decode(pf)
	if err != nil {
		t.Fatal(err)
	}
	if b := panel.Bounds(); b.Dx() != 3*142+4*9 || b.Dy() != 4*148+5*9 {
		t.Fatalf("panel is %v", b)
	}
	dark := func(x, y int) bool {
		r, g, b, a := panel.At(x, y).RGBA()
		return r>>8 == 10 && g>>8 == 10 && b>>8 == 14 && a>>8 == 255
	}
	// Position 1 is empty: the middle of its cell stays dark; the gap too.
	if !dark(9+142+9+70, 9+74) || !dark(2, 2) {
		t.Fatal("empty position or gap is not the dark background")
	}
	// Position 4 (second row, middle column) is drawn: its frame is not dark.
	x0, y0 := 9+142+9, 9+148+9
	found := false
	for y := y0; y < y0+148 && !found; y++ {
		for x := x0; x < x0+142; x++ {
			if !dark(x, y) {
				found = true
				break
			}
		}
	}
	if !found {
		t.Fatal("position 4 is not on the panel")
	}
}

// TestPreviewPages writes panel-<profile>.png for page 1 and
// panel-<profile>-<page>.png for every other page with buttons.
func TestPreviewPages(t *testing.T) {
	for _, c := range []struct{ extra, want string }{
		{"[[button]]\npage = 3\nposition = 2\naction = [\"A\"]\n",
			"1-1-0.png,1-1-4.png,1-3-2.png,panel-1-3.png,panel-1.png"},
		{"[[button]]\npage = 2\nposition = 0\naction = [\"A\"]\n[[button]]\npage = 3\nposition = 10\naction = [\"B\"]\n",
			"1-1-0.png,1-1-4.png,1-2-0.png,1-3-10.png,panel-1-2.png,panel-1-3.png,panel-1.png"},
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "game.toml"), []byte(testLayout+c.extra), 0o644); err != nil {
			t.Fatal(err)
		}
		var out, errOut bytes.Buffer
		if code := realMain([]string{"preview", dir}, &out, &errOut); code != 0 {
			t.Fatalf("exit %d: %s", code, errOut.String())
		}
		entries, err := os.ReadDir(filepath.Join(dir, "previews"))
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		if got := strings.Join(names, ","); got != c.want {
			t.Errorf("files %s, want %s", got, c.want)
		}
	}
}

func TestPreviewOutFolderAndErrors(t *testing.T) {
	dir := testConfig(t)
	out := filepath.Join(t.TempDir(), "elsewhere")
	var stdout, stderr bytes.Buffer
	if code := realMain([]string{"preview", dir, "--out", out}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(out, "panel-1.png")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "previews")); err == nil {
		t.Fatal("default folder created although --out was given")
	}

	stderr.Reset()
	if code := realMain([]string{"preview", t.TempDir()}, &stdout, &stderr); code != 1 || !strings.HasPrefix(stderr.String(), "kb7screen: ") {
		t.Fatalf("empty folder: code %d, stderr %q", code, stderr.String())
	}
}

// A button that cannot be rendered stops preview before any file is written.
func TestPreviewRendersBeforeWriting(t *testing.T) {
	dir := testConfig(t)
	bad := "profile = 2\n\n[[button]]\npage = 1\nposition = 1\ntitle = \"A title far too long to fit on one button at any size\"\naction = [\"F6\"]\n"
	if err := os.WriteFile(filepath.Join(dir, "z.toml"), []byte(bad), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "previews")
	var stdout, stderr bytes.Buffer
	if code := realMain([]string{"preview", dir, "--out", out}, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "z.toml: page 1 position 1") {
		t.Fatalf("code %d, stderr %q", code, stderr.String())
	}
	if _, err := os.Stat(out); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("output folder after the failure: %v, want none", err)
	}
	if stdout.Len() != 0 {
		t.Fatalf("files reported: %q", stdout.String())
	}
}

// lightPreviewLayout holds the example light block of the lighting design
// verbatim.
const lightPreviewLayout = `profile = 1

[light]
fps = 30                         # optional, 10-30

[[light.layer]]                  # bottom first
effect = "wave"
colors = ["#0040FF", "#00C0FF", "#8000FF"]
speed = 0.5                      # cycles per second
direction = "right"

[[light.layer]]
effect = "ripple"
color = "#FFFFFF"                # or colors = [...] to cycle per press
speed = 12                       # keys per second
width = 1.5                      # keys

[[light.layer]]
effect = "state"
name = "gear"
toggle = "N"                     # the key that flips it
start = "on"                     # state when the game starts
keys = ["N"]
color = "#30E070"

[[light.layer]]
effect = "state"
name = "quantum"
toggle = "B"
keys = ["B"]
color = "#00AAFF"
blink = 0                        # Hz; 0 is steady

[[light.layer]]
effect = "fixed"
keys = ["W", "A", "S", "D"]
color = "#FFFFFF"

[[button]]
page = 1
position = 1
state = "gear"
`

// A state without a toggle is flipped by the preview itself.
const lightFlipLayout = `profile = 1

[light]

[[light.layer]]
effect = "state"
name = "caps"
keys = ["N"]
color = "#30E070"

[[button]]
page = 1
position = 1
state = "caps"
`

func lightConfigWith(t *testing.T, layout string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "sc.toml"), []byte(layout), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func lightConfig(t *testing.T) string {
	t.Helper()
	return lightConfigWith(t, lightPreviewLayout)
}

func TestLightPreview(t *testing.T) {
	dir := lightConfig(t)
	var stdout, stderr bytes.Buffer
	begin := time.Now()
	if code := realMain([]string{"light-preview", dir, "--profile", "1"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	if d := time.Since(begin); d > 5*time.Second {
		t.Errorf("rendering took %v, want well under 5 s", d)
	}
	path := filepath.Join(dir, "previews", "light-1.gif")
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	g, err := gif.DecodeAll(f)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Image) != 80 {
		t.Errorf("%d frames, want 80", len(g.Image))
	}
	if len(g.Delay) > 0 && g.Delay[0] != 5 {
		t.Errorf("delay %d, want 5", g.Delay[0])
	}
	// The fixed layer makes W white from the start; the effects move on.
	cv := newLightCanvas()
	led, _ := light.LEDOfKey(action.W)
	pt, _ := light.Pos(led)
	x, y := cv.pixel(pt)
	if r, gr, b, _ := g.Image[0].At(x, y).RGBA(); r>>8 < 0xF0 || gr>>8 < 0xF0 || b>>8 < 0xF0 {
		t.Errorf("W in frame 0 is %02x%02x%02x, want white", r>>8, gr>>8, b>>8)
	}
	if bytes.Equal(g.Image[0].Pix, g.Image[70].Pix) {
		t.Error("frame 0 and frame 70 are identical")
	}
	if !strings.Contains(stdout.String(), path) {
		t.Errorf("stdout %q lacks the path", stdout.String())
	}
}

func TestLightCanvasHoldsEveryLED(t *testing.T) {
	cv := newLightCanvas()
	n := 0
	for i := 0; i < light.NumLEDs; i++ {
		pt, ok := light.Pos(i)
		if !ok {
			continue
		}
		n++
		x, y := cv.pixel(pt)
		half := lightSquare / 2
		if x-half < 0 || y-half < 0 || x+half > cv.w || y+half > cv.h {
			t.Errorf("LED %d at %d,%d does not fit in %dx%d", i, x, y, cv.w, cv.h)
		}
	}
	if n < 90 {
		t.Errorf("only %d mapped LEDs", n)
	}
}

func TestLightPreviewFlipState(t *testing.T) {
	out := filepath.Join(t.TempDir(), "flip.gif")
	var stdout, stderr bytes.Buffer
	if code := realMain([]string{"light-preview", lightConfigWith(t, lightFlipLayout), "--profile", "1", "--out", out}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	f, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	g, err := gif.DecodeAll(f)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Image) != 80 {
		t.Errorf("%d frames, want 80", len(g.Image))
	}
	if bytes.Equal(g.Image[0].Pix, g.Image[79].Pix) {
		t.Error("the flip changed nothing")
	}
}

func TestLedColourMatchesSetLED(t *testing.T) {
	var pl proto.LightPayload
	for _, i := range []int{0, 15, 16, 30, 47, 93} {
		proto.SetLED(&pl, i, byte(i+1), byte(i+2), byte(i+3))
		r, g, b := ledColour(&pl, i)
		if r != byte(i+1) || g != byte(i+2) || b != byte(i+3) {
			t.Errorf("LED %d: %d %d %d", i, r, g, b)
		}
	}
}

func TestLightPreviewOut(t *testing.T) {
	dir := lightConfig(t)
	out := filepath.Join(t.TempDir(), "x.gif")
	var stdout, stderr bytes.Buffer
	if code := realMain([]string{"light-preview", dir, "--profile", "1", "--out", out}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	if _, err := os.Stat(out); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "previews")); err == nil {
		t.Error("default folder created although --out was given")
	}
}

func TestLightPreviewWithoutLight(t *testing.T) {
	dir := testConfig(t)
	var stdout, stderr bytes.Buffer
	code := realMain([]string{"light-preview", dir, "--profile", "1"}, &stdout, &stderr)
	if code != 1 || !strings.Contains(stderr.String(), "profile 1") {
		t.Errorf("exit %d, stderr %q", code, stderr.String())
	}
	code = realMain([]string{"light-preview", lightConfig(t), "--profile", "4"}, &stdout, &stderr)
	if code != 1 || !strings.Contains(stderr.String(), "profile 4") {
		t.Errorf("exit %d, stderr %q", code, stderr.String())
	}
}

// TestReadmeListsEveryEffect checks that the README has a subsection for each
// registered effect, headed by its name, which names every one of its settings.
func TestReadmeListsEveryEffect(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	readme := string(data)
	for _, spec := range light.Specs() {
		if strings.HasPrefix(spec.Name, "test-") {
			continue
		}
		heading := "#### `" + spec.Name + "`"
		i := strings.Index(readme, heading)
		if i < 0 {
			t.Errorf("README has no subsection %q", heading)
			continue
		}
		section := readme[i+len(heading):]
		if j := strings.Index(section, "\n#"); j >= 0 {
			section = section[:j]
		}
		for _, st := range spec.Settings {
			if !strings.Contains(section, "`"+st.Name+"`") {
				t.Errorf("README section of %q does not list the setting %q", spec.Name, st.Name)
			}
		}
	}
}

func TestParseStopReload(t *testing.T) {
	for _, name := range []string{"stop", "reload"} {
		got, err := parseArgs([]string{name, "cfg"})
		if err != nil || got != (command{name: name, config: "cfg"}) {
			t.Errorf("%s: got %+v, %v", name, got, err)
		}
		for _, args := range [][]string{{name}, {name, "a", "b"}, {name, "cfg", "--full"}, {name, "cfg", "--profile", "1"}} {
			if c, err := parseArgs(args); err == nil {
				t.Errorf("%v: accepted as %+v", args, c)
			}
		}
	}
}

func TestStopWithNothingRunning(t *testing.T) {
	dir := t.TempDir()
	var out, errOut bytes.Buffer
	if code := realMain([]string{"stop", dir}, &out, &errOut); code != 1 {
		t.Fatalf("exit code %d", code)
	}
	if !strings.Contains(errOut.String(), "no kb7screen run or Commander is running for") {
		t.Fatalf("stderr: %q", errOut.String())
	}
	if _, err := os.Stat(filepath.Join(dir, ".kb7screen-request")); err == nil {
		t.Fatal("request file written")
	}
	if code := realMain([]string{"reload", filepath.Join(dir, "missing")}, &out, &errOut); code != 1 {
		t.Fatalf("missing folder: exit code %d", code)
	}
}

// The audio command is for developers: it works but is not in the usage text.
func TestAudioHidden(t *testing.T) {
	if strings.Contains(usageText, "audio") {
		t.Error("the usage text names the audio command")
	}
}

func TestParseDefaultsNeedsAFolder(t *testing.T) {
	_, err := parseArgs([]string{"defaults"})
	if err == nil || !strings.Contains(err.Error(), "defaults needs a config folder") {
		t.Errorf("defaults alone: %v, want it to need a config folder", err)
	}
}

func TestUsageListsDefaults(t *testing.T) {
	for _, want := range []string{
		"defaults <config>",
		"apply --full",
		"--full sends every picture again, and is the",
		"check, read, apply, restore, defaults, factory-reset, background and",
	} {
		if !strings.Contains(usageText, want) {
			t.Errorf("the usage text lacks %q", want)
		}
	}
}

func TestRefuseAtRest(t *testing.T) {
	dir := t.TempDir()
	for _, full := range []bool{false, true} {
		if rest, err := refuseAtRest(dir, full); err != nil || rest {
			t.Errorf("not at rest, full %v: %v, %v", full, rest, err)
		}
	}
	for kind, want := range map[string]string{
		defaults.RestDefaults: "the KB7 is on its default settings and Commander is not using it; kb7screen apply <config> --full restores your Commander settings",
		defaults.RestAsIs:     "Commander is not using the KB7; kb7screen apply <config> --full restores your Commander settings",
		defaults.RestFactory:  "the KB7 is on factory settings and Commander is not using it; kb7screen apply <config> --full restores your Commander settings",
	} {
		if err := defaults.SetRest(dir, kind); err != nil {
			t.Fatal(err)
		}
		rest, err := refuseAtRest(dir, false)
		if err == nil || err.Error() != want || !rest {
			t.Errorf("at rest (%s): %v, %v, want %q", kind, rest, err, want)
		}
		if rest, err := refuseAtRest(dir, true); err != nil || !rest {
			t.Errorf("at rest (%s) with --full: %v, %v, want the rest reported and no refusal", kind, rest, err)
		}
		// Asking does not end the rest.
		if got, err := defaults.RestKind(dir); err != nil || got != kind {
			t.Errorf("rest afterwards: %q, %v, want %q", got, err, kind)
		}
	}
}

// A rest marker that cannot be read refuses every apply, also one with
// --full: the folder may be at rest.
func TestRefuseWhenTheRestMarkerCannotBeRead(t *testing.T) {
	dir := t.TempDir()
	// A folder where the file belongs cannot be read as one.
	if err := os.MkdirAll(filepath.Join(defaults.Dir(dir), "rest"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, full := range []bool{false, true} {
		if _, err := refuseAtRest(dir, full); err == nil {
			t.Errorf("full %v: an apply was let through", full)
		}
	}
}

// A plain apply of a keyboard that was kept as it is says so.
func TestApplyAtRestLeftAsItIsIsRefused(t *testing.T) {
	dir := testConfig(t)
	if err := defaults.SetRest(dir, defaults.RestAsIs); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if code := realMain([]string{"apply", dir}, &out, &errOut); code != 1 {
		t.Fatalf("exit code %d", code)
	}
	if !strings.Contains(errOut.String(), "Commander is not using the KB7; ") || !strings.Contains(errOut.String(), "--full") {
		t.Fatalf("stderr: %q", errOut.String())
	}
	if rest, err := defaults.AtRest(dir); err != nil || !rest {
		t.Fatalf("at rest afterwards: %v, %v", rest, err)
	}
}

// A plain apply at rest is refused before anything looks for Swarm II or
// the keyboard, and the rest stays.
func TestApplyAtRestIsRefused(t *testing.T) {
	dir := testConfig(t)
	if err := defaults.SetRest(dir, defaults.RestDefaults); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if code := realMain([]string{"apply", dir}, &out, &errOut); code != 1 {
		t.Fatalf("exit code %d", code)
	}
	if !strings.Contains(errOut.String(), "the KB7 is on its default settings and Commander is not using it") || !strings.Contains(errOut.String(), "--full") {
		t.Fatalf("stderr: %q", errOut.String())
	}
	if out.Len() != 0 {
		t.Fatalf("stdout: %q", out.String())
	}
	if rest, err := defaults.AtRest(dir); err != nil || !rest {
		t.Fatalf("at rest afterwards: %v, %v", rest, err)
	}
}

func TestDefaultsNeedsAFolder(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	var out, errOut bytes.Buffer
	if code := realMain([]string{"defaults", missing}, &out, &errOut); code != 1 {
		t.Fatalf("exit code %d", code)
	}
	if !strings.Contains(errOut.String(), "is not a folder") {
		t.Fatalf("stderr: %q", errOut.String())
	}
	if out.Len() != 0 {
		t.Fatalf("stdout: %q", out.String())
	}
	if _, err := os.Stat(missing); err == nil {
		t.Fatal("the folder was made")
	}
}

func TestPrintReportWritten(t *testing.T) {
	var out bytes.Buffer
	printReport(&out, apply.Report{Written: []byte{0, 1}, Kept: []byte{2}})
	want := "default settings restored: profile 0\ndefault settings restored: profile 1\n" +
		"default settings already on the KB7: profile 2\n"
	if got := out.String(); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestDefaultsDoneLines(t *testing.T) {
	dir := t.TempDir()
	if err := defaults.Save(dir, defaults.Factory(), defaults.Info{Taken: time.Now(), Version: "dev", Kind: defaults.KindFactory}); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	defaultsDone(&out, dir)
	want := "The KB7 is on its default settings (factory settings).\n" +
		"Commander and kb7screen run do not use the KB7 until kb7screen apply <config> --full.\n"
	if got := out.String(); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// markers reports the rest and the changed marker of dir.
func markers(t *testing.T, dir string) (rest, changed string) {
	t.Helper()
	rest, err := defaults.RestKind(dir)
	if err != nil {
		t.Fatal(err)
	}
	changed, err = defaults.Changed(dir)
	if err != nil {
		t.Fatal(err)
	}
	return rest, changed
}

// The rest ends only after the apply worked, and an apply that worked ends
// the notice of a changed keyboard.
func TestApplied(t *testing.T) {
	failed := errors.New("picture 3: no answer")
	t.Run("not at rest, worked", func(t *testing.T) {
		dir := t.TempDir()
		if err := defaults.SetChanged(dir, defaults.ChangedFound); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := applied(&out, dir, false, nil); err != nil || out.Len() != 0 {
			t.Fatalf("applied = %v, output %q", err, out.String())
		}
		if rest, changed := markers(t, dir); rest != "" || changed != "" {
			t.Errorf("rest %q, changed %q, want neither", rest, changed)
		}
	})
	t.Run("not at rest, failed", func(t *testing.T) {
		dir := t.TempDir()
		if err := defaults.SetChanged(dir, defaults.ChangedFound); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := applied(&out, dir, false, failed); err != failed || out.Len() != 0 {
			t.Fatalf("applied = %v, output %q, want the failure as it is", err, out.String())
		}
		if _, changed := markers(t, dir); changed != defaults.ChangedFound {
			t.Errorf("changed %q, want the notice kept", changed)
		}
	})
	t.Run("at rest, worked", func(t *testing.T) {
		dir := t.TempDir()
		if err := defaults.SetRest(dir, defaults.RestAsIs); err != nil {
			t.Fatal(err)
		}
		if err := defaults.SetChanged(dir, defaults.ChangedUnfinished); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := applied(&out, dir, true, nil); err != nil {
			t.Fatal(err)
		}
		if got, want := out.String(), "The KB7 has your Commander settings again. Commander uses it again.\n"; got != want {
			t.Errorf("got %q, want %q", got, want)
		}
		if rest, changed := markers(t, dir); rest != "" || changed != "" {
			t.Errorf("rest %q, changed %q, want neither", rest, changed)
		}
	})
	t.Run("at rest, failed", func(t *testing.T) {
		dir := t.TempDir()
		if err := defaults.SetRest(dir, defaults.RestDefaults); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		err := applied(&out, dir, true, failed)
		if err == nil || err.Error() != "picture 3: no answer; Commander is still not using the KB7" || !errors.Is(err, failed) {
			t.Fatalf("applied = %v, want the failure and that Commander is still not using the KB7", err)
		}
		if out.Len() != 0 {
			t.Errorf("output %q", out.String())
		}
		if rest, changed := markers(t, dir); rest != defaults.RestDefaults || changed != "" {
			t.Errorf("rest %q, changed %q, want the rest kept and no notice", rest, changed)
		}
	})
}

// kb7screen defaults has no rest to fall back on: when it stops after the
// first table was sent, the folder says that the keyboard was left
// unfinished.
func TestDefaultsEnded(t *testing.T) {
	failed := errors.New("profile 2: no redraw")
	t.Run("failed after the first write", func(t *testing.T) {
		dir := t.TempDir()
		var out bytes.Buffer
		if err := defaultsEnded(&out, dir, apply.Report{Began: true, Written: []byte{0, 1}}, failed); err != failed {
			t.Fatalf("defaultsEnded = %v, want the failure", err)
		}
		if rest, changed := markers(t, dir); rest != "" || changed != defaults.ChangedUnfinished {
			t.Errorf("rest %q, changed %q, want no rest and unfinished", rest, changed)
		}
		if out.Len() != 0 {
			t.Errorf("output %q", out.String())
		}
	})
	t.Run("stopped after the first write", func(t *testing.T) {
		dir := t.TempDir()
		var out bytes.Buffer
		if err := defaultsEnded(&out, dir, apply.Report{Began: true}, errDefaultsStopped); err != errDefaultsStopped {
			t.Fatalf("defaultsEnded = %v, want the stop", err)
		}
		if _, changed := markers(t, dir); changed != defaults.ChangedUnfinished {
			t.Errorf("changed %q, want unfinished", changed)
		}
	})
	t.Run("failed before any write", func(t *testing.T) {
		dir := t.TempDir()
		var out bytes.Buffer
		if err := defaultsEnded(&out, dir, apply.Report{}, failed); err != failed {
			t.Fatalf("defaultsEnded = %v, want the failure", err)
		}
		if rest, changed := markers(t, dir); rest != "" || changed != "" {
			t.Errorf("rest %q, changed %q, want neither: nothing was written", rest, changed)
		}
	})
	t.Run("worked", func(t *testing.T) {
		dir := t.TempDir()
		if err := defaults.Save(dir, defaults.Factory(), defaults.Info{Taken: time.Now(), Version: "dev", Kind: defaults.KindFactory}); err != nil {
			t.Fatal(err)
		}
		if err := defaults.SetChanged(dir, defaults.ChangedUnfinished); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := defaultsEnded(&out, dir, apply.Report{Began: true, Written: []byte{0, 1, 2, 3, 4}}, nil); err != nil {
			t.Fatal(err)
		}
		if rest, changed := markers(t, dir); rest != defaults.RestDefaults || changed != "" {
			t.Errorf("rest %q, changed %q, want the rest on the defaults and no notice", rest, changed)
		}
		if !strings.Contains(out.String(), "The KB7 is on its default settings (factory settings).") {
			t.Errorf("output %q", out.String())
		}
	})
}
