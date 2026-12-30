// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests,
		TestStepRows, TestStepsComeBackUnchanged, TestFieldsOfTheSteps, TestTimeOfAWait, TestBrowseInAStep, TestBrowseThatFails, TestBrowseForAStepThatIsGone,
		TestSaveWaitsForBrowse, TestOneStep, TestOrderOfTheSteps, TestRemoveAStep, TestStepWithTheFocus, TestStatusLightOfAButton,
		TestWhenTheButtonRuns, TestHowLongToHold, TestHoldOfAReplacedStep, TestHoldInView, TestTabReachesTheArrows, TestQuotesInArguments, TestSaveWithoutAStep,
		TestExplanationOfAStep, TestTextFromTheFirstStep, TestTextOfAnActionThatGoes, TestTextThatFitsOnAButton,
		TestAddStep, TestStepsToAdd, TestPluginActionFromTheMenu, TestLinesOfTheSteps, TestLayoutOfTheSteps,
	)
}

const (
	stepRow = ".bsteprow"
	addStep = `[data-key="pop:add"]`
	atPress = `[data-key="pop:when:press"]`
	atAfter = `[data-key="pop:when:after"]`
	atWhile = `[data-key="pop:when:while"]`
	holdFor = `[data-key="pop:hold"]`
)

func ofStep(what string, n int) string { return keyed(fmt.Sprintf("pop:%s:%d", what, n)) }

func addable(kind string) string { return keyed("pop:own:" + kind) }

func waiting(ms int) object { return object{"waitMs": ms} }

func stepsOpen(t testing.TB, s screen, more object) *page {
	t.Helper()
	s.plans = map[string]object{"deviceProfile": aProfile("b1", aButton(0, "Lights", more))}
	p := open(t, s)
	clicking(at(0), changeDoes)(p)
	return p
}

func threeSteps() object {
	return object{"steps": []object{pressing("A"), pressing("B"), pressing("C")}}
}

func (p *page) stepRows() []string {
	p.t.Helper()
	var out []string
	p.js(`Array.from(document.querySelectorAll("`+stepRow+`")).map(function (row) {
		var said = function (s) { return Array.from(row.querySelectorAll(s)).filter(testPage.shows).map(function (n) { return n.textContent; }); };
		var acts = Array.from(row.querySelectorAll("button[aria-label*=' step ']")).filter(testPage.shows).map(function (n) {
			return n.getAttribute("aria-label").split(" ").filter(function (w, i, all) { return i === 0 && w !== "Move" || i === 3; }).join("").toLowerCase() + (n.matches(':disabled, [aria-disabled="true"]') ? " off" : "");
		});
		var parts = [said(".bsteprow-number").concat(said(".bsteprow-name"), said(".bcap")).join(" "), said(".label-caps").join(", "), acts.join(", ")];
		return parts.join(" | ") + (row.classList.contains("on") ? " | chosen" : "");
	})`, &out)
	return out
}

func (p *page) order() string {
	p.t.Helper()
	var out []string
	p.js(`Array.from(document.querySelectorAll("`+stepRow+` .bcaps")).map(function (n) { return n.textContent; })`, &out)
	return strings.Join(out, "")
}

func (p *page) sentButton() object {
	p.t.Helper()
	return p.sentButtons()[0]
}

func (p *page) sentButtons() []object {
	p.t.Helper()
	asked := p.asked("saveDeviceProfile")
	if len(asked) == 0 {
		p.t.Fatal("nothing was saved")
	}
	_, args, _ := strings.Cut(asked[len(asked)-1], " ")
	var sent struct{ Buttons []object }
	if err := json.Unmarshal([]byte(args), &sent); err != nil {
		p.t.Fatal(err)
	}
	return sent.Buttons
}

func (p *page) sentSteps() string { p.t.Helper(); return text(p.t, p.sentButton()["steps"]) }

func (p *page) retype(selector, words string) {
	p.t.Helper()
	p.setFocus(selector)
	p.js("document.querySelector("+text(p.t, selector)+").select()", nil)
	p.do("Input.insertText", object{"text": words})
	p.forward(0)
}

func everyStep() object {
	return object{"state": "Radio", "steps": []object{
		pressing("LCtrl", "F9"), waiting(400), {"run": `C:\Example\chat.exe`, "args": []string{"--name", "two words"}},
		{"open": "https://example.invalid/chat"}, {"plugin": "gauges", "action": "refuel"}, {"game": "Deep Dive"}, {},
	}}
}

func TestStepRows(t *testing.T) {
	p := stepsOpen(t, screen{}, everyStep())
	same(t, "the steps", p.stepRows(), []string{
		"1 Press keys Ctrl F9 |  | up off, down, remove | chosen",
		"2 Wait | Time | ",
		"3 Start a program | Program, Arguments | ",
		"4 Open a website | Website, file, or folder | ",
		"5 Plugin action | Action | ",
		"6 Switch game profile | Profile | ",
		"7 A step Commander can't show |  | up, down off, remove",
		"8 Turn a status light on or off | Status light | ",
	})
	for field, want := range byName(map[string]string{
		ofStep("time", 1): "400", ofStep("program", 2): `C:\Example\chat.exe`, ofStep("arguments", 2): `--name "two words"`,
		ofStep("target", 3): "https://example.invalid/chat", ofStep("profile", 5): "Deep Dive", ofStep("light", 7): "Radio",
	}) {
		same(t, field, p.value(field), want)
	}
	var unlabeled []string
	p.js("testLayout.unlabeled()", &unlabeled)
	same(t, "the fields without a visible label", unlabeled, []string{})
	var groups []string
	p.js(`Array.from(document.querySelectorAll("`+stepRow+` [role=group]")).filter(function (n) { return n.matches(".bsteprow-set"); }).slice(0, 2).map(function (n) {
		return n.getAttribute("aria-labelledby").split(" ").map(function (id) { return document.getElementById(id).textContent; }).join(" ");
	})`, &groups)
	same(t, "the names of the first two for a screen reader", groups, []string{"1 Press keys", "2 Wait"})
	p.focus("in the first step", "pop:keys:0")
}

func TestStepsComeBackUnchanged(t *testing.T) {
	p := stepsOpen(t, screen{}, everyStep())
	p.fromNow()
	clicking(popupSave)(p)
	sent := p.sentButton()
	same(t, "the steps", text(t, sent["steps"]), text(t, everyStep()["steps"]))
	same(t, "the status light", sent["state"], any("Radio"))
	same(t, "the title", sent["title"], any("Lights"))
}

func TestFieldsOfTheSteps(t *testing.T) {
	pick := func(selector, value string) func(*page) {
		return func(p *page) {
			p.setFocus(selector)
			p.js("(function (n) { n.value = "+text(p.t, value)+`; n.dispatchEvent(new Event("change", { bubbles: true })); }(document.querySelector(`+text(p.t, selector)+")))", nil)
		}
	}
	each(t, map[string]struct {
		do          func(*page)
		field, want string
		name        string
	}{
		"time":         {func(p *page) { p.retype(ofStep("time", 1), "250") }, "steps.1", `{"waitMs":250}`, "Wait"},
		"program":      {func(p *page) { p.retype(ofStep("program", 2), "a.exe") }, "steps.2", `{"args":["--name","two words"],"run":"a.exe"}`, "Start a program"},
		"arguments":    {func(p *page) { p.retype(ofStep("arguments", 2), `x "y z"`) }, "steps.2", `{"args":["x","y z"],"run":"C:\\Example\\chat.exe"}`, "Start a program"},
		"no arguments": {func(p *page) { p.retype(ofStep("arguments", 2), " ") }, "steps.2", `{"args":[],"run":"C:\\Example\\chat.exe"}`, "Start a program"},
		"a file":       {func(p *page) { p.retype(ofStep("target", 3), `D:\a.txt`) }, "steps.3", `{"open":"D:\\a.txt"}`, "Open a file"},
		"a folder":     {func(p *page) { p.retype(ofStep("target", 3), `D:\Files`) }, "steps.3", `{"open":"D:\\Files"}`, "Open a folder"},
		"game profile": {pick(ofStep("profile", 5), "Desktop"), "steps.5", `{"game":"Desktop"}`, "Switch game profile"},
		"after Remove": {func(p *page) { clicking(ofStep("remove", 0))(p) }, "steps.0", `{"waitMs":400}`, "Press keys"},
	}, func(t *testing.T, c struct {
		do          func(*page)
		field, want string
		name        string
	}) {
		p := stepsOpen(t, screen{}, everyStep())
		p.fromNow()
		n := int(c.field[len("steps.")] - '0')
		c.do(p)
		if c.name != "Press keys" {
			if row := p.stepRows()[n]; !strings.HasPrefix(row, fmt.Sprint(n+1, " ", c.name, " |")) {
				t.Errorf("the step reads %q, want %q", row, c.name)
			}
		}
		clicking(popupSave)(p)
		steps, _ := p.sentButton()["steps"].([]any)
		same(t, "the step that is saved", text(t, steps[n]), c.want)
	})
}

func TestTimeOfAWait(t *testing.T) {
	alongside(t)
	for _, typed := range []string{"0", "60001", ""} {
		t.Run("typed "+typed, func(t *testing.T) {
			p := stepsOpen(t, screen{}, object{"steps": []object{pressing("A"), waiting(400)}})
			p.fromNow()
			p.setFocus(ofStep("time", 1))
			p.js("document.querySelector("+text(t, ofStep("time", 1))+").select()", nil)
			if typed == "" {
				p.js(`document.execCommand("delete")`, nil)
			} else {
				p.do("Input.insertText", object{"text": typed})
			}
			clicking(popupSave)(p)
			same(t, "the saves", p.saves(), []string{})
			same(t, "the line under the step", p.shownErrors(), []string{"Enter a wait of 1 to 60000 ms."})
			same(t, "the foot", p.footSays(), "")
			p.focus("after Save", "pop:time:1")
			p.retype(ofStep("time", 1), "60000")
			same(t, "the lines after another time", p.shownErrors(), []string{})
			clicking(popupSave)(p)
			same(t, "the steps that are saved", p.sentSteps(), `[{"keys":["A"]},{"waitMs":60000}]`)
		})
	}
}

type browse struct {
	button string
	step   int
	call   string
	word   string
	want   string
}

func browses() map[string]browse {
	return map[string]browse{
		"program": {ofStep("browse", 2), 2, "__pickProgram", "Browse", `{"args":["--name","two words"],"run":"D:\\new"}`},
		"file":    {ofStep("browse-file", 3), 3, "__pickFile", "Browse file", `{"open":"D:\\new"}`},
		"folder":  {ofStep("browse-folder", 3), 3, "__pickFolder", "Browse folder", `{"open":"D:\\new"}`},
	}
}

func TestBrowseInAStep(t *testing.T) {
	each(t, browses(), func(t *testing.T, c browse) {
		p := stepsOpen(t, screen{}, everyStep())
		same(t, "the button", p.say(c.button), c.word)
		p.next(c.call, object{"wait": true, "change": object{"path": `D:\new`}})
		p.fromNow()
		clicking(c.button)(p)
		same(t, "the button while the dialog is open", p.say(c.button)+" "+p.attribute(c.button, "aria-busy"), "Choosing true")
		clicking(c.button)(p)
		same(t, "the dialogs asked for", p.asked(c.call), []string{c.call})
		p.release(c.call, 1)
		p.forward(time.Second)
		same(t, "the button after the choice", p.say(c.button), c.word)
		p.focus("after the choice", strings.TrimSuffix(strings.TrimPrefix(c.button, `[data-key="`), `"]`))
		clicking(popupSave)(p)
		steps, _ := p.sentButton()["steps"].([]any)
		same(t, "the step that is saved", text(t, steps[c.step]), c.want)
	})
	t.Run("nothing chosen", func(t *testing.T) {
		p := stepsOpen(t, screen{}, everyStep())
		p.next("__pickProgram", object{"change": object{"path": ""}})
		clicking(ofStep("browse", 2))(p)
		same(t, "the program", p.value(ofStep("program", 2)), `C:\Example\chat.exe`)
		same(t, "the lines under the steps", p.shownErrors(), []string{})
	})
}

func TestBrowseThatFails(t *testing.T) {
	each(t, browses(), func(t *testing.T, c browse) {
		p := stepsOpen(t, screen{}, everyStep())
		p.next(c.call, object{"error": c.call + ": something broke"})
		clicking(c.button)(p)
		var under int
		p.js(`Array.from(document.querySelectorAll("`+stepRow+`")).findIndex(function (n) { var e = n.querySelector(".error"); return e && testPage.shows(e); })`, &under)
		same(t, "the step with the line", under, c.step)
		same(t, "the line", p.shownErrors(), []string{"Could not open the file dialog. Something broke."})
		same(t, "the foot", p.footSays(), "")
		same(t, "the button", p.say(c.button), c.word)
		p.next(c.call, object{"change": object{"path": `D:\new`}})
		clicking(c.button)(p)
		same(t, "the lines after a choice", p.shownErrors(), []string{})
	})
}

func TestBrowseForAStepThatIsGone(t *testing.T) {
	each(t, map[string]object{
		"chosen": {"wait": true, "change": object{"path": `D:\new`}},
		"failed": {"wait": true, "error": "__pickProgram: something broke"},
	}, func(t *testing.T, plan object) {
		p := stepsOpen(t, screen{}, everyStep())
		p.next("__pickProgram", plan)
		p.fromNow()
		clicking(ofStep("browse", 2), ofStep("remove", 2))(p)
		before := p.stepRows()
		p.release("__pickProgram", 1)
		p.forward(time.Second)
		same(t, "the steps after the answer", p.stepRows(), before)
		same(t, "the lines", p.shownErrors(), []string{})
		same(t, "the foot", p.footSays(), "")
		clicking(popupSave)(p)
		if sent := p.sentSteps(); strings.Contains(sent, "new") || strings.Contains(sent, `"run"`) {
			t.Errorf("the steps that are saved are %s", sent)
		}
	})
	t.Run("moved meanwhile", func(t *testing.T) {
		p := stepsOpen(t, screen{}, object{"steps": []object{pressing("A"), {"run": "old.exe", "args": []string{}}}})
		p.next("__pickProgram", object{"wait": true, "change": object{"path": "new.exe"}})
		clicking(ofStep("browse", 1), ofStep("up", 1))(p)
		p.release("__pickProgram", 1)
		p.forward(time.Second)
		same(t, "the program of the step in its new place", p.value(ofStep("program", 0)), "new.exe")
	})
}

func TestSaveWaitsForBrowse(t *testing.T) {
	p := stepsOpen(t, screen{}, everyStep())
	p.next("__pickProgram", object{"wait": true, "change": object{"path": `D:\new`}})
	p.fromNow()
	clicking(ofStep("browse", 2), popupSave)(p)
	same(t, "the saves before the answer", p.saves(), []string{})
	p.release("__pickProgram", 1)
	p.forward(time.Second)
	if sent := p.sentSteps(); !strings.Contains(sent, `"run":"D:\\new"`) {
		t.Errorf("the steps that are saved are %s", sent)
	}
}

func TestOneStep(t *testing.T) {
	p := stepsOpen(t, screen{}, nil)
	same(t, "the step", p.stepRows(), []string{"Press keys A |  | remove"})
	p.focus("at the start", "pop:keys:0")
}

func TestOrderOfTheSteps(t *testing.T) {
	p := stepsOpen(t, screen{}, threeSteps())
	p.fromNow()
	same(t, "the steps", p.stepRows(), []string{
		"1 Press keys A |  | up off, down, remove | chosen", "2 Press keys B |  | ", "3 Press keys C |  | ",
	})
	p.setFocus(ofStep("keys", 2))
	p.forward(0)
	same(t, "the last step with the focus", p.stepRows()[2], "3 Press keys C |  | up, down off, remove | chosen")
	clicking(ofStep("up", 2))(p)
	same(t, "the order after Up on the last step", p.order(), "ACB")
	p.focus("after Up", "pop:up:1")
	same(t, "the step that moved", p.stepRows()[1], "2 Press keys C |  | up, down, remove | chosen")
	p.press("Enter", 0)
	same(t, "the order after Up again", p.order(), "CAB")
	p.focus("at the top", "pop:up:0")
	opacity := func(selector string) string {
		var is string
		p.js("getComputedStyle(document.querySelector("+text(t, selector)+")).opacity", &is)
		return is
	}
	same(t, "the opacity of the arrow at the top with the focus", opacity(ofStep("up", 0)), "1")
	p.press("Enter", 0)
	same(t, "another Up at the top", p.order(), "CAB")
	p.press("Tab", 0)
	p.focus("on the other arrow", "pop:down:0")
	same(t, "the opacity of the arrow at the top without the focus", opacity(ofStep("up", 0)), "0.4")
	p.press("Enter", 0)
	p.press("Enter", 0)
	same(t, "the order after Down twice", p.order(), "ABC")
	p.focus("at the end", "pop:down:2")
	p.press("Enter", 0)
	same(t, "another Down at the end", p.order(), "ABC")
	p.press("Tab", withShift)
	p.focus("back on Up", "pop:up:2")
	p.press("Enter", 0)
	clicking(popupSave)(p)
	same(t, "the steps that are saved", p.sentSteps(), `[{"keys":["A"]},{"keys":["C"]},{"keys":["B"]}]`)
}

func TestRemoveAStep(t *testing.T) {
	p := stepsOpen(t, screen{}, threeSteps())
	p.setFocus(ofStep("keys", 1))
	p.forward(0)
	clicking(ofStep("remove", 1))(p)
	same(t, "the order after Remove", p.order(), "AC")
	p.focus("on the next one", "pop:remove:1")
	p.press("Enter", 0)
	same(t, "the order after Remove at the end", p.order(), "A")
	p.focus("on the one before", "pop:remove:0")
	same(t, "the step that is left", p.stepRows(), []string{"Press keys A |  | remove"})
	p.press("Enter", 0)
	same(t, "the steps", p.stepRows(), []string{})
	same(t, "the choice of when it runs", p.visible(atPress), false)
	p.focus("without steps", "pop:search")
}

func TestStepWithTheFocus(t *testing.T) {
	p := stepsOpen(t, screen{}, threeSteps())
	chosen := func() string {
		t.Helper()
		var out []int
		p.js(`Array.from(document.querySelectorAll("`+stepRow+`")).map(function (n, i) { return n.classList.contains("on") ? i + 1 : 0; }).filter(Boolean)`, &out)
		return fmt.Sprint(out)
	}
	high := p.side(stepRow + ":nth-child(2)")
	p.click(stepRow + ":nth-child(2)")
	p.forward(0)
	same(t, "the chosen step after a click beside its controls", chosen(), "[2]")
	near(t, "the height of the chosen step", p.side(stepRow+":nth-child(2)").Bottom-p.side(stepRow+":nth-child(2)").Top, high.Bottom-high.Top)
	p.setFocus(ofStep("keys", 2))
	p.press("Tab", 0)
	p.focus("after Tab in the last step", "pop:up:2")
	same(t, "the chosen step", chosen(), "[3]")
	p.press("Tab", 0)
	p.focus("after another Tab", "pop:remove:2")
	for range 4 {
		p.press("Tab", withShift)
	}
	p.focus("Shift+Tab reaches the step before", "pop:keys:1")
	same(t, "the chosen step then", chosen(), "[2]")
}

func TestTabReachesTheArrows(t *testing.T) {
	p := stepsOpen(t, screen{}, threeSteps())
	p.focus("at the start", "pop:keys:0")
	round := []string{}
	for range 12 {
		p.press("Tab", 0)
		round = append(round, strings.TrimPrefix(p.seen().Focus, "pop:"))
	}
	same(t, "Tab goes to", round, []string{"down:0", "remove:0", "help:1", "keys:1", "up:1", "down:1", "remove:1", "help:2", "keys:2", "up:2", "remove:2", "add"})
	if arrows, number := p.side(stepRow+":nth-child(3) .larrows"), p.side(stepRow+":nth-child(3) .bsteprow-number"); arrows.Right > number.Left {
		t.Errorf("the arrows end at %.0f, the number begins at %.0f", arrows.Right, number.Left)
	}
}

func TestStatusLightOfAButton(t *testing.T) {
	p := stepsOpen(t, screen{}, object{"state": "Radio", "steps": []object{pressing("A"), pressing("B")}})
	p.setFocus(ofStep("light", 2))
	p.forward(0)
	same(t, "the status light", p.stepRows()[2], "3 Turn a status light on or off | Status light | remove | chosen")
	clicking(addStep)(p)
	same(t, "the light can be added again", p.visible(addable("state")), false)
	clicking(addable("wait"))(p)
	same(t, "the light stays the last", p.stepRows()[3], "4 Turn a status light on or off | Status light | ")
	same(t, "the step before it", p.stepRows()[2], "3 Wait | Time | up, down off, remove | chosen")
	clicking(ofStep("remove", 2))(p)
	p.setFocus(ofStep("light", 2))
	p.forward(0)
	clicking(ofStep("remove", 2), addStep)(p)
	same(t, "the light can be added now", p.visible(addable("state")), true)
	clicking(addable("state"))(p)
	p.focus("after adding it", "pop:light:2")
	p.fromNow()
	clicking(popupSave)(p)
	sent := p.sentButton()
	same(t, "the status light that is saved", sent["state"], any("Radio"))
	same(t, "the steps that are saved", text(t, sent["steps"]), `[{"keys":["A"]},{"keys":["B"]}]`)
}

func (p *page) whenItRuns() string {
	p.t.Helper()
	var out []string
	p.js(`Array.from(document.querySelectorAll('[data-key^="pop:when:"]')).filter(testPage.shows).map(function (n) {
		return n.textContent + (n.getAttribute("aria-pressed") === "true" ? " now" : "");
	})`, &out)
	return strings.Join(out, ", ")
}

func TestWhenTheButtonRuns(t *testing.T) {
	each(t, map[string]struct {
		button object
		want   string
	}{
		"one step with keys":           {nil, "When you press it now, After you hold it, While you hold it"},
		"one step with a program":      {object{"steps": []object{{"run": "a.exe", "args": []string{}}}}, "When you press it now, After you hold it"},
		"three steps":                  {threeSteps(), "When you press it now, After you hold it"},
		"keys and a status light":      {object{"state": "Radio"}, "When you press it now, After you hold it, While you hold it"},
		"only a status light":          {object{"state": "Radio", "steps": []object{}}, ""},
		"without steps":                {object{"steps": []object{}}, ""},
		"while you hold, already set":  {object{"hold": true}, "When you press it, After you hold it, While you hold it now"},
		"after you hold, already set ": {object{"confirmMs": 1250}, "When you press it, After you hold it now, While you hold it"},
	}, func(t *testing.T, c struct {
		button object
		want   string
	}) {
		p := stepsOpen(t, screen{}, c.button)
		same(t, "the choices", p.whenItRuns(), c.want)
	})
	t.Run("saved", func(t *testing.T) {
		for choice, want := range byName(map[string]string{atPress: "false 0", atAfter: "false 1000", atWhile: "true 0"}) {
			p := stepsOpen(t, screen{}, object{"confirmMs": map[bool]int{true: 700, false: 0}[choice == atPress]})
			p.fromNow()
			clicking(choice, popupSave)(p)
			sent := p.sentButton()
			same(t, "hold and confirmMs after "+choice, fmt.Sprint(sent["hold"], " ", sent["confirmMs"]), want)
		}
	})
	t.Run("a second step ends While you hold it", func(t *testing.T) {
		p := stepsOpen(t, screen{}, object{"hold": true})
		same(t, "the line under the choices", strings.Contains(p.say(".bdoes"), "The keys stay down for as long as you hold the button."), true)
		clicking(addStep, addable("wait"))(p)
		same(t, "the choices", p.whenItRuns(), "When you press it now, After you hold it")
		same(t, "the line under the choices", strings.Contains(p.say(".bdoes"), "The keys stay down for as long as you hold the button."), false)
		p.fromNow()
		clicking(popupSave)(p)
		same(t, "hold", p.sentButton()["hold"], any(false))
	})
	t.Run("a refusal", func(t *testing.T) {
		p := stepsOpen(t, screen{}, object{"hold": true})
		p.next("saveDeviceProfile", refusedFor(1, 0, "mode", "Not with this step."))
		clicking(popupSave)(p)
		same(t, "the line under the choices", p.shownErrors(), []string{"Not with this step."})
		clicking(atAfter)(p)
		p.next("saveDeviceProfile", refusedFor(1, 0, "confirm", "Too short."))
		clicking(popupSave)(p)
		same(t, "the line under the time", p.shownErrors(), []string{"Too short."})
	})
}

func TestHowLongToHold(t *testing.T) {
	p := stepsOpen(t, screen{}, nil)
	same(t, "the slider at first", p.visible(holdFor), false)
	clicking(atAfter)(p)
	says := func() string { return p.say(".bslide") }
	same(t, "the time", says(), "1.0 s")
	for name, want := range byName(map[string]string{"min": "0.2", "max": "5"}) {
		same(t, name, p.attribute(holdFor, name), want)
	}
	p.setFocus(holdFor)
	p.press("ArrowRight", 0)
	same(t, "the time after ArrowRight", says(), "1.1 s")
	p.press("Home", 0)
	same(t, "the shortest time", says(), "0.2 s")
	p.press("End", 0)
	same(t, "the longest time", says(), "5.0 s")
	p.fromNow()
	clicking(popupSave)(p)
	same(t, "the time that is saved", p.sentButton()["confirmMs"], any(5000.0))

	p = stepsOpen(t, screen{}, object{"confirmMs": 1250})
	same(t, "a time between two places of the slider", says(), "1.25 s")
	p.fromNow()
	clicking(popupSave)(p)
	same(t, "the time that comes back", p.sentButton()["confirmMs"], any(1250.0))
	clicking(changeDoes)(p)
	p.setFocus(holdFor)
	p.press("End", 0)
	same(t, "the time after a move", says(), "5.0 s")
}

func TestHoldOfAReplacedStep(t *testing.T) {
	alongside(t)
	refuel := object{"plugin": "gauges", "action": "refuel"}
	held := func(more object) *page { return stepsOpen(t, screen{setup: gauges()}, more) }
	says := func(p *page) string { return p.whenItRuns() + " / " + p.say(".bslide") }
	const after = "When you press it, After you hold it now / 3.5 s"

	t.Run("the same step again", func(t *testing.T) {
		p := held(object{"confirmMs": 3500, "steps": []object{refuel}})
		clicking(ofStep("remove", 0))(p)
		same(t, "the choices without a step", p.whenItRuns(), "")
		clicking(keyed("pop:line:gauges:refuel"))(p)
		same(t, "with a step again", says(p), after)
		clicking(atPress)(p)
		same(t, "after When you press it", says(p), "When you press it now, After you hold it / ")
		clicking(atAfter)(p)
		same(t, "after going back", says(p), after)
		p.fromNow()
		clicking(popupSave)(p)
		same(t, "the time that is saved", p.sentButton()["confirmMs"], any(3500.0))
	})
	t.Run("only a status light", func(t *testing.T) {
		p := held(object{"confirmMs": 3500, "state": "Radio", "steps": []object{refuel}})
		p.fromNow()
		clicking(ofStep("remove", 0), popupSave)(p)
		same(t, "the time of only a status light", p.sentButton()["confirmMs"], any(0.0))
	})
	t.Run("While you hold it", func(t *testing.T) {
		p := held(object{"hold": true})
		clicking(ofStep("remove", 0), addable("keys"))(p)
		p.chord("KeyB")
		same(t, "While you hold it with other keys", p.whenItRuns(), "When you press it, After you hold it, While you hold it now")
		clicking(ofStep("remove", 0), addable("wait"))(p)
		same(t, "While you hold it with a wait", p.whenItRuns(), "When you press it now, After you hold it")
	})
}

func TestHoldInView(t *testing.T) {
	each(t, bothDevices, func(t *testing.T, c onDevice) {
		p := open(t, screen{width: 900, height: 600})
		p.next("deviceProfile", aProfile("b1", aButton(0, "Lights", object{"steps": []object{pressing("A"), pressing("B"), pressing("C")}}), aButton(1, "One", nil)))
		if c.page == "kb7" {
			p.wake()
		} else {
			p.visitTab(c.page, c.tab)
		}
		whole := func(what, selector string) {
			t.Helper()
			box, room := p.side(selector), p.side(".bpop-body")
			if box.Top < room.Top || box.Bottom > room.Bottom {
				t.Errorf("%s stands from %.0f to %.0f, what shows from %.0f to %.0f", what, box.Top, box.Bottom, room.Top, room.Bottom)
			}
		}
		clicking(at(0), changeDoes, atAfter)(p)
		whole("the slider after a click", ".bruns > .bfield:nth-child(2)")
		clicking(atPress)(p)
		p.setFocus(atPress)
		p.press("ArrowRight", 0)
		whole("the slider after an arrow", ".bruns > .bfield:nth-child(2)")
		whole("the choice with the focus", atAfter)
		clicking(popupCancel, at(1), changeDoes, atWhile)(p)
		whole("the line of While you hold it", ".bruns > .note")
	})
}

func TestQuotesInArguments(t *testing.T) {
	p := stepsOpen(t, screen{}, object{"steps": []object{{"run": "a.exe", "args": []string{`say "hi"`, "x", `"`, ""}}}})
	same(t, "the arguments", p.value(ofStep("arguments", 0)), `"say ""hi""" x """" ""`)
	p.setFocus(ofStep("arguments", 0))
	p.press("Home", 0)
	p.do("Input.insertText", object{"text": "y "})
	p.forward(0)
	p.fromNow()
	clicking(popupSave)(p)
	same(t, "the arguments that are saved", p.sentSteps(), `[{"args":["y","say \"hi\"","x","\"",""],"run":"a.exe"}]`)
	same(t, "the arguments in the card", p.lines(secondCard)[0], `Start a program: a.exe y "say ""hi""" x """" ""`)
}

func TestSaveWithoutAStep(t *testing.T) {
	each(t, map[string]struct {
		c      onDevice
		states []string
		want   string
	}{
		"KB7":                       {bothDevices["KB7"], []string{"Radio"}, needsAStep},
		"KB7 without status lights": {bothDevices["KB7"], []string{}, "Add at least one step."},
		"DisplayPad":                {bothDevices["DisplayPad"], []string{}, "Add at least one step."},
	}, func(t *testing.T, c struct {
		c      onDevice
		states []string
		want   string
	}) {
		p := open(t, screen{})
		p.next("deviceProfile", object{"change": object{"version": "n1", "states": c.states}})
		if c.c.page == "kb7" {
			p.wake()
		} else {
			p.visitTab(c.c.page, c.c.tab)
		}
		clicking(at(9))(p)
		p.write(popupText, "Hello")
		clicking(popupNext, popupNext, popupSave)(p)
		same(t, "the foot", p.footSays(), c.want)
	})
}

func TestExplanationOfAStep(t *testing.T) {
	const words = "Waits this long before the next step."
	p := stepsOpen(t, screen{}, everyStep())
	tip := func() string { return p.say(".btip") }
	p.hover(ofStep("help", 1))
	same(t, "the explanation under the pointer", tip(), words)
	p.press("Escape", 0)
	same(t, "the explanation after Escape", tip(), "")
	p.popupOpen("after Escape", true)
	p.pointAway()
	p.setFocus(ofStep("help", 1))
	p.forward(0)
	same(t, "the explanation with the focus", tip(), words)
	p.press("Escape", 0)
	p.press("Enter", 0)
	same(t, "the explanation after Enter", tip(), words)
	p.press("Escape", 0)
	p.popupOpen("after Escape again", true)
	p.click(ofStep("help", 1))
	p.forward(0)
	same(t, "the explanation after a click", tip(), words)
	var kinds []string
	p.js(`Array.from(document.querySelectorAll('[data-key^="pop:help:"]')).map(function (n) { return n.dataset.key; })`, &kinds)
	var names []string
	p.js(`Array.from(document.querySelectorAll('[data-key^="pop:help:"]')).map(function (n) { return n.getAttribute("aria-label"); })`, &names)
	same(t, "their names", names, []string{"About Press keys", "About Wait", "About Start a program", "About Open a website, file, or folder", "About Switch game profile"})
	same(t, "the steps with an explanation", kinds, []string{"pop:help:0", "pop:help:1", "pop:help:2", "pop:help:3", "pop:help:5"})
}

func (p *page) nowTitled() string {
	p.t.Helper()
	var out string
	p.js(`(function (n) { return n.textContent; }(document.querySelector(".test-title")))`, &out)
	return out
}

func newSteps(t *testing.T, typed string) *page {
	t.Helper()
	return newStepsWith(t, screen{}, typed)
}

func newStepsWith(t *testing.T, s screen, typed string) *page {
	t.Helper()
	p := open(t, s)
	p.js(`(function (create) {
		var said = document.createElement("i");
		said.className = "test-title";
		said.hidden = true;
		document.body.appendChild(said);
		CommanderButtonStage.create = function (ctx) {
			var made = create(ctx), refresh = made.refresh;
			window.testCtx = ctx;
			made.refresh = function () { said.textContent = ctx.button().title; refresh(); };
			return made;
		};
	}(CommanderButtonStage.create)), 0`, nil)
	clicking(at(8))(p)
	if typed != "" {
		p.write(popupText, typed)
	}
	clicking(popupNext, popupNext)(p)
	return p
}

func TestTextFromTheFirstStep(t *testing.T) {
	p := newSteps(t, "")
	same(t, "the foot without a step", p.foot(), "Cancel, Back, Save blue off")
	clicking(addable("wait"))(p)
	same(t, "the text after a wait", p.nowTitled(), "")
	clicking(addStep, addable("open"))(p)
	same(t, "the text after the first step with a name", p.nowTitled(), "Open")
	same(t, "the foot with a text", p.foot(), "Cancel, Back, Save blue")
	clicking(ofStep("remove", 1), addStep, addable("run"))(p)
	same(t, "the text of a program", p.nowTitled(), "Program")
	p.next("__pickProgram", object{"change": object{"path": `C:\Example\Star Chart.exe`}})
	clicking(ofStep("browse", 1))(p)
	same(t, "the text after a choice", p.nowTitled(), "Star Chart")
	clicking(addStep, addable("game"))(p)
	same(t, "the text after another step", p.nowTitled(), "Star Chart")
	p.setFocus(ofStep("program", 1))
	clicking(ofStep("remove", 1))(p)
	same(t, "the text follows the first step", p.nowTitled(), "Desktop")
	clicking(popupBack, popupBack)(p)
	same(t, "the text field", p.value(popupText), "Desktop")
	p.retype(popupText, "Mine")
	clicking(popupNext, popupNext, ofStep("remove", 0), addStep, addable("open"))(p)
	same(t, "the text that was typed", p.nowTitled(), "Mine")

	p = newSteps(t, "Hello")
	clicking(addable("open"))(p)
	same(t, "a text that was there", p.nowTitled(), "Hello")

	p = newSteps(t, "")
	clicking(addable("state"))(p)
	same(t, "the text of a status light", p.nowTitled(), "Light")
}

func TestTextOfAnActionThatGoes(t *testing.T) {
	p := newStepsWith(t, screen{setup: withPlugins(thePlugin())}, "")
	clicking(keyed("pop:group:sc:Ship"), keyed("pop:line:sc:ship_lights_toggle"))(p)
	same(t, "the text of the action", p.nowTitled(), "Ship lights")
	p.js(`testCtx.plugins = function () { return []; }, 0`, nil)
	clicking(addStep, addable("wait"))(p)
	same(t, "the text after another step", p.nowTitled(), "Ship lights")
	p.setFocus(ofStep("time", 1))
	p.forward(0)
	clicking(ofStep("up", 1))(p)
	same(t, "the text after another order", p.nowTitled(), "Ship lights")
}

func TestTextThatFitsOnAButton(t *testing.T) {
	const fits = 18
	p := open(t, screen{})
	for step, want := range byName(map[string]string{
		`{ keys: ["LCtrl", "LShift", "F9"] }`:                                 "Ctrl+Shift+F9",
		`{ keys: ["LCtrl", "LShift", "PageDown"] }`:                           "Page Down",
		`{ run: "C:\\Games\\Microsoft Flight Simulator 2024.exe", args: [] }`: "Microsoft Flight",
		`{ run: "C:\\Games\\AVeryLongNameWithoutSpaces.exe", args: [] }`:      "AVeryLongNameWitho",
		`{ game: "Star Citizen" }`:                                            "Star Citizen",
		`{ plugin: "gauges", action: "refuel" }`:                              "Refuel",
		`{ plugin: "gone", action: "refuel" }`:                                "refuel",
		`{ plugin: "gauges", action: "ship" }`:                                "Ship lights\ntoggle",
	}) {
		var got string
		p.js(`(function (work, measured) {
			CommanderButtonSteps.followText({
				device: { id: "kb7", frame: null },
				plugins: function () { return [{ id: "gauges", actions: [{ id: "refuel", name: "Refuel" }, { id: "ship", name: "Ship lights: toggle" }] }]; },
				api: { call: function (name, look) { return Promise.resolve({ title: look.name ? look.title.replace(": ", "\n") : look.title.slice(0, `+fmt.Sprint(fits)+`) }); } },
				wait: function (field, promise) { measured = promise; },
				edit: function (field, fn) { fn(work); }
			}, work);
			return measured.then(function () { return work.text; });
		}({ by: { text: "step" }, text: "", titleSize: "", font: "", steps: [`+step+`] }))`, &got)
		same(t, step, got, want)
	}
}

func (p *page) canAdd() string {
	p.t.Helper()
	var out []string
	p.js(`Array.from(document.querySelectorAll('[data-key^="pop:own:"]')).filter(testPage.shows).map(function (n) { return n.textContent; })`, &out)
	return strings.Join(out, ", ")
}

func TestAddStep(t *testing.T) {
	const own = "Press keys, Start a program, Open a website, file, or folder, Switch game profile, Turn a status light on or off, Wait, Record keys"
	p := newSteps(t, "Hello")
	same(t, "what an empty button offers", p.canAdd(), own)
	same(t, "the headings", p.heads(), "Commander / Clock / Gauges")
	same(t, "Add step at an empty button", p.visible(addStep), false)
	p.focus("at an empty button", "pop:search")
	p.press("ArrowDown", 0)
	same(t, "the marked line", p.offerNow(), "Press keys")
	same(t, "its explanation", p.footSays(), "Presses a key or a key combination, as if you typed it.")
	p.press("Tab", 0)
	p.focus("the menu is one stop of Tab", "pop:cancel")
	p.setFocus(menuSearch)
	p.searchFor("wait")
	same(t, "what a search finds", p.offers(), []string{"Wait | Waits this long before the next step. now"})
	p.press("Enter", 0)
	p.focus("after the first step", "pop:time:0")
	same(t, "the menu after the first step", p.visible(menuSearch), false)
	same(t, "the foot after the first step", p.footSays(), "")
	clicking(addStep)(p)
	same(t, "what Add step offers", p.canAdd(), own)
	same(t, "the steps behind the menu", p.visible(stepRow), false)
	p.focus("in the menu", "pop:search")
	p.press("Escape", 0)
	p.focus("after Escape", "pop:add")
	same(t, "the steps after Escape", p.stepRows(), []string{"Wait | Time | remove"})
	clicking(ofStep("remove", 0))(p)
	same(t, "the menu when the last step is gone", p.canAdd(), own)
	p.press("Escape", 0)
	p.popupOpen("after Escape in the step itself", false)
}

func TestPluginActionFromTheMenu(t *testing.T) {
	plan := screen{setup: withPlugins(thePlugin(), smallPlugin())}
	p := newStepsWith(t, plan, "")
	p.unfold("sc", "music")
	same(t, "the headings", p.heads(), "Commander / SC Link (unofficial) / Music | What it can do")
	clicking(keyed("pop:group:sc:Ship"), keyed("pop:line:sc:ship_lights_toggle"))(p)
	p.focus("after an action", "pop:action:0")
	same(t, "the text of the button", p.nowTitled(), "Ship lights")
	clicking(addStep)(p)
	p.searchFor("ship lights off")
	same(t, "what a search finds", p.offers(), []string{"Ship lights | Off now"})
	p.press("Enter", 0)
	p.focus("after an action found by its choice", "pop:action:1")
	same(t, "the steps", p.stepRows(), []string{"1 Plugin action | Action, Option | ", "2 Plugin action | Action, Option | up, down off, remove | chosen"})
	clicking(addStep, foldOf("music"), keyed("pop:line:music:play"))(p)
	p.fromNow()
	clicking(popupSave)(p)
	p.popupOpen("after Save", false)
	if got, want := p.asked("saveDeviceProfile"), `"steps":[{"plugin":"sc","action":"ship_lights_toggle"},{"plugin":"sc","action":"ship_lights_off"},{"plugin":"music","action":"play"}]`; len(got) != 1 || !strings.Contains(got[0], want) {
		t.Errorf("the saves are %q, want one with %s", got, want)
	}
}

func TestStepsToAdd(t *testing.T) {
	each(t, map[string]struct{ line, focus, step string }{
		"run":    {addable("run"), "pop:program:1", `{"args":[],"run":""}`},
		"open":   {addable("open"), "pop:target:1", `{"open":""}`},
		"plugin": {keyed("pop:line:gauges:refuel"), "pop:action:1", `{"action":"refuel","plugin":"gauges"}`},
		"game":   {addable("game"), "pop:profile:1", `{"game":"Desktop"}`},
		"wait":   {addable("wait"), "pop:time:1", `{"waitMs":100}`},
	}, func(t *testing.T, c struct{ line, focus, step string }) {
		p := stepsOpen(t, screen{}, nil)
		clicking(addStep, c.line)(p)
		p.focus("after adding it", c.focus)
		same(t, "the step is the chosen one", strings.HasSuffix(p.stepRows()[1], "chosen"), true)
		p.fromNow()
		clicking(popupSave)(p)
		if needs := map[string]string{addable("run"): "Enter the program to start, or browse for it.", addable("open"): "Enter the website, file, or folder to open."}[c.line]; needs != "" {
			same(t, "the line under it", p.shownErrors(), []string{needs})
			p.focus("after Save", c.focus)
			return
		}
		same(t, "the steps that are saved", p.sentSteps(), `[{"keys":["A"]},`+c.step+`]`)
	})
	t.Run("the DisplayPad has no status lights", func(t *testing.T) {
		p := open(t, screen{setup: object{"state": object{"plugins": []object{}}}})
		p.visitTab("displaypad", "displaypad:buttons")
		clicking(at(0), changeDoes, addStep)(p)
		same(t, "what it offers", p.canAdd(), "Press keys, Start a program, Open a website, file, or folder, Switch game profile, Wait, Record keys")
	})
}

func TestLinesOfTheSteps(t *testing.T) {
	p := stepsOpen(t, screen{width: 1150, height: 950}, object{"steps": []object{
		pressing("LCtrl", "LShift", "F9"), pressing("LAlt", "M"), pressing("LCtrl", "LShift", "PageDown"), waiting(400),
	}})
	middle := func(s string) float64 { r := p.side(s); return (r.Top + r.Bottom) / 2 }
	for n := range 3 {
		p.setFocus(ofStep("keys", n))
		p.forward(0)
		row := fmt.Sprintf("%s:nth-child(%d)", stepRow, n+1)
		box, up, down, number := p.side(row), p.side(ofStep("up", n)), p.side(ofStep("down", n)), p.side(row+" .bsteprow-number")
		change, remove := p.side(ofStep("keys", n)), p.side(ofStep("remove", n))
		where := fmt.Sprint("step ", n+1, ": ")
		near(t, where+"the arrows stand under each other", up.Left, down.Left)
		near(t, where+"between the arrows", down.Top-up.Bottom, 4)
		near(t, where+"the arrows in the middle", (up.Top+down.Bottom)/2, (box.Top+box.Bottom)/2)
		if up.Right > number.Left || number.Right > change.Left || change.Right > remove.Left {
			t.Errorf("%sthe arrows, the number, Change, and Remove stand at %.0f, %.0f, %.0f, and %.0f", where, up.Right, number.Left, change.Left, remove.Left)
		}
		for _, s := range []string{row + " .bsteprow-name", row + " .bcaps", ofStep("keys", n), ofStep("remove", n), row + " .bsteprow-number"} {
			near(t, where+s+" on the one line", middle(s), (box.Top+box.Bottom)/2)
		}
		near(t, where+"the height", box.Bottom-box.Top, 62)
	}
	first, second := p.side(stepRow+":nth-child(1)"), p.side(stepRow+":nth-child(2)")
	near(t, "between two steps", second.Top-first.Bottom, 12)
	near(t, "the left edge of the steps", first.Left, 596)
	near(t, "the right edge of the steps", first.Right, 1105)
	near(t, "the time on the line of its name", middle(ofStep("time", 3)), middle(stepRow+":nth-child(4) .bsteprow-name"))
	near(t, "between the steps and Add step", p.side(addStep).Top-p.side(stepRow+":nth-child(4)").Bottom, 16)
	near(t, "the right edge of the choices", p.side(atAfter).Right, 1104)
}

func TestLayoutOfTheSteps(t *testing.T) {
	alongside(t)
	long := strings.Repeat("a long name ", 9)
	cases := map[string]struct {
		button object
		do     func(*page)
	}{
		"one step":     {object{"steps": []object{pressing("LCtrl", "LShift", "M")}}, func(*page) {}},
		"three steps":  {object{"steps": []object{pressing("LCtrl", "LShift", "F9"), pressing("LAlt", "M"), pressing("LCtrl", "LShift", "PageDown")}}, func(*page) {}},
		"every step":   {everyStep(), func(p *page) { p.setFocus(ofStep("program", 2)) }},
		"the last":     {everyStep(), func(p *page) { p.setFocus(ofStep("light", 7)) }},
		"hold":         {object{"confirmMs": 1500}, func(*page) {}},
		"while":        {object{"hold": true}, func(*page) {}},
		"add":          {nil, clicking(addStep)},
		"empty":        {object{"steps": []object{}}, func(*page) {}},
		"long":         {object{"steps": []object{pressing("LCtrl", "LShift", "LAlt", "LWin", "PageDown", "PrintScreen"), {"open": `C:\` + long}, {"game": long}, {"plugin": "gone", "action": long}}, "state": long}, func(*page) {}},
		"a wrong time": {object{"steps": []object{pressing("A"), waiting(70000), {"run": "", "args": []string{}}}}, clicking(popupSave)},
	}
	for name, c := range byName(cases) {
		for _, side := range []struct {
			theme string
			width int
		}{{"dark", 0}, {"light", 0}, {"dark", 480}} {
			t.Run(fmt.Sprint(name, " ", side.theme, " ", side.width), func(t *testing.T) {
				t.Parallel()
				s := screen{theme: side.theme, width: 1150, height: 950}
				if side.width > 0 {
					s.setup = object{"settings": object{"sideWidth": side.width}}
				}
				p := stepsOpen(t, s, c.button)
				c.do(p)
				for _, size := range []struct{ width, height int }{{1150, 950}, {900, 600}} {
					p.resize(size.width, size.height)
					p.pointAway()
					p.layout(t, fmt.Sprintf("button steps %s %s %d %d", name, side.theme, side.width, size.width))
				}
			})
		}
	}
}
