// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"reflect"
	"slices"
	"testing"
	"time"
)

type exited uint32

func (e exited) Error() string { return fmt.Sprintf("exit status %x", uint32(e)) }

func (e exited) ExitCode() int { return int(e) }

const (
	badPointer  exited = 0xc0000005
	fullStack   exited = 0xc00000fd
	secondPanic exited = 0xc0000409
)

func (p *play) writesError(text string) { p.Helper(); p.happens(errorLine{inRun{p.run}, text}) }

func (p *play) goesDown(exit error, lines ...string) {
	p.Helper()
	p.happens(outputEnded{inRun{p.run}, errEnded})
	for _, line := range lines {
		p.writesError(line)
	}
	p.happens(errorsEnded{inRun{p.run}})
	p.happens(processEnded{inRun{p.run}, exit})
	p.happens(processFreed{inRun{p.run}})
}

func (p *play) blamed() (names []string) {
	for _, d := range p.did {
		if name, isBlame := cutBlame(d); isBlame {
			names = append(names, name)
		}
	}
	p.did = nil
	return names
}

func cutBlame(did string) (string, bool) {
	var name string
	n, _ := fmt.Sscanf(did, "blamed %s", &name)
	return name, n == 1
}

func TestAnEndIsBlamedOnTheLastLineWithItsExitCode(t *testing.T) {
	wrapped := fmt.Errorf("the program: %w", badPointer)
	for name, c := range map[string]struct {
		exit  error
		lines []string
		want  string
	}{
		"a device":                {badPointer, []string{"fault c0000005 1532:ff04"}, "1532:ff04"},
		"a USB number":            {fullStack, []string{"fault c00000fd 1532:ff02"}, "1532:ff02"},
		"in an error around it":   {wrapped, []string{"fault c0000005 1532:ff04"}, "1532:ff04"},
		"others write after it":   {badPointer, []string{"half a line", "fault c0000005 1532:ff04", "a line"}, "1532:ff04"},
		"the same line twice":     {secondPanic, []string{"fault c0000409 1532:ff04", "a panic", "fault c0000409 1532:ff04"}, "1532:ff04"},
		"another fault before it": {badPointer, []string{"fault c0000409 1532:ff03", "fault c0000005 1532:ff04"}, "1532:ff04"},
		"another fault after it":  {badPointer, []string{"fault c0000005 1532:ff04", "fault c0000409 1532:ff03"}, "1532:ff04"},
		"two at the same moment":  {badPointer, []string{"fault c0000005 1532:ff03", "fault c0000005 1532:ff12"}, "1532:ff12"},
		"no line":                 {badPointer, nil, ""},
		"another exit code":       {badPointer, []string{"fault c00000fd 1532:ff04"}, ""},
		"ended by somebody else":  {exited(1), []string{"fault c0000005 1532:ff04"}, ""},
		"ended well":              {nil, []string{"fault c0000005 1532:ff04"}, ""},
		"an error without a code": {errors.New("no"), []string{"fault c0000005 1532:ff04"}, ""},
		"no name":                 {badPointer, []string{"fault c0000005 "}, ""},
		"a unit":                  {badPointer, []string{"fault c0000005 u3"}, ""},
		"a short number":          {badPointer, []string{"fault c0000005 1532:f04"}, ""},
		"a number with a capital": {badPointer, []string{"fault c0000005 1532:FF02"}, ""},
		"a code with a capital":   {badPointer, []string{"fault C0000005 1532:ff04"}, ""},
		"something in front":      {badPointer, []string{"a fault c0000005 1532:ff04"}, ""},
		"something behind it":     {badPointer, []string{"fault c0000005 1532:ff04 1532:ff03"}, ""},
	} {
		p := inPlay(t)
		p.goesDown(c.exit, c.lines...)
		var want []string
		if c.want != "" {
			want = []string{c.want}
		}
		if got := p.blamed(); !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
}

func TestTheBlameComesRightBeforeTheEndIsTold(t *testing.T) {
	p := inPlay(t)
	p.goesDown(badPointer, "fault c0000005 1532:ff04")
	p.want("a fault", "release u4", "now stopping", "end", "device silent", "free", "blamed 1532:ff04", "now stopped")
}

func TestALineThatIsReadAfterTheEndStillCounts(t *testing.T) {
	p := inPlay(t)
	p.happens(outputEnded{inRun{p.run}, errEnded})
	p.passes(lastWords)
	p.happens(processEnded{inRun{p.run}, badPointer})
	p.writesError("fault c0000005 1532:ff04")
	p.happens(processFreed{inRun{p.run}})
	if got := p.blamed(); !slices.Equal(got, []string{"1532:ff04"}) {
		t.Errorf("%q", got)
	}
}

func TestNobodyIsBlamedForAnEndThatWasAskedFor(t *testing.T) {
	const line = "fault c0000005 1532:ff04"
	p := inPlay(t)
	p.stops(time.Minute)
	p.goesDown(badPointer, line)
	if got := p.blamed(); got != nil {
		t.Errorf("a stop before it: %q", got)
	}
	p = inPlay(t)
	p.happens(outputEnded{inRun{p.run}, errEnded})
	p.stops(time.Minute)
	p.goesDown(badPointer, line)
	if got := p.blamed(); got != nil {
		t.Errorf("a stop during it: %q", got)
	}
	p = inPlay(t)
	p.endedAt(time.Minute)
	p.goesDown(badPointer, line)
	if got := p.blamed(); got != nil {
		t.Errorf("it hangs: %q", got)
	}
}

func TestALineOfAnEarlierProgramBlamesNobody(t *testing.T) {
	p := inPlay(t)
	p.writesError("fault c0000005 1532:ff04")
	p.startsAgain()
	p.did = nil
	p.goesDown(badPointer)
	if got := p.blamed(); got != nil {
		t.Errorf("%q", got)
	}
}

func (p *play) skipIn(name callName) []string {
	p.Helper()
	for _, l := range slices.Backward(p.lines) {
		if m, ok := l.m.(call); ok && m.name == name {
			return reflect.ValueOf(m.args).FieldByName("Skip").Interface().([]string)
		}
	}
	p.Fatalf("no %s was sent", name)
	return nil
}

func TestWhatIsSkippedIsInEachListAndInTheNextHello(t *testing.T) {
	p := inPlay(t)
	p.happens(listAsked{})
	if got := p.skipIn("devices_changed"); got != nil {
		t.Errorf("nothing was asked: %q", got)
	}
	two := []string{"1532:ff01", "1532:ff02"}
	p.happens(skipAsked{two})
	p.happens(listAsked{})
	if got := p.skipIn("devices_changed"); !slices.Equal(got, two) {
		t.Errorf("in a list: %q", got)
	}
	p.startsAgain()
	if got := p.skipIn("hello"); !slices.Equal(got, two) {
		t.Errorf("in the next hello: %q", got)
	}
	p.happens(skipAsked{nil})
	p.happens(listAsked{})
	if got := p.skipIn("devices_changed"); got != nil {
		t.Errorf("and not anymore: %q", got)
	}
}

func TestAgainStartsTheCountAnewAlsoWhileItWaits(t *testing.T) {
	p := inPlay(t)
	for n := range 10 {
		p.goesDown(badPointer)
		if p.c.life != waits {
			t.Fatalf("after %d ends it is %v", n+1, p.c.life)
		}
		p.happens(againAsked{})
		p.happens(fileChecked{inRun{p.run}})
		p.runs()
	}
	for range len(restartAfter) {
		p.goesDown(badPointer)
		p.passes(time.Minute)
		p.happens(fileChecked{inRun{p.run}})
		p.runs()
	}
	p.goesDown(badPointer)
	if p.c.life != off {
		t.Errorf("without another try it is %v", p.c.life)
	}
}

func TestThePretendProgramNamesTheDeviceThatEndsIt(t *testing.T) {
	for _, words := range []string{
		"overflows keyboard",
		"panics_twice keyboard",
		"list_overflows keyboard",
	} {
		w := pretend(t, "mouse", "keyboard")
		for _, unit := range []Unit{"u1", "u2"} {
			w.waits("found", func(e Event) bool { return e.Name == EventFound && e.Unit == unit })
			i, err := w.p.Use(Place{1, unit}, nil)
			if err != nil {
				t.Fatal(err)
			}
			until(t, words+": both are ready", func() bool { return i.Status().State == StateReady })
			if unit == "u2" {
				io.WriteString(w.in, "pretend "+words+"\n")
				go i.Apply(context.Background(), Wanted{Rev: 1, Parts: []PartWanted{LightingWanted{Part: PartLighting, Zones: []ZoneWanted{}}}})
			}
		}
		w.p.DevicesChanged()
		select {
		case got := <-w.blamed:
			if want := "1532:ff02"; got != want {
				t.Errorf("%s: %q, want %q", words, got, want)
			}
		case <-time.After(plenty):
			t.Fatalf("%s: nobody is named", words)
		}
		if !w.p.Stop(WhyQuit, plenty) || !w.p.Close() {
			t.Error("it still runs")
		}
		if len(w.blamed) > 0 {
			t.Errorf("%s: named again: %q", words, <-w.blamed)
		}
	}
}
