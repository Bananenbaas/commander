// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/winsvc"
)

// serviceShared are the texts of the notice about a device's Windows
// service that every device shares (service.js), as approved in
// docs/design/displaypad.md and docs/design/g703-lighting.md. {phrase} is
// how a device's entry names the service, {service} the name the service
// call answers from the table of internal/winsvc.
var serviceShared = []string{
	"{phrase} ({service}) is running.",
	"{phrase} ({service}) is turned off.",
	"Turn the service off",
	"Turn the service back on",
	"About this service",
	"You didn't allow the change at the Windows prompt, so the service is still running.",
	"You didn't allow the change at the Windows prompt, so the service is still off.",
	"{phrase} wasn't turned off and is still running.",
	"{phrase} wasn't turned on and is still off.",
	"{phrase} is still running. It won't start with Windows anymore. Restart the PC to stop it.",
	"{phrase} has stopped, but it still starts with Windows.",
	"It still starts with Windows.",
	"Commander couldn't check whether {phrase} is running.",
}

// serviceDevice is a device's entry in the table of service.js: its texts
// as approved.
type serviceDevice struct {
	product, phrase, taken, stuck string
	help                          map[string]string
	words                         map[string]string
}

var serviceDevices = map[string]serviceDevice{
	"displaypad": {
		product: "DisplayPad",
		phrase:  "Mountain's Base Camp service",
		taken:   "Commander can't use the DisplayPad.",

		help: map[string]string{
			"running": "This service also talks to the DisplayPad, so the DisplayPad's buttons and pictures may not work. Turning it off stops it and keeps it from starting with Windows. Windows asks for permission. You only need it for Base Camp. Select the ? to read more.",
			"taken":   "Turning this service off stops it and keeps it from starting with Windows. Windows asks for permission. You only need it for Base Camp. Select the ? to read more.",
			"off":     "You only need this service for Base Camp. When you turn it back on, it starts with Windows again if it did before. Windows asks for permission. Select the ? to read more.",
		},
	},
	"everest": {
		product: "Everest Max",
		phrase:  "Mountain's Base Camp service",
		taken:   "Commander can't use the Everest Max.",
		help: map[string]string{
			"running": "This service also talks to the Everest Max, so its lighting may not work the way you set it here. Turning it off stops it and keeps it from starting with Windows. Windows asks for permission. You only need it for Base Camp. Select the ? to read more.",
		},
	},
	"g703": {
		product: "G703",
		phrase:  "Logitech's LampArray service",
		help: map[string]string{
			"running": "This service comes with G HUB and can keep the G703's lighting off. Turning it off stops it and keeps it from starting with Windows. Windows asks for permission. You only need it to control Logitech devices from Windows Dynamic Lighting. Select the ? to read more.",
			"off":     "You only need this service to control Logitech devices from Windows Dynamic Lighting. When you turn it back on, it starts with Windows again if it did before. Windows asks for permission. Select the ? to read more.",
		},
	},
	"motherboard": {
		phrase: "Gigabyte's RGB Fusion",
		stuck:  "Gigabyte's RGB Fusion isn't responding. Restart the PC to stop it.",
		help: map[string]string{
			"running": "RGB Fusion only controls lighting and keeps running after you close it. Turning it off stops it and keeps it from starting with Windows. Opening it again undoes that. Windows asks for permission. You only need it for lighting Commander doesn't control, such as memory. Select the ? to read more.",
		},
		words: map[string]string{
			"running":    "{phrase} ({service}) is running in the background.",
			"switchOff":  "Turn RGB Fusion off",
			"about":      "About RGB Fusion",
			"refusedOff": "You didn't allow the change at the Windows prompt, so RGB Fusion is still running.",
			"starts":     "Gigabyte's RGB Fusion has stopped, but it still starts with Windows.",
		},
	},
}

// serviceSentences are the sentences on screen as approved, per device,
// with the name the table of internal/winsvc gives the service.
var serviceSentences = map[string][]string{
	"displaypad": {
		"Mountain's Base Camp service (BaseCampService) is running.",
		"Mountain's Base Camp service (BaseCampService) is turned off.",
		"Mountain's Base Camp service wasn't turned off and is still running.",
		"Mountain's Base Camp service wasn't turned on and is still off.",
	},
	"everest": {
		"Mountain's Base Camp service (BaseCampService) is running.",
		"Mountain's Base Camp service (BaseCampService) is turned off.",
		"Mountain's Base Camp service wasn't turned off and is still running.",
		"Mountain's Base Camp service wasn't turned on and is still off.",
	},
	"g703": {
		"Logitech's LampArray service (Logitech LampArray Service) is running.",
		"Logitech's LampArray service (Logitech LampArray Service) is turned off.",
		"Logitech's LampArray service wasn't turned off and is still running.",
		"Logitech's LampArray service wasn't turned on and is still off.",
	},
	"motherboard": {
		"Gigabyte's RGB Fusion (RGBFusion.exe) is running in the background.",
		"Gigabyte's RGB Fusion wasn't turned off and is still running.",
	},
}

// TestServiceNoticeTexts keeps the texts of the notice, each written once
// in service.js and nowhere else, and the sentences they make on screen
// for each device with the name of its service from the table.
func TestServiceNoticeTexts(t *testing.T) {
	var all []string
	all = append(all, serviceShared...)
	for _, d := range serviceDevices {
		all = append(all, d.phrase)
		for _, s := range []string{d.product, d.taken, d.stuck} {
			if s != "" {
				all = append(all, s)
			}
		}
		for _, h := range d.help {
			all = append(all, h)
		}
		for _, s := range d.words {
			all = append(all, s)
		}
	}
	for _, text := range all {
		if got := literals(t, "service.js", text); got != 1 {
			t.Errorf("service.js has the text %q %d times, want 1", text, got)
		}
		for _, other := range append([]string{"displaypad.js", "mouse.js", "motherboard.js", "app.js"}, takenOut...) {
			if text != "DisplayPad" && text != "G703" && literals(t, other, text) != 0 {
				t.Errorf("%s has the notice's text %q", other, text)
			}
		}
	}
	for device, d := range serviceDevices {
		svc, ok := winsvc.ForDevice(device)
		if !ok {
			t.Fatalf("%s has no service in the table", device)
		}
		var got []string
		lines := []string{serviceShared[0], serviceShared[1], serviceShared[7], serviceShared[8]}
		if svc.Program {
			lines = []string{d.words["running"], serviceShared[7]}
		}
		for _, s := range lines {
			s = strings.ReplaceAll(s, "{phrase}", d.phrase)
			got = append(got, strings.ReplaceAll(s, "{service}", svc.Display))
		}
		if !slices.Equal(got, serviceSentences[device]) {
			t.Errorf("%s says %q, want %q", device, got, serviceSentences[device])
		}
	}
	js := strings.ReplaceAll(page(t, "service.js"), "\r\n", "\n")
	for _, want := range []string{
		`text = text.split("{phrase}").join(dev.phrase);`,
		`return sv.name ? text.split("{service}").join(sv.name) : text.split(" ({service})").join("");`,
		// The name the user gave the device, in the form the window's naming
		// functions give: "the G703's" or "My mouse's".
		`var names = api.names;`,
		`if (!names || !dev.product) {`,
		`var form = new RegExp("\\b(?:(The|the) )?" + p + "('s)?(?![\\w])", "g");`,
		`return names.bare(device) + (poss || "");`,
		`return poss ? names.possessiveAtStart(device) : names.atStart(device);`,
		`return poss ? names.possessive(device) : names.inSentence(device);`,
	} {
		if !strings.Contains(js, want) {
			t.Errorf("service.js lacks %s", want)
		}
	}
	// Every sentence and label of service.js is one of the approved texts.
	allowed := map[string]bool{" ": true, "Could not open the help page": true} // the space between two sentences
	for _, s := range all {
		allowed[s] = true
	}
	for _, lit := range jsStrings(t, "service.js", js) {
		if isText(lit) && !allowed[lit] {
			t.Errorf("service.js says %q, which is not an approved text", lit)
		}
	}
}

// TestServiceNoticeTable keeps one entry per device of the table of
// internal/winsvc, and only those: every device with a vendor service gets
// the same notice from its entry.
func TestServiceNoticeTable(t *testing.T) {
	js := strings.ReplaceAll(page(t, "service.js"), "\r\n", "\n")
	var got []string
	for _, m := range regexp.MustCompile(`\n    (\w+): \{\n      product: `).FindAllStringSubmatch(js, -1) {
		got = append(got, m[1])
	}
	var want []string
	for _, s := range winsvc.Known() {
		want = append(want, s.Device)
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("service.js has entries for %v, the table of winsvc has %v", got, want)
	}
	if strings.Contains(js, "function baseCampLighting(device) {") && strings.Contains(page(t, "everest.js"), "window.CommanderService.baseCampLighting(DEVICE);") {
		got = append(got, "everest")
	}
	for device := range serviceDevices {
		if !slices.Contains(got, device) {
			t.Errorf("service.js has no entry for %s", device)
		}
	}
	_, entry, _ := strings.Cut(js, "\n    motherboard: {")
	entry, _, _ = strings.Cut(entry, "\n    }")
	d := serviceDevices["motherboard"]
	want = []string{`product: ""`, `taken: ""`, `phrase: "` + d.phrase + `"`, `stuck: "` + d.stuck + `"`, `running: "` + d.help["running"] + `"`}
	for name, text := range d.words {
		want = append(want, name+`: "`+text+`"`)
	}
	for _, w := range want {
		if !strings.Contains(entry, w) {
			t.Errorf("the entry of the motherboard lacks %s", w)
		}
	}
	// Only a device whose vendor software Commander measures has the case
	// taken: the DisplayPad (Base Camp).
	for _, want := range []string{`taken: "Commander can't use the DisplayPad."`, `taken: "",`, `stuck: ""`} {
		if !strings.Contains(js, want) {
			t.Errorf("service.js lacks %s", want)
		}
	}
}

// TestServiceNoticeForm keeps the form of the notice, the same for every
// device: one card, one line of one text size, then the "?" and the
// switch; the three cases; a failure in red in place of the sentence, by
// its kind; the case held while a switch runs; and the switch blocked
// while it runs, settles or the service is starting or stopping.
func TestServiceNoticeForm(t *testing.T) {
	js := strings.ReplaceAll(page(t, "service.js"), "\r\n", "\n")
	for _, want := range []string{
		`running: { cls: "card mpservice", line: RUNNING, help: "running", button: SWITCH_OFF, key: "off", on: false },`,
		`taken: { cls: "card mpservice mpservicewarn", line: RUNNING, taken: true, help: "taken", button: SWITCH_OFF, key: "off", on: false },`,
		`starts: { cls: "card mpservice", starts: true, help: "running", button: SWITCH_OFF, key: "off", on: false },`,
		`off: { cls: "card mpservice", line: IS_OFF, help: "off", button: SWITCH_ON, key: "on", on: true }`,
	} {
		if !strings.Contains(js, want) {
			t.Errorf("service.js lacks the case %s", want)
		}
	}
	inOrder(t, "node", fnBody(t, js, "service.js", "node", ""), []string{
		`if (typeof opts.shown === "function" && !opts.shown()) {`,
		`return null;`,
		`var c = CASES[which()];`,
		`return c && c.on === false ? boxOf(c) : null;`,
	})
	box := fnBody(t, js, "service.js", "boxOf", "c")
	order := []string{
		`var failed = sv.helpError || (c.starts ? dev.starts : sv.failed ? failedLine(sv.failed) : "");`,
		`var box = el("div", c.cls);`,
		`var line = el("p", failed ? "pline error" : "pline");`,
		`sentences(el, line, failed || named(phrased(own(c, "running", c.line))), "");`,
		`if (!failed && c.taken) {`,
		`sentences(el, line, named(dev.taken), "mpservicemore");`,
		`var row = el("div", "row");`,
		`row.appendChild(helpButton(named(dev.help[c.help])));`,
		`row.appendChild(switchButton(c));`,
		`box.appendChild(line);`,
		`box.appendChild(row);`,
	}
	inOrder(t, "boxOf", box, order)
	// One line and no more: the card has two children, the line and the row.
	if got := strings.Count(box, "box.appendChild("); got != 2 {
		t.Errorf("boxOf adds %d children to the card, want 2", got)
	}
	// Each sentence is a span that stays whole.
	inOrder(t, "sentences", fnBody(t, js, "service.js", "sentences", "el, line, text, cls"), []string{
		`text.split(/(?<=\.) /).forEach(function (s, i) {`,
		`line.appendChild(document.createTextNode(" "));`,
		`line.appendChild(el("span", "mpservicesent" + (cls ? " " + cls : ""), s));`,
	})
	inOrder(t, "which", fnBody(t, js, "service.js", "which", ""), []string{
		`if (sv.switching) {`,
		`return sv.held;`,
		`return dev.taken && typeof opts.taken === "function" && opts.taken() ? "taken" : "running";`,
		`if (sv.state === "starts") {`,
		`return dev.starts ? "starts" : "";`,
		`return sv.state === "off" && dev.help.off ? "off" : "";`,
	})
	inOrder(t, "own", fnBody(t, js, "service.js", "own", "c, name, shared"), []string{
		`return !c.on && dev[name] || shared;`,
	})
	inOrder(t, "failedLine", fnBody(t, js, "service.js", "failedLine", "f"), []string{
		`if (f.kind === "refused") {`,
		`return own(f, "refusedOff", f.on ? REFUSED_ON : REFUSED_OFF);`,
		`if (f.kind === "notResponding" && dev.stuck) {`,
		`return named(dev.stuck);`,
		`return phrased(f.on ? OTHER_ON : OTHER_OFF);`,
	})
	inOrder(t, "helpButton", fnBody(t, js, "service.js", "helpButton", "note"), []string{
		`return window.CommanderTips.help({`,
		`key: device + ":service:help",`,
		`cls: "bsmall bicon",`,
		`name: dev.about || ABOUT,`,
		`text: note,`,
		`api.call("serviceHelp", { device: device }).then(null, function (err) {`,
	})
	inOrder(t, "switchButton", fnBody(t, js, "service.js", "switchButton", "c"), []string{
		`var b = el("button", "bsmall bicon bpower");`,
		`b.classList.add("lit");`,
		`b.title = own(c, "switchOff", c.button);`,
		`b.setAttribute("aria-label", b.title);`,
		`b.appendChild(powerIcon());`,
		`b.setAttribute("data-key", device + ":service:" + c.key);`,
		`switchService(c.on);`,
		`if (sv.switching || sv.busy) {`,
		`b.setAttribute("aria-disabled", "true");`,
		`b.setAttribute("aria-busy", "true");`,
	})
	inOrder(t, "powerIcon", fnBody(t, js, "service.js", "powerIcon", ""), []string{
		`var svg = document.createElementNS(ns, "svg");`,
		`svg.setAttribute("viewBox", "0 0 24 24");`,
		`svg.setAttribute("width", "16");`,
		`svg.setAttribute("stroke", "currentColor");`,
		`svg.setAttribute("stroke-width", "1.8");`,
		`svg.setAttribute("stroke-linecap", "round");`,
		`svg.setAttribute("aria-hidden", "true");`,
		`arc.setAttribute("d", "m7.05 6.05a8 8 0 1 0 9.9 0");`,
		`bar.setAttribute("d", "m12 3v8");`,
	})
	if strings.Contains(js, "innerHTML") {
		t.Error("service.js builds markup with innerHTML")
	}
	css := strings.ReplaceAll(page(t, "app.css"), "\r\n", "\n")
	for _, want := range []string{
		".mpwork > .mpservice,\n.dpage > .tabpanel > .mpservice,\n.section > .mpservice,\n.mpproblem {\n  display: flex;\n  flex-wrap: nowrap;\n  align-items: flex-start;",
		".mpservice > .pline { flex: 1 1 0; min-width: 0; margin: 0; padding-top: calc((30px - 1lh) / 2); color: var(--text); }",
		".mpservicesent { display: inline-block; width: max-content; max-width: 100%; }",
		".mpservice > .row { flex: 0 0 auto; margin: 0; flex-wrap: nowrap; }",
		".mpservice :is(.bpower, .bget) { display: inline-flex; align-items: center; justify-content: center; }",
		".mpservice :is(.bpower, .bget) svg { display: block; flex: none; }",
		".mpservice .bpower.lit { color: var(--link); }",
		".mpservice > .pline.error { color: var(--bad-text); }",
		".mpservice.mpservicewarn,\n.section:has(> .mpservicewarn) { border-color: var(--warm); }",
		".section > .mpservice { padding: 0; }",
		".mpservicemore { display: inline-block; }",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("app.css lacks %q", want)
		}
	}
	// One text size: no rule of the notice sets one.
	for _, rule := range regexp.MustCompile(`(?m)^[^\n{]*mpservice[^\n{]*\{[^}]*\}`).FindAllString(css, -1) {
		if strings.Contains(rule, "font") {
			t.Errorf("a rule of the notice sets the font: %s", rule)
		}
	}
	for _, gone := range []string{"mpserviceoff", "grid-template-columns: minmax(0, 1fr) auto;"} {
		if strings.Contains(css, gone) || strings.Contains(js, gone) {
			t.Errorf("the notice still has %s", gone)
		}
	}
}

// TestServiceNoticeCalls keeps the notice's three calls: the state is read
// when the page asks (made, refreshed) and again while Commander says it is
// busy, the switch is made only by its button and the help only by the
// "?". It names the device, never a service or an address.
func TestServiceNoticeCalls(t *testing.T) {
	js := strings.ReplaceAll(page(t, "service.js"), "\r\n", "\n")
	for want, n := range map[string]int{
		`api.call("service", { device: device })`:               1,
		`api.call("switchService", { device: device, on: on })`: 1,
		`api.call("serviceHelp", { device: device })`:           1,
		`switchService(c.on);`:                                  1,
		`switchService(`:                                        2, // the function and its one caller
	} {
		if got := strings.Count(js, want); got != n {
			t.Errorf("service.js has %s %d times, want %d", want, got, n)
		}
	}
	inOrder(t, "switchService", fnBody(t, js, "service.js", "switchService", "on"), []string{
		`if (sv.switching || sv.busy) {`,
		`sv.held = which();`,
		`sv.switching = true;`,
		`sv.failed = null;`,
		`sv.switching = false;`,
		`takeBusy(res);`,
		// A switch Commander did not make because the service was not ready
		// leaves no line.
		`var failure = res.ok || (res.busy && !res.failure) ? null : { on: on, kind: str(res.failure) };`,
	})
	inOrder(t, "takeBusy", fnBody(t, js, "service.js", "takeBusy", "res"), []string{
		`sv.busy = !!res.busy;`,
		`clearTimeout(sv.timer);`,
		`var ms = typeof res.busyMs === "number" && res.busyMs > 0 ? res.busyMs + 100 : LOOK_AGAIN_MS;`,
		`load();`,
	})
	if !strings.Contains(js, "var LOOK_AGAIN_MS = 2000;") {
		t.Error("service.js lacks LOOK_AGAIN_MS")
	}
	for _, bad := range []string{"https://", "github.com", "vendor-services", "BaseCampService", "logi_lamparray_service", "runas", "setInterval"} {
		if strings.Contains(js, bad) {
			t.Errorf("service.js contains %s", bad)
		}
	}
	html := page(t, "index.html")
	s := strings.Index(html, `src="service.js"`)
	if s < 0 || s > strings.Index(html, `src="displaypad.js"`) || s > strings.Index(html, `src="mouse.js"`) || s > strings.Index(html, `src="motherboard.js"`) {
		t.Errorf("index.html does not load service.js before the pages of the devices")
	}
}

// fnBody is the body of the function name(params) in js, indented by four
// spaces as the functions inside create are, or by two for the module's
// own.
func fnBody(t *testing.T, js, file, name, params string) string {
	t.Helper()
	for _, indent := range []string{"    ", "  "} {
		re := regexp.MustCompile(`(?s)\n` + indent + `function ` + name + `\(` + regexp.QuoteMeta(params) + `\) \{\n.*?\n` + indent + `\}\n`)
		if fn := re.FindString(js); fn != "" {
			return fn
		}
	}
	t.Fatalf("%s has no function %s(%s)", file, name, params)
	return ""
}

// inOrder checks that body holds every part of want, in that order.
func inOrder(t *testing.T, what, body string, want []string) {
	t.Helper()
	at := 0
	for _, w := range want {
		i := strings.Index(body[at:], w)
		if i < 0 {
			t.Errorf("%s lacks %s after the parts before it", what, w)
			return
		}
		at += i + len(w)
	}
}

func TestServiceSwitchResults(t *testing.T) {
	for _, device := range []string{"displaypad", "g703"} {
		var got []string
		runPage(t, `
 var lines = [];
 var service = CommanderService.create({el: el, call: function(){return Promise.resolve(answer);}}, {device:"`+device+`"});
 async function show(res, click) {
   answer = Object.assign({ok:true,service:"Example"},res);
   if (click) {
     find(service.card(),function(n){return n.className.includes("bpower");}).on.click();
   } else { service.load(); }
   await tick();
   var box = service.card();
   lines.push(box ? find(box,function(n){return n.tag==="p";}).textContent : "");
 }
 await show({state:"running"});
 await show({state:"running",manual:true,ok:false,failure:"notResponding"},true);
 await show({state:"running",manual:true});
 await show({state:"running"});
 await show({state:"running",ok:false,failure:"notResponding"},true);
 await show({state:"running",ok:false,failure:"manualFailed"},true);
 await show({state:"running",ok:false,failure:"other"},true);
 await show({state:"automatic",ok:false,failure:"other"},true);
 await show({state:"off"});
 await show({state:"off",ok:false,failure:"notResponding"},true);
 await show({state:"running",ok:false,failure:"notResponding",manual:true},true);
 await show({state:"off"});
 await show({state:"unreadable",ok:false,failure:"other"},true);
 await show({state:"off"});
 return lines;`, &got)
		phrase := serviceDevices[device].phrase
		running := phrase + " (Example) is running."
		partial := phrase + " is still running. It won't start with Windows anymore. Restart the PC to stop it."
		off := phrase + " (Example) is turned off."
		still := phrase + " wasn't turned off and is still running."
		auto := still + " It still starts with Windows."
		want := []string{
			running, partial, partial, running, auto, auto, still,
			phrase + " has stopped, but it still starts with Windows.", off,
			phrase + " wasn't turned on and is still off.", running, off,
			"Commander couldn't check whether " + phrase + " is running.", off,
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", device, got, want)
		}
	}
}
