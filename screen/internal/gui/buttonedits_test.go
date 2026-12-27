// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"slices"
	"testing"
)

func TestUndoOnTheButtonDraft(t *testing.T) {
	setup := "var window = {};\n"
	for _, script := range []string{"words", "draft", "landing", "history", "edits"} {
		setup += page(t, "buttons/"+script+".js")
	}
	got := pageSays(t, "buttons/edits.js", setup, nil, `
var D = window.CommanderButtonDraft;
var device = { columns: 3, rows: 2, pages: [1, 2], missing: [] };
var a = { page: 1, position: 0, title: "A", steps: [], confirmOff: { page: 1, position: 0, actions: ["one"] } };
var b = { page: 1, position: 1, title: "B", steps: [] };
var c = { page: 1, position: 2, title: "C", steps: [] };
var state = {
	device: "test", profile: 1, others: [], queued: [], saved: { buttons: [a, b, c] }, draft: D.copy([a, b, c]), faults: [],
	edit: function () {}, leave: function () {}, changed: function () {}, sending: function () { return []; }, say: function (text) { state.said = text; }
};
var ed = window.CommanderButtonEdits.create(device, state);
function here(position) { return D.find(state.draft, 1, position); }
function names() { return D.sorted(state.draft).map(function (b) { return b.title + b.position; }).join(" "); }
var source = D.copy([a, b]);
ed.drop("move", 1, source, 0, 1);
out.push(names(), !!here(1).confirmOff);
ed.remove([here(1), here(2)]);
out.push(names());
ed.undo();
out.push(names());
state.draft.push({ page: 1, position: 5, title: "D" });
ed.undo();
out.push(names(), !!here(0).confirmOff, ed.canUndo());
ed.drop("paste", 1, [a], 0, 1, true);
out.push(names(), !!here(1).confirmOff);
ed.undo();
out.push(names());
ed.drop("copy", 1, [a], 0, 4);
out.push(names(), !!here(4).confirmOff);
var saved = ed.checkpoint([]);
var sent = D.copy(state.draft);
ed.remove([here(0)]);
state.saved = { buttons: sent };
saved.passed([{ device: "test", profile: 1, buttons: sent }]);
ed.undo();
out.push(names(), ed.canUndo());
ed.remove([here(4)]);
ed.clear();
out.push(ed.canUndo(), names());
`)
	want := []string{
		"C0 A1 B2", "false", "C0", "C0 A1 B2", "A0 B1 C2 D5", "true", "false",
		"A0 A1 C2 D5", "false", "A0 B1 C2 D5", "A0 B1 C2 A4 D5", "false",
		"A0 B1 C2 A4 D5", "false", "false", "A0 B1 C2 D5",
	}
	if !slices.Equal(got, want) {
		t.Errorf("the draft gave %q, want %q", got, want)
	}
}

func TestMoveToAnotherPageOnTheButtonDraft(t *testing.T) {
	setup := "var window = {};\n"
	for _, script := range []string{"words", "draft", "landing", "history", "edits"} {
		setup += page(t, "buttons/"+script+".js")
	}
	got := pageSays(t, "buttons/edits.js", setup, nil, `
var D = window.CommanderButtonDraft;
var device = { columns: 3, rows: 2, pages: [1, 2], missing: [{ page: 2, position: 5 }] };
function button(page, position, title) { return { page: page, position: position, title: title, steps: [] }; }
var all = [button(1, 0, "A"), button(1, 1, "B"), button(1, 4, "C"), button(2, 0, "D")];
var state = {
	device: "test", profile: 1, others: [], queued: [], saved: { buttons: all }, draft: D.copy(all), faults: [button(1, 1, "fault")],
	edit: function () {}, leave: function () {}, changed: function () {}, sending: function () { return []; }, say: function (text) { state.said = text; }
};
var ed = window.CommanderButtonEdits.create(device, state);
function names() { return D.sorted(state.draft).map(function (b) { return b.title + b.page + b.position; }).join(" "); }
var source = D.copy([all[0], all[1]]);
out.push(ed.drop("move", 2, source, 0, 1), names(), state.faults[0].page + ":" + state.faults[0].position);
var at = ed.undo();
out.push(names(), at.page + ":" + at.position, ed.canUndo(), state.faults[0].page);
out.push(ed.drop("move", 2, source, 0, 0), state.said, names());
out.push(ed.drop("copy", 2, D.copy([all[0], all[1], all[2]]), 0, 1), names());
ed.undo();
out.push(names());
`)
	want := []string{
		"1,2", "C14 D20 A21 B22", "2:2", "A10 B11 C14 D20", "1:0", "false", "1",
		"false", "Could not move 2 buttons. The spot you chose is taken.", "A10 B11 C14 D20",
		"1,2,3", "A10 B11 C14 D20 A21 B22 C23", "A10 B11 C14 D20",
	}
	if !slices.Equal(got, want) {
		t.Errorf("the draft gave %q, want %q", got, want)
	}
}
