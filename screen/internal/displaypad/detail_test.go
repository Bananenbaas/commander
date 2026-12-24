// SPDX-License-Identifier: GPL-2.0-or-later

package displaypad

import (
	"fmt"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/gameswitch"
)

type logBook struct {
	mu    sync.Mutex
	lines []string
}

func (b *logBook) logf(f string, a ...any) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.lines = append(b.lines, fmt.Sprintf(f, a...))
}

func (b *logBook) all() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]string(nil), b.lines...)
}

var ms = regexp.MustCompile(`\d+ms`)

func runSwitches(t *testing.T, level string) []string {
	t.Helper()
	book := &logBook{}
	appdata.SetDetailLog(book.logf)
	appdata.SetLogDetail(level)
	t.Cleanup(func() { appdata.SetDetailLog(nil); appdata.SetLogDetail(appdata.LogNormal) })
	sw := gameswitch.New(gameswitch.LeadNone)
	h := start(t, switchSetup(), func(h *harness) { h.sw = sw; h.logf = book.logf })
	h.until("twelve pictures", func() bool { return keysSent(h.pad.writes()) == Keys })
	before := len(h.pad.writes())
	sw.Set(gameswitch.Pick{Name: "star citizen", By: gameswitch.ByButton})
	h.shows("Star Citizen's pictures", before, 5)
	h.quiet()
	before = len(h.pad.writes())
	h.setRunning(dayZOn3.Program, true)
	h.shows("DayZ's pictures", before, 8)
	h.quiet()
	h.stop()
	out := book.all()
	for i, l := range out {
		out[i] = ms.ReplaceAllString(l, "Nms")
	}
	return out
}

var normalSwitches = []string{
	"DisplayPad connected",
	"DisplayPad: showing the buttons of star-citizen.toml",
	"DisplayPad: showing the buttons of dayz.toml",
}

func TestNormalLogUnchanged(t *testing.T) {
	got := runSwitches(t, appdata.LogNormal)
	if strings.Join(got, "\n") != strings.Join(normalSwitches, "\n") {
		t.Fatalf("the log at Normal:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(normalSwitches, "\n"))
	}
}

func TestDetailedLog(t *testing.T) {
	got := runSwitches(t, appdata.LogDetailed)
	text := strings.Join(got, "\n")
	for _, want := range []string{
		"DisplayPad: wrote the start in Nms, answered",
		"DisplayPad: the active game profile is Desktop: no game profile's program runs",
		"DisplayPad: wrote the picture of position 0 in Nms, answered",
		"DisplayPad: wrote the picture of position 11 in Nms, answered",
		"DisplayPad: the active game profile is Star Citizen: switched by hand, by a button's Switch game profile step",
		"DisplayPad: the active game profile is DayZ: its program runs and started last\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the detailed log lacks %q", want)
		}
	}
	i := 0
	for _, l := range got {
		if i < len(normalSwitches) && l == normalSwitches[i] {
			i++
		}
	}
	if i != len(normalSwitches) {
		t.Errorf("the detailed log lost lines of Normal:\n%s", text)
	}
	for _, l := range got {
		if rawHex.MatchString(l) || strings.Contains(strings.ToLower(l), ".exe") {
			t.Errorf("a detailed line tells too much: %q", l)
		}
	}
	t.Logf("the detailed log:\n%s", text)
}

var rawHex = regexp.MustCompile(`\b[0-9a-f]{2} [0-9a-f]{2}\b`)

var _ = time.Second
