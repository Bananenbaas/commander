/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var D = window.CommanderButtonDraft;

  function empty(device, page, buttons) {
    var free = [];
    for (var i = 0; i < device.rows * device.columns; i++) {
      if (D.hasPlace(device, page, i) && !D.find(buttons, page, i)) {
        free.push(i);
      }
    }
    return free;
  }

  function cell(position, columns) {
    return { row: Math.floor(position / columns), column: position % columns };
  }

  function shift(values, by, size) {
    return Math.max(-Math.min.apply(null, values), Math.min(by, size - 1 - Math.max.apply(null, values)));
  }

  function landing(device, page, buttons, source, grabbed, target, move) {
    var cells = source.map(function (button) {
      return cell(button.position, grabbed.columns);
    });
    var from = cell(grabbed.position, grabbed.columns);
    var free = move ? [] : empty(device, page, buttons);
    if (grabbed.paste) {
      if (grabbed.replace && source.length === 1 && D.hasPlace(device, page, target)) {
        return { spots: [target] };
      }
      if (free.indexOf(target) < 0) {
        target = free[0];
      }
    }
    var to = cell(target, device.columns);
    var down = to.row - from.row;
    var right = to.column - from.column;

    function shape(dy, dx) {
      return cells.map(function (at) {
        var row = at.row + dy;
        var column = at.column + dx;
        var position = row * device.columns + column;
        return column >= 0 && column < device.columns && D.hasPlace(device, page, position) ? position : -1;
      });
    }

    if (move) {
      down = shift(cells.map(function (at) { return at.row; }), down, device.rows);
      right = shift(cells.map(function (at) { return at.column; }), right, device.columns);
      var spots = shape(down, right);
      return spots.indexOf(-1) < 0 ? { spots: spots } : { spots: [], missing: true };
    }

    var at = free.indexOf(target);
    if (at < 0 || free.length < cells.length) {
      return { spots: [], taken: at < 0 && target !== undefined, room: free.length };
    }
    var together = shape(down, right);
    var fits = together.every(function (spot) {
      return free.indexOf(spot) >= 0;
    });
    return { spots: fits ? together : free.slice(at).concat(free.slice(0, at)).slice(0, source.length) };
  }

  function moves(source, spots) {
    var pairs = source.map(function (button, i) {
      return { from: button.position, to: spots[i] };
    });
    spots.forEach(function (position, i) {
      if (source.some(function (button) { return button.position === position; })) {
        return;
      }
      var back = source[i].position;
      while (spots.indexOf(back) >= 0) {
        back = source[spots.indexOf(back)].position;
      }
      pairs.push({ from: position, to: back });
    });
    return pairs;
  }

  function transferable(source, device) {
    return source.filter(function (button) {
      return device.can.value || !button.plugin || button.steps.length || button.state;
    });
  }

  function textBefore(button) {
    var at = button.pluginText.indexOf("{value}");
    return at < 0 ? "" : button.pluginText.slice(0, at).trim();
  }

  function hasName(button) {
    return !button.hideTitle && !!(button.title.trim() || textBefore(button));
  }

  function arrives(button, device) {
    var copy = D.copy(button);
    delete copy.confirmOff;
    if (device.can.value) {
      return copy;
    }
    copy.title = button.title || button.plugin && textBefore(button);
    if (button.plugin && !copy.title) {
      delete copy.pictureText;
    }
    return Object.assign(copy, { titleOnKey: false, plugin: "", pluginValue: "", pluginText: "" });
  }

  window.CommanderButtonLanding = { landing: landing, empty: empty, moves: moves, transferable: transferable, hasName: hasName, arrives: arrives };
})();
