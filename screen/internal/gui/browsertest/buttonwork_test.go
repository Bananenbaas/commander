// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import "testing"

func init() {
	comparedTests = append(comparedTests, TestEveryButtonComesBackUnchanged, TestWhatAButtonIsWorkedOnAs, TestChangedWorkAsAButton, TestTidyWork)
}

func (p *page) work(script string) string {
	p.t.Helper()
	var got string
	p.js(`(function () {
		var D = window.CommanderButtonDraft, W = window.CommanderButtonWork;
		var d = { id: "test", columns: 3, rows: 2, ratio: 1, pages: [1], missing: [], frame: null, newTitle: { x: 0.5, y: 0.5 }, can: { value: true } };
		var at = { page: 1, position: 0 };
		var make = function (change) { return Object.assign(D.newButton(d, 1, 0), { title: "T", steps: [{ keys: ["A"] }] }, change); };
		var begin = function (change) { return W.begin(make(change), at, d); };
		var after = function (change, fn) {
			var was = make(change), work = W.begin(was, at, d);
			fn(work);
			var now = W.finish(work, d), out = {};
			Object.keys(now).forEach(function (k) {
				if (JSON.stringify(now[k]) !== JSON.stringify(was[k])) { out[k] = now[k]; }
			});
			return out;
		};
		var tidied = function (change, fn) {
			var work = begin(change);
			fn(work);
			W.tidy(work);
			return [work.when, work.confirmMs];
		};
		var gauge = { plugin: "gauges", pluginValue: "fuel", pluginText: "Fuel {value} left" };
		var image = { picture: "media/pictures/a.png", pictureZoom: 1.25, pictureX: 0.4, pictureY: 0.6 };
		return JSON.stringify(`+script+`);
	}())`, &got)
	return got
}

func TestEveryButtonComesBackUnchanged(t *testing.T) {
	p := open(t, screen{})
	for name, change := range byName(map[string]string{
		"nothing":                         `{}`,
		"no steps and no text":            `{"title":"","steps":[]}`,
		"a label":                         `{"label":"View"}`,
		"a color with alpha":              `{"color":"#00AAFF80"}`,
		"no color":                        `{"color":""}`,
		"two values":                      `{"plugin":"gauges","pluginValue":"fuel","pluginText":"{value} of {value}"}`,
		"a name and a value":              `{"plugin":"gauges","pluginValue":"fuel","pluginText":"Fuel {value} left"}`,
		"a name on its own line":          `{"plugin":"gauges","pluginValue":"fuel","pluginText":"Fuel\n{value}%"}`,
		"spaces around a value":           `{"plugin":"gauges","pluginValue":"fuel","pluginText":"  {value} "}`,
		"a name on two lines":             `{"plugin":"gauges","pluginValue":"fuel","pluginText":"Fuel\nleft {value}"}`,
		"a text without the value":        `{"plugin":"gauges","pluginValue":"fuel","pluginText":"Fuel"}`,
		"no text for the value":           `{"plugin":"gauges","pluginValue":"fuel","pluginText":"","hideTitle":true}`,
		"a value of a plugin that's gone": `{"plugin":"gone","pluginValue":"x","pluginText":"{value}"}`,
		"a value on a picture":            `{"plugin":"gauges","pluginValue":"fuel","picture":"media/pictures/a.png","hideTitle":true}`,
		"a text that is off":              `{"hideTitle":true,"titleColor":"#12AB90"}`,
		"a value whose text is off":       `{"plugin":"gauges","pluginValue":"fuel","pluginText":"Fuel {value} left","hideTitle":true}`,
		"no frame and a size of its own":  `{"frame":false,"symbolSize":45,"symbol":"media/symbols/a.png"}`,
		"a text on a picture":             `{"title":"Old","picture":"media/pictures/a.png","pictureZoom":1.25,"pictureX":0.4,"pictureY":0.6}`,
		"a picture without a crop":        `{"title":"","picture":"media/pictures/a.png"}`,
		"a font of its own":               `{"font":"media/fonts/example.ttf"}`,
		"a text that was moved":           `{"titleX":0.123,"titleY":0.877,"titleSize":"small"}`,
		"a text in the band":              `{"titleX":null,"titleY":null}`,
		"only an icon":                    `{"title":"","symbol":"media/symbols/a.png"}`,
		"held for 1.25 s":                 `{"confirmMs":1250}`,
		"while it's held":                 `{"hold":true}`,
		"holding off for an action":       `{"steps":[{"plugin":"sc","action":"eject"}],"confirmOff":{"page":1,"position":0,"actions":[{"plugin":"sc","action":"eject"}]}}`,
		"a status light and a step":       `{"state":"Radio","steps":[{"keys":["A"]}]}`,
		"only a status light":             `{"state":"Radio","steps":[]}`,
		"a step without a form":           `{"steps":[{}]}`,
		"arguments":                       `{"steps":[{"run":"a.exe","args":["two words","x"]}]}`,
		"a field of a later version":      `{"later":{"deep":[1,2]}}`,
	}) {
		if got := p.work(`after(` + change + `, function () {})`); got != "{}" {
			t.Errorf("%s came back with %s", name, got)
		}
	}
	same(t, "a button that was not there", p.work(`D.same([W.finish(W.begin(null, at, d), d)], [D.newButton(d, 1, 0)])`), "true")
	same(t, "a button on another place", p.work(`(function (b) { return [b.page, b.position, b.title]; }(W.finish(W.begin(make({}), { page: 1, position: 4 }, d), d)))`), `[1,4,"T"]`)
	same(t, "the button itself after its work changed", p.work(`(function (b) {
		var work = W.begin(b, at, d);
		work.steps[0].keys.push("B");
		work.text = "U";
		return [b.title, b.steps, work.kept.steps];
	}(make({})))`), `["T",[{"keys":["A"]}],[{"keys":["A"]}]]`)
}

func TestWhatAButtonIsWorkedOnAs(t *testing.T) {
	p := open(t, screen{})
	for script, want := range byName(map[string]string{
		`(function (w) { return [w.show, w.text, w.color, w.when, w.confirmMs, w.steps, w.by]; }(W.begin(null, at, d)))`: `["","","#00AAFF","press",0,[],{"text":"","name":"","symbol":"","steps":""}]`,
		`begin({}).show`:    `"text"`,
		`begin(gauge).show`: `"plugin"`,
		`begin(Object.assign({}, gauge, image)).show`:                                                                                            `"picture"`,
		`begin(image).picture`:                                                                                                                   `{"path":"media/pictures/a.png","zoom":1.25,"x":0.4,"y":0.6}`,
		`begin(image).over`:                                                                                                                      `""`,
		`begin(Object.assign({ pictureText: true }, image)).over`:                                                                                `"text"`,
		`begin(Object.assign({ pictureText: true }, image, gauge)).over`:                                                                         `"plugin"`,
		`begin(gauge).value`:                                                                                                                     `{"plugin":"gauges","id":"fuel","name":"Fuel","gap":" ","space":" ","after":"left","whole":null}`,
		`begin(Object.assign({}, gauge, { pluginText: "Fuel level\n{value}%" })).value`:                                                          `{"plugin":"gauges","id":"fuel","name":"Fuel level","gap":"\n","space":"","after":"%","whole":null}`,
		`begin(Object.assign({}, gauge, { pluginText: "{value}" })).value`:                                                                       `{"plugin":"gauges","id":"fuel","name":"","gap":"\n","space":" ","after":"","whole":null}`,
		`begin(Object.assign({}, gauge, { pluginText: "" })).value`:                                                                              `{"plugin":"gauges","id":"fuel","name":"","gap":"\n","space":" ","after":"","whole":null}`,
		`begin(Object.assign({}, gauge, { pluginText: "{value} of {value}" })).value`:                                                            `{"plugin":"gauges","id":"fuel","name":"","gap":"\n","space":" ","after":"","whole":"{value} of {value}"}`,
		`begin(Object.assign({}, gauge, { pluginText: "Fuel" })).value.whole`:                                                                    `"Fuel"`,
		`[begin({}).asText, begin(gauge).asText, begin(Object.assign({}, gauge, { pluginText: "" })).asText]`:                                    `[true,true,false]`,
		`begin({ steps: [{ keys: ["A"] }], state: "Radio" }).steps`:                                                                              `[{"keys":["A"]},{"state":"Radio"}]`,
		`[begin({ hold: true }).when, begin({ confirmMs: 1250 }).when, begin({}).when]`:                                                          `["while","after","press"]`,
		`begin({ confirmMs: 1250 }).confirmMs`:                                                                                                   `1250`,
		`begin({ symbol: "a.png" }).by`:                                                                                                          `{"text":"kept","name":"","symbol":"kept","steps":"user"}`,
		`begin(Object.assign({}, gauge, { title: "", steps: [] })).by`:                                                                           `{"text":"","name":"kept","symbol":"","steps":""}`,
		`[W.showsSomething(W.begin(null, at, d)), W.showsSomething(begin({})), W.showsSomething(begin({ title: " " }))]`:                         `[false,true,false]`,
		`[W.showsSomething(begin({ title: "", symbol: "a.png" })), W.showsSomething(begin(gauge)), W.showsSomething(begin(image))]`:              `[true,true,true]`,
		`[{}, { symbol: "a.png" }].map(function (more) { return W.showsSomething(begin(Object.assign({}, gauge, { pluginText: "" }, more))); })`: `[false,true]`,
		`["plugin", "picture"].map(function (s) { return W.showsSomething(Object.assign(begin({}), { show: s })); })`:                            `[false,false]`,
	}) {
		same(t, script, p.work(script), want)
	}
}

func TestChangedWorkAsAButton(t *testing.T) {
	p := open(t, screen{})
	for script, want := range byName(map[string]string{
		`after({}, function (w) { w.text = "Lights"; })`:                                                                                 `{"title":"Lights"}`,
		`after({ symbol: "a.png" }, function (w) { w.show = "picture"; w.picture.path = "b.png"; })`:                                     `{"title":"","symbol":"","picture":"b.png"}`,
		`after(image, function (w) { w.show = "text"; })`:                                                                                `{"picture":"","pictureZoom":null,"pictureX":null,"pictureY":null}`,
		`after(image, function (w) { w.show = "text"; w.show = "picture"; })`:                                                            `{}`,
		`after(image, function (w) { w.picture.zoom = 2; w.picture.x = 0.5; })`:                                                          `{"pictureZoom":2,"pictureX":0.5}`,
		`after(image, function (w) { w.over = "text"; w.text = "Sky"; })`:                                                                `{"title":"Sky","pictureText":true}`,
		`after(Object.assign({ pictureText: true }, image), function (w) { w.over = ""; })`:                                              `{"title":""}`,
		`after({}, function (w) { w.show = "plugin"; Object.assign(w.value, { plugin: "gauges", id: "fuel", name: "Fuel" }); })`:         `{"title":"","plugin":"gauges","pluginValue":"fuel","pluginText":"Fuel\n{value}"}`,
		`after(gauge, function (w) { w.value.name = "Tank"; })`:                                                                          `{"pluginText":"Tank {value} left"}`,
		`after(gauge, function (w) { w.value.name = ""; w.value.after = ""; })`:                                                          `{"pluginText":"{value}"}`,
		`after(gauge, function (w) { w.value.whole = "{value}/{value}"; })`:                                                              `{"pluginText":"{value}/{value}"}`,
		`after(gauge, function (w) { w.asText = false; })`:                                                                               `{"hideTitle":true}`,
		`after(gauge, function (w) { w.asText = false; w.show = "picture"; w.picture.path = "b.png"; }).pluginText`:                      `""`,
		`after({}, function (w) { w.asText = w.frame = false; w.symbolSize = 80; w.titleColor = "#12AB90"; })`:                           `{"frame":false,"hideTitle":true,"symbolSize":80,"titleColor":"#12AB90"}`,
		`after(Object.assign({}, gauge, { pluginText: "", hideTitle: true }), function (w) { w.asText = true; })`:                        `{"pluginText":"{value}","hideTitle":false}`,
		`after(Object.assign({}, gauge, { pluginText: "", hideTitle: true }), function (w) { w.asText = true; w.value.name = "Tank"; })`: `{"pluginText":"Tank\n{value}","hideTitle":false}`,
		`after(gauge, function (w) { w.value.whole = ""; })`:                                                                             `{"pluginText":"{value}"}`,
		`after(gauge, function (w) { w.show = "text"; })`:                                                                                `{"plugin":"","pluginValue":"","pluginText":""}`,
		`after({}, function (w) { w.when = "after"; w.confirmMs = 1000; })`:                                                              `{"confirmMs":1000}`,
		`after({ confirmMs: 1250 }, function (w) { w.when = "while"; })`:                                                                 `{"hold":true,"confirmMs":0}`,
		`after({}, function (w) { w.steps = [{ state: "Radio" }]; })`:                                                                    `{"steps":[],"state":"Radio"}`,
		`after({ state: "Radio" }, function (w) { w.steps.pop(); })`:                                                                     `{"state":""}`,
		`(function (w) { w.symbol = "a.png"; return W.finish(w, d).symbol; }(W.begin(null, at, d)))`:                                     `"a.png"`,
	}) {
		same(t, script, p.work(script), want)
	}
	same(t, "a value on a device that shows none", p.work(`(function (w) {
		return W.finish(w, Object.assign({}, d, { can: { value: false } })).plugin;
	}(begin(gauge)))`), `"gauges"`)
}

func TestTidyWork(t *testing.T) {
	p := open(t, screen{})
	for script, want := range byName(map[string]string{
		`tidied({ hold: true }, function () {})`:                                                               `["while",0]`,
		`tidied({ hold: true }, function (w) { w.steps.push({ waitMs: 5 }); })`:                                `["press",0]`,
		`tidied({ hold: true }, function (w) { w.steps.push({ state: "Radio" }); })`:                           `["while",0]`,
		`tidied({ hold: true }, function (w) { w.steps = [{ open: "a" }]; })`:                                  `["press",0]`,
		`tidied({ confirmMs: 1500 }, function (w) { w.steps.push({ waitMs: 5 }); })`:                           `["after",1500]`,
		`tidied({ confirmMs: 1500 }, function (w) { w.steps = [{ state: "Radio" }]; })`:                        `["press",0]`,
		`tidied({ confirmMs: 1500 }, function (w) { w.steps = []; })`:                                          `["press",0]`,
		`tidied({ confirmMs: 1500 }, function (w) { var s = w.steps; w.steps = []; W.tidy(w); w.steps = s; })`: `["after",1500]`,
		`tidied({ hold: true }, function (w) { var s = w.steps; w.steps = []; W.tidy(w); w.steps = s; })`:      `["while",0]`,
	}) {
		same(t, script, p.work(script), want)
	}
}
