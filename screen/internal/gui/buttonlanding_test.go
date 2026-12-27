// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"slices"
	"testing"
)

func TestButtonLanding(t *testing.T) {
	setup := "var window = {};\n" + page(t, "buttons/draft.js") + page(t, "buttons/landing.js")
	got := pageSays(t, "buttons/landing.js", setup, nil, `
var L = window.CommanderButtonLanding;
var shape = { columns: 3, rows: 4, pages: [1, 2], missing: [{ page: 2, position: 11 }] };
function buttons(positions) {
	return positions.map(function (position) { return { page: 1, position: position }; });
}
function land(from, grab, to, move, page, taken) {
	return L.landing(shape, page || 1, buttons(taken || from), buttons(from), { columns: 3, position: grab }, to, move);
}
out.push(land([0, 1, 4], 1, 9, true).spots);
out.push(land([0, 1, 4], 0, 11, true).spots);
out.push(land([0, 1, 4], 0, 10, true, 2).spots);
out.push(land([0, 1, 4], 1, 8, false).spots);
out.push(land([0, 1, 4], 0, 10, false).spots);
out.push(land([0, 1, 4], 0, 9, false, 2).spots);
out.push(land([0, 1], 0, 4, false, 1, [4]).taken);
out.push(land([0, 1], 0, 11, false, 1, [0,1,2,3,4,5,6,7,8,9,10]).room);
function paste(source, target, replace) {
	return L.landing(shape, 1, buttons([0, 1, 4]), buttons(source), { columns: 3, position: source[0], paste: true, replace: replace }, target, false);
}
out.push(paste([0], 4, true).spots);
out.push(paste([0], 4, false).spots);
out.push(paste([0, 3], 1, false).spots);
out.push(paste([0, 3], 6, false).spots);
out.push(L.moves(buttons([0, 1, 2]), [1, 2, 3]).map(function (p) { return p.from + ":" + p.to; }));
out.push(L.moves(buttons([0, 2]), [1, 3]).map(function (p) { return p.from + ":" + p.to; }));
`)
	want := []string{"6,7,10", "7,8,11", "", "7,8,11", "10,11,2", "9,10,0", "true", "1", "4", "2", "2,5", "6,9", "0:1,1:2,2:3,3:0", "0:1,2:3,1:0,3:2"}
	if !slices.Equal(got, want) {
		t.Errorf("landing gave %q, want %q", got, want)
	}
}
