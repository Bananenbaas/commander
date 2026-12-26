// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
)

func init() {
	comparedTests = append(comparedTests,
		TestDangerousActionHasToBeHeld, TestTimesOfADangerousAction, TestDangerousStepBesideAChoice, TestSwitchHoldingOff, TestQuestionThatIsNotAnswered, TestHoldingOffForSeveralSteps,
		TestDangerousChoiceOfASet, TestCancelAfterHoldingOff, TestHoldingOffOnAnotherPlace, TestActionThatBecomesDangerous, TestQuestionThatChanges, TestDangerousButtonFromItsFile,
		TestTimeOfAButtonWithoutAHold, TestDangerousButtonThatOnlyChangesItsText, TestDangerousActionOfAPluginThatIsOff, TestHoldingOffChangedOutside, TestHoldingOffThatFails, TestDangerousLinesInTheMenu,
		TestWhenItRunsStaysInView, TestDangerForAScreenReader, TestDangerInAContrastTheme, TestLayoutOfDanger,
	)
}

const (
	heldFor   = "When you press it, After you hold it now / "
	atOnce    = "When you press it now, After you hold it / "
	askDanger = ".bdanger"
	yesDanger = `[data-key="pop:holdoff"]`
	popupWarn = ".bdoes > .bwarned"
	cardWarn  = ".bcard:nth-of-type(2) .bwarned"
	runsHeld  = "When to run: After you hold it for 1.5 s"
	ejectOff  = "One press runs Eject. Holding is off."
	askEject  = askOff + "One press then runs Eject. You can lose your ship. / Turn off holding"
	askOff    = "Turn off holding for this button? / "
)

var warnings = map[string]string{"eject": "You can lose your ship.", "self_destruct": "This destroys your ship."}

func riskyPlugin() object {
	p := thePlugin()
	actions := []object{}
	for _, e := range p["actions"].([]object) {
		if says := warnings[e["id"].(string)]; says != "" {
			e = with(e, "warning", says)
		}
		actions = append(actions, e)
	}
	siren := func(choice string) object {
		return object{"id": idOf("siren " + choice), "name": "Siren: " + strings.ToLower(choice), "group": "Ship", "set": "Siren", "choice": choice}
	}
	return with(p, "actions", append(actions, siren("On"), with(siren("Blast"), "confirm", true)))
}

func runsAction(ids ...string) object {
	steps := []object{}
	for _, id := range ids {
		steps = append(steps, object{"plugin": "sc", "action": id})
	}
	return object{"steps": steps}
}

func offFor(position int, ids ...string) object {
	return object{"page": 1, "position": position, "actions": runsAction(ids...)["steps"]}
}

func ejectAtOnce() object { return with(runsAction("eject"), "confirmOff", offFor(0, "eject")) }

func onDanger(t *testing.T, c onDevice, more object) *page {
	t.Helper()
	setup := withPlugins(riskyPlugin(), smallPlugin())
	setup["deviceProfile."+c.page] = aProfile("v1", aButton(0, "Lights", more))["change"]
	p := open(t, screen{width: 1150, height: 950, setup: setup})
	p.js(keepWork, nil)
	p.visitTab(c.page, c.tab)
	return p
}

func dangerOnThePad(t *testing.T, more object) *page {
	t.Helper()
	p := onDanger(t, bothDevices["DisplayPad"], more)
	clicking(at(0), changeDoes)(p)
	return p
}

func (p *page) runsNow() string { p.t.Helper(); return p.whenItRuns() + " / " + p.say(".bslide") }

func (p *page) addAction(group, id string) {
	p.t.Helper()
	clicking(addStep, scGroup(group), scLine(id))(p)
}

func TestDangerousActionHasToBeHeld(t *testing.T) {
	each(t, bothDevices, func(t *testing.T, c onDevice) {
		p := onDanger(t, c, nil)
		clicking(at(8), popupNext, popupNext, scGroup("Danger zone"), scLine("eject"))(p)
		same(t, "when it runs", p.runsNow(), heldFor+"1.5 s")
		p.focus("after the choice", "pop:action:0")
		p.fromNow()
		clicking(popupSave)(p)
		p.popupOpen("after Save", false)
		p.savedButton(8, object{"confirmMs": 1500, "hold": false, "confirmOff": nil})
		same(t, "the card", p.lines(secondCard), []string{"Plugin action: Eject", runsHeld})
		same(t, "the line under it", p.say(cardWarn), "")
	})
}

func TestTimesOfADangerousAction(t *testing.T) {
	p := dangerOnThePad(t, nil)
	var start int64
	p.js("CommanderDanger.START_MS", &start)
	same(t, "the time the window starts with", start, action.DangerHold.Milliseconds())
	p.addAction("Danger zone", "eject")
	p.setFocus(holdFor)
	p.press("Home", 0)
	same(t, "the shortest time", p.runsNow(), heldFor+"1.0 s")
	same(t, "the start of the slider", p.attribute(holdFor, "min"), fmt.Sprint(action.MinDangerHold.Seconds()))
	p.press("End", 0)
	same(t, "the longest time", p.runsNow(), heldFor+"5.0 s")
	clicking(ofStep("remove", 1))(p)
	same(t, "the time the user chose stays", p.runsNow(), "When you press it, After you hold it now, While you hold it / 5.0 s")
	same(t, "the start of the slider without it", p.attribute(holdFor, "min"), "0.2")
}

func TestDangerousStepBesideAChoice(t *testing.T) {
	keys := func(more object) object { return with(more, "steps", []object{pressing("A")}) }
	each(t, map[string]struct {
		was                 object
		before, with, after string
	}{
		"when you press":          {keys(nil), "When you press it now, After you hold it, While you hold it / ", "1.5 s", "When you press it now, After you hold it, While you hold it / "},
		"after you hold for long": {keys(object{"confirmMs": 3500}), "When you press it, After you hold it now, While you hold it / 3.5 s", "3.5 s", "When you press it, After you hold it now, While you hold it / 3.5 s"},
		"after a short hold":      {keys(object{"confirmMs": 700}), "When you press it, After you hold it now, While you hold it / 0.7 s", "1.0 s", "When you press it, After you hold it now, While you hold it / 0.7 s"},
		"while you hold":          {keys(object{"hold": true}), "When you press it, After you hold it, While you hold it now / ", "1.5 s", "When you press it now, After you hold it, While you hold it / "},
	}, func(t *testing.T, c struct {
		was                 object
		before, with, after string
	}) {
		p := dangerOnThePad(t, c.was)
		same(t, "before", p.runsNow(), c.before)
		p.addAction("Danger zone", "eject")
		same(t, "with a dangerous step", p.runsNow(), heldFor+c.with)
		clicking(ofStep("up", 1))(p)
		same(t, "with that step first", p.runsNow(), heldFor+c.with)
		clicking(ofStep("remove", 0))(p)
		same(t, "without it", p.runsNow(), c.after)
	})
	t.Run("the only step", func(t *testing.T) {
		p := dangerOnThePad(t, object{"steps": []object{}})
		clicking(scGroup("Danger zone"), scLine("eject"), ofStep("remove", 0), addable("wait"))(p)
		same(t, "another step in its place", p.runsNow(), atOnce)
	})
	t.Run("another action in its row", func(t *testing.T) {
		p := dangerOnThePad(t, runsAction("wave"))
		clicking(ofStep("action", 0), scGroup("Danger zone"), scLine("eject"))(p)
		same(t, "a dangerous one", p.runsNow(), heldFor+"1.5 s")
		clicking(ofStep("action", 0), scGroup("Danger zone"), scLine("jettison_volatile_cargo"))(p)
		same(t, "one that isn't", p.runsNow(), atOnce)
	})
}

func TestSwitchHoldingOff(t *testing.T) {
	each(t, bothDevices, func(t *testing.T, c onDevice) {
		p := onDanger(t, c, with(runsAction("eject"), "confirmMs", 1500))
		clicking(at(0), changeDoes, atPress)(p)
		same(t, "the question", p.say(askDanger), askEject)
		p.focus("at the question", "pop:back")
		same(t, "the steps under it", p.visible(stepRow), false)
		clicking(yesDanger)(p)
		same(t, "the question after the answer", p.visible(askDanger), false)
		p.focus("after the answer", "pop:when:press")
		same(t, "when it runs", p.runsNow(), atOnce)
		same(t, "the line that says so", p.say(popupWarn), ejectOff)
		p.fromNow()
		clicking(popupSave)(p)
		p.popupOpen("after Save", false)
		p.savedButton(0, object{"confirmMs": 0, "hold": false, "confirmOff": offFor(0, "eject")})
		same(t, "the card", p.lines(secondCard), []string{"Plugin action: Eject", onPress})
		same(t, "the line in the card", p.say(cardWarn), ejectOff)
		p.bar("after Save", "")

		clicking(changeDoes)(p)
		same(t, "when it runs, opened again", p.runsNow()+p.say(popupWarn), atOnce+ejectOff)
		clicking(atPress)(p)
		same(t, "no question about what is so already", p.visible(askDanger), false)
		clicking(atAfter)(p)
		same(t, "after After you hold it", p.runsNow()+p.say(popupWarn), heldFor+"1.5 s")
		clicking(atPress)(p)
		same(t, "it asks again", p.say(askDanger), askEject)
		p.press("Escape", 0)
		p.fromNow()
		clicking(popupSave)(p)
		p.savedButton(0, object{"confirmMs": 1500, "confirmOff": nil})
		same(t, "the card at the end", p.lines(secondCard)[1]+p.say(cardWarn), runsHeld)
	})
}

func TestQuestionThatIsNotAnswered(t *testing.T) {
	each(t, map[string]func(*page){
		"Back":        clicking(popupBack),
		"Escape":      func(p *page) { p.press("Escape", 0) },
		"Enter":       func(p *page) { p.press("Enter", 0) },
		"by keyboard": func(p *page) { p.setFocus(yesDanger); p.press("Escape", 0) },
	}, func(t *testing.T, leave func(*page)) {
		p := dangerOnThePad(t, with(runsAction("eject"), "confirmMs", 2500))
		p.setFocus(atPress)
		p.press("Enter", 0)
		same(t, "the question", p.say(askDanger), askEject)
		leave(p)
		same(t, "the question after that", p.visible(askDanger), false)
		p.popupOpen("after that", true)
		same(t, "when it runs", p.runsNow()+p.say(popupWarn), heldFor+"2.5 s")
		p.focus("after that", "pop:when:press")
	})
	t.Run("an Enter that is held", func(t *testing.T) {
		p := dangerOnThePad(t, with(runsAction("eject"), "confirmMs", 2500))
		p.setFocus(atPress)
		p.holdEnter()
		same(t, "the question", p.say(askDanger), askEject)
		p.focus("at the question", "pop:back")
	})
	t.Run("Back and Save", func(t *testing.T) {
		p := dangerOnThePad(t, with(runsAction("eject"), "confirmMs", 2500))
		clicking(atPress, popupBack)(p)
		p.fromNow()
		clicking(popupSave)(p)
		p.savedButton(0, object{"confirmMs": 2500, "confirmOff": nil})
		same(t, "the card", p.lines(secondCard)[1], "When to run: After you hold it for 2.5 s")
	})
	t.Run("the arrow keys", func(t *testing.T) {
		p := dangerOnThePad(t, with(runsAction("eject"), "confirmMs", 2500))
		p.setFocus(atAfter)
		p.press("ArrowLeft", 0)
		same(t, "the question", p.say(askDanger), askEject)
		p.press("Enter", 0)
		same(t, "when it runs", p.runsNow(), heldFor+"2.5 s")
	})
}

func TestHoldingOffForSeveralSteps(t *testing.T) {
	const both = "One press runs Self-destruct and Eject. Holding is off."
	p := dangerOnThePad(t, with(with(runsAction("self_destruct", "wave", "eject", "eject"), "confirmMs", 1500), "state", ""))
	clicking(atPress)(p)
	same(t, "the question", p.say(askDanger),
		"Turn off holding for this button? / One press then runs Self-destruct. This destroys your ship. / One press then runs Eject. You can lose your ship. / Turn off holding")
	clicking(yesDanger)(p)
	same(t, "the line that says so", p.runsNow()+p.say(popupWarn), atOnce+both)
	same(t, "the button", p.inWork("b.confirmOff.actions"), `[{"plugin":"sc","action":"self_destruct"},{"plugin":"sc","action":"eject"}]`)
	p.addAction("Emotes", "salute")
	same(t, "with a step that is harmless", p.runsNow()+p.say(popupWarn), atOnce+both)
	clicking(ofStep("remove", 4))(p)
	p.addAction("Danger zone", "emergency_exit")
	same(t, "with another dangerous step", p.runsNow()+p.say(popupWarn), heldFor+"1.5 s")
	same(t, "the button with another dangerous step", p.inWork("[b.confirmMs, b.confirmOff || null]"), `[1500,null]`)
	clicking(ofStep("remove", 4), atPress, yesDanger)(p)
	p.setFocus(ofStep("action", 0))
	p.forward(0)
	clicking(ofStep("remove", 0))(p)
	same(t, "without one of the two", p.runsNow()+p.say(popupWarn), atOnce+ejectOff)
	same(t, "the button without one of the two", p.inWork("b.confirmOff.actions"), `[{"plugin":"sc","action":"eject"}]`)
	p.addAction("Danger zone", "self_destruct")
	same(t, "when it comes back", p.runsNow(), heldFor+"1.5 s")
}

func TestDangerousChoiceOfASet(t *testing.T) {
	p := dangerOnThePad(t, runsAction("siren_on"))
	same(t, "a harmless choice", p.runsNow(), atOnce)
	p.setFocus(ofStep("choice", 0))
	p.press("ArrowDown", 0)
	same(t, "the dangerous choice", p.runsNow(), heldFor+"1.5 s")
	clicking(atPress)(p)
	same(t, "a question without a warning of the plugin", p.say(askDanger), "Turn off holding for this button? / One press then runs Siren: blast. / Turn off holding")
	clicking(yesDanger)(p)
	p.setFocus(ofStep("choice", 0))
	p.press("ArrowUp", 0)
	same(t, "the harmless choice again", p.runsNow()+p.say(popupWarn), atOnce)
	p.press("ArrowDown", 0)
	same(t, "the dangerous choice again", p.runsNow(), heldFor+"1.5 s")
}

func TestCancelAfterHoldingOff(t *testing.T) {
	p := dangerOnThePad(t, with(runsAction("eject"), "confirmMs", 1500))
	p.fromNow()
	clicking(atPress, yesDanger, popupCancel)(p)
	p.popupOpen("after Cancel", false)
	same(t, "the calls that save", p.savesAsked(), "")
	same(t, "the card", p.lines(secondCard)[1]+p.say(cardWarn), runsHeld)
	clicking(changeDoes)(p)
	same(t, "when it runs, opened again", p.runsNow(), heldFor+"1.5 s")
	clicking(popupCancel)(p)

	p = dangerOnThePad(t, ejectAtOnce())
	clicking(atAfter, popupCancel)(p)
	same(t, "the card after Cancel of holding", p.lines(secondCard)[1]+p.say(cardWarn), onPress+ejectOff)
}

func TestHoldingOffOnAnotherPlace(t *testing.T) {
	alongside(t)
	card := func(p *page) string { return p.lines(secondCard)[1] + p.say(cardWarn) }
	open := func(t *testing.T) *page {
		p := onDanger(t, bothDevices["DisplayPad"], ejectAtOnce())
		clicking(at(0))(p)
		same(t, "the card at first", card(p), onPress+ejectOff)
		return p
	}
	t.Run("moved", func(t *testing.T) {
		p := open(t)
		p.dragAndDrop(at(0), at(3), still)
		same(t, "the card of the moved button", card(p), runsHeld)
		clicking(changeDoes)(p)
		same(t, "when it runs", p.runsNow(), heldFor+"1.5 s")
		clicking(atPress, yesDanger)(p)
		p.fromNow()
		clicking(popupSave)(p)
		p.savedButton(3, object{"confirmMs": 0, "confirmOff": offFor(3, "eject")})
		same(t, "the card after the answer", card(p), onPress+ejectOff)
	})
	t.Run("moved and back", func(t *testing.T) {
		p := open(t)
		p.dragAndDrop(at(0), at(3), still)
		p.dragAndDrop(at(3), at(0), still)
		p.bar("back at its place", padWaits)
		same(t, "the card back at its place", card(p), runsHeld)
	})
	t.Run("copied", func(t *testing.T) {
		p := open(t)
		p.dragWith(withCtrl, at(0), at(3), still)
		same(t, "the card of the first one", card(p), onPress+ejectOff)
		clicking(at(3))(p)
		same(t, "the card of the copy", card(p), runsHeld)
		p.deleteAt(0)
		p.dragAndDrop(at(3), at(0), still)
		clicking(at(0))(p)
		same(t, "the copy in the place of the first one", card(p), runsHeld)
		p.fromNow()
		clicking(saveButton)(p)
		p.savedButton(0, object{"confirmOff": nil})
	})
	t.Run("copied to another game profile", func(t *testing.T) {
		p := onDanger(t, bothDevices["KB7"], ejectAtOnce())
		p.dragWith(withCtrl, at(0), keyed("profile:0"), still)
		same(t, "the card of the copy", card(p), runsHeld)
	})
}

func (p *page) pluginsAre(plugins ...object) {
	p.t.Helper()
	p.js(`(function (id) {
		chrome.webview.addEventListener("message", function (e) {
			var m = JSON.parse(e.data);
			if (m.id === id && m.result) {
				standIn.emit("state", Object.assign(m.result, { plugins: `+text(p.t, plugins)+` }));
				id = 0;
			}
		});
		chrome.webview.postMessage(JSON.stringify({ id: id, call: "state" }));
	}(900000 + standIn.calls.length)), 0`, nil)
	p.forward(time.Second + ms(10))
}

func TestActionThatBecomesDangerous(t *testing.T) {
	p := onDanger(t, bothDevices["DisplayPad"], runsAction("jettison_volatile_cargo"))
	clicking(at(0))(p)
	same(t, "the card", p.lines(secondCard)[1], onPress)
	later := riskyPlugin()
	for _, e := range later["actions"].([]object) {
		if e["id"] == "jettison_volatile_cargo" {
			e["confirm"] = true
		}
	}
	clicking(changeDoes)(p)
	p.pluginsAre(later, smallPlugin())
	same(t, "in the open popup", p.runsNow(), heldFor+"1.5 s")
	p.focus("in the open popup", "pop:action:0")
	clicking(atPress, yesDanger)(p)
	same(t, "after the answer", p.runsNow()+p.say(popupWarn), atOnce+"One press runs Jettison volatile cargo. Holding is off.")
	clicking(popupCancel)(p)
	same(t, "the card after that", p.lines(secondCard)[1]+p.say(cardWarn), runsHeld)
	p.pluginsAre(riskyPlugin(), smallPlugin())
	same(t, "the card with the first list", p.lines(secondCard)[1], onPress)
	p.pluginsAre(later, smallPlugin())
	same(t, "the card follows the plugin", p.lines(secondCard)[1], runsHeld)
}

func TestQuestionThatChanges(t *testing.T) {
	p := dangerOnThePad(t, with(runsAction("eject", "wave"), "confirmMs", 1500))
	clicking(atPress)(p)
	more := riskyPlugin()
	for _, e := range more["actions"].([]object) {
		if e["id"] == "wave" {
			e["confirm"], e["warning"] = true, "Everyone sees you."
		}
	}
	p.pluginsAre(more, smallPlugin())
	same(t, "the question", p.say(askDanger),
		"Turn off holding for this button? / One press then runs Eject. You can lose your ship. / One press then runs Wave. Everyone sees you. / Turn off holding")
	p.focus("after the change", "pop:back")
	clicking(yesDanger)(p)
	same(t, "the button", p.inWork("b.confirmOff.actions"), `[{"plugin":"sc","action":"eject"},{"plugin":"sc","action":"wave"}]`)

	p = dangerOnThePad(t, with(runsAction("eject", "wave"), "confirmMs", 1500))
	clicking(atPress)(p)
	p.js(`testCtx.plugins = function () { return `+text(t, []object{more})+`; }, document.querySelector('[data-key="pop:holdoff"]').click()`, nil)
	same(t, "a yes to an older question", p.visible(askDanger), true)
	same(t, "the button after that", p.inWork("[b.confirmMs, b.confirmOff || null]"), `[1500,null]`)
}

func TestDangerousButtonFromItsFile(t *testing.T) {
	each(t, map[string]struct {
		button     object
		card, runs string
	}{
		"without a hold":            {runsAction("eject"), runsHeld, heldFor + "1.5 s"},
		"with a short hold":         {with(runsAction("eject"), "confirmMs", 500), "When to run: After you hold it for 1 s", heldFor + "1.0 s"},
		"with a long hold":          {with(runsAction("wave", "eject"), "confirmMs", 1250), "When to run: After you hold it for 1.25 s", heldFor + "1.25 s"},
		"holding off":               {ejectAtOnce(), onPress + ejectOff, atOnce},
		"holding off for one":       {with(runsAction("eject", "self_destruct"), "confirmOff", offFor(0, "eject")), runsHeld, heldFor + "1.5 s"},
		"holding off elsewhere":     {with(runsAction("eject"), "confirmOff", offFor(4, "eject")), runsHeld, heldFor + "1.5 s"},
		"holding off and a hold":    {with(ejectAtOnce(), "confirmMs", 2000), "When to run: After you hold it for 2 s", heldFor + "2.0 s"},
		"off for a harmless action": {with(runsAction("wave"), "confirmOff", offFor(0, "wave")), onPress + "One press runs Wave. Holding is off.", atOnce},
		"without a dangerous one":   {with(runsAction("wave"), "confirmMs", 500), "When to run: After you hold it for 0.5 s", heldFor + "0.5 s"},
	}, func(t *testing.T, c struct {
		button     object
		card, runs string
	}) {
		p := onDanger(t, bothDevices["DisplayPad"], c.button)
		clicking(at(0))(p)
		lines := p.lines(secondCard)
		same(t, "the card", lines[len(lines)-1]+p.say(cardWarn), c.card)
		clicking(changeDoes)(p)
		same(t, "the popup", p.runsNow(), c.runs)
	})
}

func TestTimeOfAButtonWithoutAHold(t *testing.T) {
	p := dangerOnThePad(t, runsAction("eject"))
	p.setFocus(holdFor)
	p.press("End", 0)
	same(t, "the time after a move", p.runsNow(), heldFor+"5.0 s")
	p.fromNow()
	clicking(popupSave)(p)
	p.savedButton(0, object{"confirmMs": 5000, "confirmOff": nil})
	same(t, "the card", p.lines(secondCard)[1], "When to run: After you hold it for 5 s")
}

func TestDangerousButtonThatOnlyChangesItsText(t *testing.T) {
	each(t, map[string]object{
		"without a hold":         runsAction("eject"),
		"with a short hold":      with(runsAction("eject"), "confirmMs", 500),
		"holding off":            ejectAtOnce(),
		"holding off for one":    with(runsAction("eject", "self_destruct"), "confirmOff", offFor(0, "eject")),
		"holding off, gone":      {"steps": []object{{"plugin": "gone", "action": "x"}}, "confirmOff": object{"page": 1, "position": 0, "actions": []object{{"plugin": "gone", "action": "x"}}}},
		"nothing to be held for": with(runsAction("wave"), "confirmMs", 500),
	}, func(t *testing.T, button object) {
		p := onDanger(t, bothDevices["DisplayPad"], button)
		clicking(at(0), changeShows, kindText)(p)
		p.write(popupText, "X")
		p.fromNow()
		clicking(popupSave)(p)
		want := object{"title": "LightsX", "confirmMs": 0, "steps": button["steps"], "confirmOff": button["confirmOff"]}
		if held, ok := button["confirmMs"]; ok {
			want["confirmMs"] = held
		}
		p.savedButton(0, want)
	})
}

func TestDangerousActionOfAPluginThatIsOff(t *testing.T) {
	unread := with(switchedOff(aPlugin("sc", "SC Link (unofficial)", []object{}, []object{})), "held", []string{"eject"})
	every := with(unread, "held", []string{"*"})
	each(t, map[string]struct {
		plugin object
		runs   string
		asks   string
	}{
		"off":                       {switchedOff(riskyPlugin()), heldFor + "1.5 s", askEject},
		"off since the start":       {unread, heldFor + "1.5 s", "Turn off holding for this button? / One press then runs eject. / Turn off holding"},
		"every action has to be":    {every, heldFor + "1.5 s", "Turn off holding for this button? / One press then runs eject. / Turn off holding"},
		"another one was dangerous": {with(unread, "held", []string{"exit"}), atOnce, ""},
	}, func(t *testing.T, c struct {
		plugin object
		runs   string
		asks   string
	}) {
		p := onThePad(t, screen{setup: withPlugins(c.plugin)}, runsAction("eject"))
		clicking(at(0), changeDoes)(p)
		same(t, "when it runs", p.runsNow(), c.runs)
		clicking(atPress)(p)
		same(t, "the question", p.say(askDanger), c.asks)
	})
}

func TestHoldingOffChangedOutside(t *testing.T) {
	alongside(t)
	file := func(version string, more object) object { return aProfile(version, aButton(0, "Lights", more)) }
	t.Run("switched off in the file", func(t *testing.T) {
		p := onDanger(t, bothDevices["DisplayPad"], with(runsAction("eject"), "confirmMs", 1500))
		clicking(at(0))(p)
		for range 2 {
			p.next("deviceProfile", file("v2", ejectAtOnce()))
		}
		p.wake()
		same(t, "the card", p.lines(secondCard)[1]+p.say(cardWarn), onPress+ejectOff)
	})
	t.Run("while the popup is open", func(t *testing.T) {
		p := dangerOnThePad(t, ejectAtOnce())
		for range 2 {
			p.next("deviceProfile", file("v2", with(runsAction("eject"), "confirmMs", 1500)))
		}
		p.wake()
		same(t, "the popup keeps what it shows", p.runsNow()+p.say(popupWarn), atOnce+ejectOff)
		clicking(ofStep("remove", 0), addable("wait"))(p)
		p.fromNow()
		clicking(popupSave)(p)
		same(t, "the line in the foot", p.footSays(), outsideInPopup)
		same(t, "the calls that save", p.savesAsked(), "")
	})
}

func TestHoldingOffThatFails(t *testing.T) {
	alongside(t)
	const notOff = "Could not turn off holding. You still have to hold the button."
	held := with(runsAction("eject"), "confirmMs", 1500)
	t.Run("the save", func(t *testing.T) {
		p := dangerOnThePad(t, held)
		clicking(atPress, yesDanger)(p)
		p.next("saveDeviceProfile", object{"error": "saveDeviceProfile: The drive is full."})
		clicking(popupSave)(p)
		p.popupOpen("after the failure", true)
		same(t, "the foot", p.footSays(), "Could not save. The drive is full.")
		same(t, "what was chosen stays", p.runsNow()+p.say(popupWarn), atOnce+ejectOff)
		clicking(popupCancel)(p)
		same(t, "the card", p.lines(secondCard)[1]+p.say(cardWarn), runsHeld)
	})
	t.Run("Commander keeps holding on", func(t *testing.T) {
		p := dangerOnThePad(t, held)
		clicking(atPress, yesDanger)(p)
		p.next("deviceProfile", aProfile("s1", aButton(0, "Lights", runsAction("eject"))))
		clicking(popupSave)(p)
		p.popupOpen("after Save", false)
		same(t, "the card", p.lines(secondCard)[1]+p.say(cardWarn), runsHeld)
		same(t, "the line in the card", p.say(secondCard+" .error"), notOff)
		same(t, "the places with a mark", p.flagged(), "place:0")
		clicking(changeDoes)(p)
		same(t, "when it runs", p.runsNow(), heldFor+"1.5 s")
		clicking(popupCancel)(p)
		clicking(changeShows, lookStep)(p)
		p.write(onlyText, "X")
		clicking(popupSave)(p)
		same(t, "the line after the next save", p.say(secondCard+" .error")+p.flagged(), "")
	})
}

func TestDangerousLinesInTheMenu(t *testing.T) {
	signs := func(p *page) (n int) {
		t.Helper()
		p.js(`document.querySelectorAll(".bfind [role=option] svg.bfind-warning").length`, &n)
		return n
	}
	p := dangerOnThePad(t, runsAction("wave"))
	clicking(addStep, scGroup("Ship"))(p)
	all := p.offers()
	same(t, "a set with one dangerous choice", all[len(all)-1], "Siren | On, Blast \u00b7 Runs after you hold the button")
	p.searchFor("siren on")
	same(t, "its harmless choice", p.offers()[0], "Siren | On now")
	same(t, "the signs at it", signs(p), 0)
	p.searchFor("siren blast")
	same(t, "its dangerous choice", p.offers()[0], "Siren | Blast \u00b7 Runs after you hold the button now")
	same(t, "the signs at it", signs(p), 1)
	p.press("Enter", 0)
	same(t, "when it runs", p.runsNow(), heldFor+"1.5 s")
}

func TestWhenItRunsStaysInView(t *testing.T) {
	p := dangerOnThePad(t, with(runsAction("doors_open", "eject", "self_destruct"), "confirmMs", 1500))
	for _, size := range []struct{ width, height int }{{1150, 950}, {900, 600}} {
		p.resize(size.width, size.height)
		clicking(atPress, yesDanger)(p)
		box, room := p.side(atPress), p.side(".bpop-body")
		if room.Bottom-box.Bottom < 8 {
			t.Errorf("at %d the choice ends %.1f px above the foot", size.width, room.Bottom-box.Bottom)
		}
		clicking(atAfter)(p)
	}
}

func TestDangerForAScreenReader(t *testing.T) {
	p := dangerOnThePad(t, with(runsAction("eject"), "confirmMs", 1500))
	clicking(atPress)(p)
	var said []string
	p.js(`(function (back, ask) {
		return [back.getAttribute("aria-describedby").split(" ").map(function (id) { return document.getElementById(id).textContent; }).join(" / "), ask.getAttribute("role"), document.getElementById(ask.getAttribute("aria-labelledby")).textContent, ask.querySelector("h2") ? "h2" : ""];
	}(document.activeElement, document.querySelector(".bdanger")))`, &said)
	same(t, "what is said with Back", said, []string{"Turn off holding for this button? / One press then runs Eject. You can lose your ship.", "group", "Turn off holding for this button?", "h2"})
	clicking(yesDanger)(p)
	same(t, "the line in the popup is said", p.attribute(popupWarn, "role"), "status")
	clicking(atAfter, atPress, popupBack)(p)
	var left bool
	p.js(`document.querySelector('[data-key="pop:back"]').hasAttribute("aria-describedby")`, &left)
	same(t, "Back after the question", left, false)
}

func TestDangerInAContrastTheme(t *testing.T) {
	p := dangerOnThePad(t, ejectAtOnce())
	p.do("Emulation.setEmulatedMedia", object{"features": []object{{"name": "forced-colors", "value": "active"}, {"name": "prefers-reduced-motion", "value": "reduce"}}})
	p.forward(0)
	same(t, "the sign", p.visible(popupWarn+" > svg"), true)
	var lines []string
	p.js(`["press", "after"].map(function (k) { return getComputedStyle(document.querySelector('[data-key="pop:when:' + k + '"]')).outlineStyle; })`, &lines)
	same(t, "the frame of the choices", lines, []string{"solid", "none"})
	if *pictures != "" {
		p.picture(t, "danger contrast theme")
	}
}

func TestLayoutOfDanger(t *testing.T) {
	alongside(t)
	long := strings.TrimSpace(strings.Repeat("Quantumspoolup ", 4))
	entry := func(name string) object {
		return object{"id": idOf(name), "name": name, "group": "G", "confirm": true, "warning": strings.TrimSpace(strings.Repeat("You can lose your ship and everything in it. ", 5))[:200]}
	}
	longOne := aPlugin("sc", "Long", []object{}, []object{entry(long), entry(long + " two")})
	longSteps := runsAction(idOf(long), idOf(long+" two"))
	all := []object{riskyPlugin(), smallPlugin()}
	type state struct {
		plugins []object
		button  object
		do      func(*page)
	}
	cases := map[string]state{
		"held":          {all, with(runsAction("eject"), "confirmMs", 1500), clicking(changeDoes)},
		"question":      {all, with(runsAction("eject"), "confirmMs", 1500), clicking(changeDoes, atPress)},
		"question two":  {all, with(runsAction("eject", "self_destruct"), "confirmMs", 1500), clicking(changeDoes, atPress)},
		"question long": {[]object{longOne}, with(longSteps, "confirmMs", 1500), clicking(changeDoes, atPress)},
		"off":           {all, ejectAtOnce(), clicking(changeDoes)},
		"off two":       {all, with(runsAction("eject", "wave", "self_destruct"), "confirmOff", offFor(0, "eject", "self_destruct")), clicking(changeDoes)},
		"off long":      {[]object{longOne}, with(longSteps, "confirmOff", offFor(0, idOf(long), idOf(long+" two"))), clicking(changeDoes)},
		"card":          {all, ejectAtOnce(), func(*page) {}},
		"card long":     {[]object{longOne}, with(longSteps, "confirmOff", offFor(0, idOf(long), idOf(long+" two"))), func(*page) {}},
	}
	for name, c := range cases {
		for _, side := range []struct {
			theme string
			width int
		}{{"dark", 0}, {"light", 0}, {"dark", 480}} {
			t.Run(fmt.Sprint(name, " ", side.theme, " ", side.width), func(t *testing.T) {
				t.Parallel()
				setup := withPlugins(c.plugins...)
				if side.width > 0 {
					setup["settings"] = object{"sideWidth": side.width}
				}
				p := onThePad(t, screen{theme: side.theme, setup: setup}, c.button)
				clicking(at(0))(p)
				c.do(p)
				p.pointAway()
				p.contrastOf(name+" "+side.theme, ".bdanger *, .bwarned, .bwarned *")
				for _, size := range []struct{ width, height int }{{1150, 950}, {900, 600}} {
					p.resize(size.width, size.height)
					p.pointAway()
					p.layout(t, fmt.Sprintf("danger layout %s %s %d %d", name, side.theme, side.width, size.width))
				}
			})
		}
	}
}
