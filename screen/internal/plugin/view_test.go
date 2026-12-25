// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

const helloWithView = `{"hello":{"protocol":1,"view":true,"values":[{"id":"speed"},{"id":"fuel"},{"id":"hull"}]}}`

func shows(ids ...string) []layout.PluginValue {
	var out []layout.PluginValue
	for _, id := range ids {
		out = append(out, layout.PluginValue{Plugin: "lim", Value: id, Text: "{value}"})
	}
	return out
}

func sentNow(p *plug) []string {
	var out []string
	for {
		select {
		case b := <-p.out:
			out = append(out, string(b))
		default:
			return out
		}
	}
}

func view(values string) string { return `{"view":{"values":{` + values + `}}}` + "\n" }

func wantSent(t *testing.T, p *plug, when string, want ...string) {
	t.Helper()
	if got := sentNow(p); !slices.Equal(got, want) {
		t.Errorf("%s: sent %q, want %q", when, got, want)
	}
}

func viewTest(t *testing.T, f func(t *testing.T, m *Manager, p *plug)) {
	synctest.Test(t, func(t *testing.T) {
		m, p, _ := helloPlug(t)
		p.out = make(chan []byte, outQueue)
		f(t, m, p)
		m.Close()
	})
}

func TestAPluginThatAsksIsToldWhatIsInView(t *testing.T) {
	viewTest(t, func(t *testing.T, m *Manager, p *plug) {
		m.View("pad", shows("speed", "speed", "nothing"), 2)
		wantSent(t, p, "before its hello")
		handled(t, m, p, helloWithView)
		wantSent(t, p, "after its hello", view(`"speed":2`))
		time.Sleep(time.Second)
		m.View("panel", shows("speed", "hull"), 10)
		wantSent(t, p, "with a second device", view(`"hull":10,"speed":10`))
		time.Sleep(time.Second)
		m.View("panel", shows("hull", "speed"), 10)
		wantSent(t, p, "with nothing new")
		m.View("panel", nil, 10)
		wantSent(t, p, "without the second device", view(`"speed":2`))
		time.Sleep(time.Second)
		m.View("pad", nil, 2)
		wantSent(t, p, "with nothing in view", view(""))
		time.Sleep(time.Second)
		handled(t, m, p, helloWithView)
		wantSent(t, p, "after a second hello", view(""))
	})
}

func TestTheRateIsFromOneToTen(t *testing.T) {
	viewTest(t, func(t *testing.T, m *Manager, p *plug) {
		handled(t, m, p, helloWithView)
		sentNow(p)
		time.Sleep(time.Second)
		m.View("pad", shows("speed"), 0)
		wantSent(t, p, "below 1", view(`"speed":1`))
		time.Sleep(time.Second)
		m.View("pad", shows("speed"), 60)
		wantSent(t, p, "above 10", view(`"speed":10`))
	})
}

func TestAPluginThatDoesNotAskIsNotTold(t *testing.T) {
	viewTest(t, func(t *testing.T, m *Manager, p *plug) {
		handled(t, m, p, helloOfToday)
		m.View("pad", shows("shields"), 2)
		time.Sleep(time.Second)
		wantSent(t, p, "without view in its hello")
		handled(t, m, p, `{"hello":{"protocol":1,"view":"yes","values":[{"id":"shields"}]}}`)
		time.Sleep(time.Second)
		wantSent(t, p, "with a view that is not true or false")
	})
}

func TestQuickChangesOfTheViewWait(t *testing.T) {
	viewTest(t, func(t *testing.T, m *Manager, p *plug) {
		handled(t, m, p, helloWithView)
		wantSent(t, p, "at first", view(""))
		time.Sleep(time.Second)
		m.View("pad", shows("speed"), 2)
		m.View("pad", shows("fuel"), 2)
		m.View("pad", shows("hull"), 2)
		wantSent(t, p, "at once", view(`"speed":2`))
		time.Sleep(viewGap - time.Millisecond)
		wantSent(t, p, "too soon")
		time.Sleep(2 * time.Millisecond)
		wantSent(t, p, "after the wait", view(`"hull":2`))
		time.Sleep(time.Second)
		wantSent(t, p, "later")
	})
}

func TestAFullQueueGetsTheNewestViewLater(t *testing.T) {
	viewTest(t, func(t *testing.T, m *Manager, p *plug) {
		handled(t, m, p, helloWithView)
		sentNow(p)
		time.Sleep(time.Second)
		for range outQueue {
			m.Press("lim", "speed", "displaypad/Desktop/0", true)
		}
		m.View("pad", shows("speed"), 2)
		m.View("pad", shows("fuel"), 2)
		time.Sleep(2750 * time.Millisecond)
		if n := len(sentNow(p)); n != outQueue {
			t.Fatalf("%d messages in the queue, want %d", n, outQueue)
		}
		time.Sleep(viewGap)
		wantSent(t, p, "with room again", view(`"fuel":2`))
	})
}

func TestNoViewForARunThatEnded(t *testing.T) {
	viewTest(t, func(t *testing.T, m *Manager, p *plug) {
		handled(t, m, p, helloWithView)
		out := p.out
		m.View("pad", shows("speed"), 2)
		sentNow(p)
		m.end(p, out)
		m.View("pad", shows("fuel"), 2)
		time.Sleep(time.Second)
		p.out = make(chan []byte, outQueue)
		p.greeted = false
		m.View("pad", shows("speed"), 2)
		time.Sleep(time.Second)
		wantSent(t, p, "before the hello of the next run")
		handled(t, m, p, helloWithView)
		wantSent(t, p, "after the hello of the next run", view(`"speed":2`))
	})
}
