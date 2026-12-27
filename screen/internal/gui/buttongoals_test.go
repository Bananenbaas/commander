// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"slices"
	"testing"
)

func TestGoalsOfSeveralButtons(t *testing.T) {
	setup := "var window = {};\n"
	for _, script := range []string{"words", "draft", "landing", "goals"} {
		setup += page(t, "buttons/"+script+".js")
	}
	got := pageSays(t, "buttons/goals.js", setup, nil, `
window.CommanderButtonGrid = { places: function (shape) {
	return Array.from({ length: shape.columns * shape.rows }, function (none, i) { return { position: i }; });
} };
var six = { id: "six", columns: 6, rows: 1, pages: [1], missing: [], can: { value: true } };
var three = { id: "three", columns: 3, rows: 2, pages: [1, 2], missing: [], can: { value: false } };
function button(position, more) {
	return Object.assign({ page: 1, position: position, title: "T" + position, steps: [{}], state: "", plugin: "", pluginText: "" }, more);
}
var speed = { title: "", plugin: "sc", pluginValue: "speed", pluginText: "Speed {value}", titleOnKey: true };
var list = [button(0), button(1, speed), button(3)];
var store = {
	at: function (page, position) { return page === 1 && list.find(function (b) { return b.position === position; }) || null; },
	opened: function () { return {}; }, isStill: function () { return false; }
};
function goals(mode, places) {
	return window.CommanderButtonGoals.create({ mode: mode, places: places.map(function (p) { return { page: 1, position: p }; }) }, { device: six }, store);
}
function at(shape, buttons, more) {
	return Object.assign({ shape: shape, page: 1, list: buttons, states: [], isHome: false, name: "The Three", profile: "DayZ", over: null }, more);
}
function usable(rules, here) {
	return [0, 1, 2, 3, 4, 5].filter(function (p) { return rules.takes(here, p); }).join("");
}
function drawn(rules, here) {
	var shows = rules.shows(here);
	return shows.list.filter(function (b) { return b.page === here.page; }).map(function (b) { return (b.title || "-") + "@" + b.position; }).sort().join(" ") + " | " + shows.lands;
}
var move = goals("move", [0, 1, 3]);
var home = at(six, list, { isHome: true });
out.push(move.heading, usable(move, home), drawn(move, home), drawn(move, Object.assign({}, home, { over: 2 })), move.says(home).line);
var copy = goals("copy", [0, 1, 3]);
out.push(copy.heading, usable(copy, home), copy.says(home).line, copy.says(home).problem);
var away = at(three, [button(2)]);
out.push(usable(copy, away), drawn(copy, away), copy.goal(away, 5).spots, copy.says(away).line, copy.says(away).lost);
var full = at(three, [0, 1, 2, 4].map(function (p) { return button(p); }));
out.push(usable(copy, full), copy.says(full).line, copy.says(at(six, full.list)).line, drawn(copy, full));
list[1].steps = [];
move = goals("move", [0, 1, 3]);
out.push(move.says(away).lost, move.goal(away, 3).spots, drawn(move, away));
out.push(goals("copy", [1, 3]).says(away).lost, move.says(at(six, [])).lost);
list[2].steps = [];
list[2].state = "gear";
move = goals("move", [0, 1, 3]);
out.push(move.says(away).problem, usable(move, away), move.says(at(three, [], { states: ["gear"] })).problem);
list[0] = button(0, Object.assign({ steps: [] }, speed));
out.push(goals("move", [0, 1]).says(away).problem, usable(goals("move", [0, 1]), away));
list = [0, 1, 2, 3, 4, 5].map(function (p) { return button(p); });
home = at(six, list, { isHome: true });
out.push(goals("move", [0, 1, 2, 3, 4, 5]).says(home).line, goals("copy", [0, 1]).says(home).line);
out.push(goals("move", [0, 1]).isStill());
list = list.slice(1);
`)
	want := []string{
		"Move 3 buttons to", "12345", "-@2 T0@1 T3@4 | 1,2,4", "-@3 T0@2 T3@5 | 2,3,5", "Choose a spot. The preview shows the result.",
		"Copy 3 buttons to", "245", "Choose an empty spot. The preview shows the result.", "",
		"01345", "Speed@1 T0@0 T2@2 T3@3 | 0,1,3", "5,0,1", "Choose an empty spot. The preview shows the result.",
		"The Three can't show plugin values, so that button shows only its name and icon.",
		"", "This page has only 2 empty spots. Choose another page or game profile.", "DayZ has only 2 empty spots. Choose another game profile.", "T0@0 T1@1 T2@2 T4@4 | ",
		"One button without steps stays where it is.", "3,4", "T0@0 T2@2 T3@1 | 0,1",
		"One button without steps is left out.", "",
		"Could not move 3 buttons. T3 has no steps. Add at least one first.", "", "",
		"The Three can't show plugin values, and these buttons do nothing when you press them. Add a step first.", "",
		"These buttons don't fit anywhere else on this page. Choose another game profile.", "DayZ has no empty spots. Choose another game profile.",
		"true",
	}
	if !slices.Equal(got, want) {
		t.Errorf("the goals gave %q, want %q", got, want)
	}
}
