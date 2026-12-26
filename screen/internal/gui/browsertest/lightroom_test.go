// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"fmt"
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests, TestEverySettingOfWaveShows, TestEffectCardOfAWaveOnSelectedKeys, TestSaveBarTakesNothingFromTheCards, TestLengthOfWaveWhileItIsDragged)
}

const lengthOfWave = ".ldetail .lfld:last-child .brange"

func (p *page) scrollsBy(card string) float64 {
	p.t.Helper()
	var more float64
	p.js(`(function (n) { return getComputedStyle(n).overflowY === "auto" ? n.scrollHeight - n.clientHeight : -1; }(document.querySelector(`+text(p.t, "#main "+card)+`)))`, &more)
	return more
}

func (p *page) sizeOf(selector string) [2]float64 {
	p.t.Helper()
	is := p.side(selector)
	return [2]float64{is.Right - is.Left, is.Bottom - is.Top}
}

func (p *page) waveOf(t *testing.T) {
	t.Helper()
	p.visitTab("kb7", "lighting")
	clicking(advancedView, layer(4)+" .lpart-name")(p)
	var label string
	p.js(`document.querySelector(`+text(t, lengthOfWave)+`).getAttribute("aria-label")`, &label)
	same(t, "the last setting", label, "Length")
}

func TestEverySettingOfWaveShows(t *testing.T) {
	alongside(t)
	for _, theme := range themes {
		for _, size := range []struct{ width, height int }{{1150, 950}, {1150, 1060}, {1920, 1060}} {
			t.Run(fmt.Sprint(theme, " ", size.width, "x", size.height), func(t *testing.T) {
				t.Parallel()
				p := open(t, screen{theme: theme, width: size.width, height: size.height})
				p.waveOf(t)
				picture := p.sizeOf(".lcanvas")
				same(t, "how far the card of Wave scrolls", p.scrollsBy(".ldetail"), 0.0)
				p.nudge(".lbright .brange")
				p.forward(time.Second)
				p.bar("after a change", "You have unsaved changes in Lighting. / Save / Discard")
				same(t, "how far the card of Wave scrolls while the save bar shows", p.scrollsBy(".ldetail"), 0.0)
				same(t, "the picture while the save bar shows", p.sizeOf(".lcanvas"), picture)
				p.middle(lengthOfWave)
				p.clearOfTheBar("Length", lengthOfWave)
				clicking(saveButton)(p)
				same(t, "the picture after the save", p.sizeOf(".lcanvas"), picture)
			})
		}
	}
}

func TestEffectCardOfAWaveOnSelectedKeys(t *testing.T) {
	onKeys := object{"deviceLight": object{"light": object{"fps": 0, "layers": []object{{
		"effect": "wave", "enabled": true, "keys": []string{"W", "A", "S", "D"}, "leds": []int{30, 43, 44, 45},
		"settings": object{"colors": []string{"#00AAFF", "#7A3DFF", "#FF3D9A"}},
	}}}}}
	alongside(t)
	for _, theme := range themes {
		t.Run(theme, func(t *testing.T) {
			t.Parallel()
			p := open(t, screen{theme: theme, width: 1150, height: 950, setup: onKeys})
			p.visitTab("kb7", "lighting")
			clicking(advancedView, layer(1)+" .lpart-name")(p)
			same(t, "the keys", p.say(".leffect .lkeys"), "W / A / S / D")
			same(t, "how far the Effect card scrolls", p.scrollsBy(".leffect"), 0.0)
			p.nudge(".lbright .brange")
			p.forward(time.Second)
			same(t, "how far the Effect card scrolls while the save bar shows", p.scrollsBy(".leffect"), 0.0)
			if *pictures != "" {
				p.picture(t, "effect-"+theme)
			}
		})
	}
}

func TestSaveBarTakesNothingFromTheCards(t *testing.T) {
	p := open(t, screen{width: 1150, height: 950})
	p.visitTab("kb7", "lighting")
	clicking(advancedView)(p)
	before := map[int][2]float64{}
	for n := 1; n <= 4; n++ {
		clicking(layer(n) + " .lpart-name")(p)
		before[n] = [2]float64{p.scrollsBy(".ldetail"), p.scrollsBy(".llayers")}
	}
	p.nudge(".lbright .brange")
	p.forward(time.Second)
	for n := 1; n <= 4; n++ {
		clicking(layer(n) + " .lpart-name")(p)
		same(t, fmt.Sprintf("how far the cards scroll with layer %d while the save bar shows", n), [2]float64{p.scrollsBy(".ldetail"), p.scrollsBy(".llayers")}, before[n])
	}
}

func TestLengthOfWaveWhileItIsDragged(t *testing.T) {
	for _, height := range []int{950, 1060} {
		p := open(t, screen{width: 1150, height: height})
		p.waveOf(t)
		p.drag(lengthOfWave, 30, still)
		p.forward(time.Second)
		p.bar("after the drag", "You have unsaved changes in Lighting. / Save / Discard")
		p.clearOfTheBar(fmt.Sprint("Length in ", height, " px"), lengthOfWave)
	}
}
