/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var D = window.CommanderButtonDraft;
  var L = window.CommanderButtonLanding;
  var words = window.CommanderButtonWords.page;

  function create(device, s) {
    var history = new Map();
    var serial = 0;

    function stack() {
      if (!history.has(s.profile)) {
        history.set(s.profile, []);
      }
      return history.get(s.profile);
    }

    function key(spot) {
      return { page: spot.page, position: spot.position };
    }

    function at(list, spot) {
      return D.find(list, spot.page, spot.position);
    }

    function entry(before, spots, pairs) {
      var changes = spots.filter(function (spot) {
        return !D.alike(at(before, spot), at(s.draft, spot));
      }).map(function (spot) {
        return { page: spot.page, position: spot.position, was: at(before, spot), now: at(s.draft, spot) };
      });
      if (changes.length) {
        serial += 1;
        stack().push({ serial: serial, changes: D.copy(changes), pairs: (pairs || []).map(function (pair) {
          return { from: key(pair.from), to: key(pair.to) };
        }) });
      }
      s.edit();
    }

    function last() {
      var list = stack();
      while (list.length) {
        var step = list[list.length - 1];
        if (step.changes.every(function (spot) {
          return D.alike(at(s.draft, spot), spot.now);
        })) {
          return step;
        }
        list.pop();
      }
      return null;
    }

    function canUndo() {
      return !!s.saved && !s.saving && !!last();
    }

    function undo() {
      if (!canUndo()) {
        return null;
      }
      var step = stack().pop();
      var buttons = step.changes.map(function (spot) { return spot.was; }).filter(Boolean);
      s.draft = without(s.draft, step.changes).concat(buttons);
      relocate(step.pairs.map(function (pair) {
        return { from: pair.to, to: pair.from };
      }));
      s.edit();
      return buttons[0] || step.changes[0];
    }

    function without(list, spots) {
      return list.filter(function (one) {
        return !spots.some(function (spot) {
          return D.samePlace(one, spot);
        });
      });
    }

    function remove(spots) {
      var before = s.draft;
      s.draft = without(before, spots);
      s.faults = without(s.faults, spots);
      s.sending().forEach(function (one) {
        if (spots.some(function (spot) { return D.samePlace(one, spot); })) {
          one.page = one.position = -1;
        }
      });
      entry(before, spots);
    }

    function relocate(pairs) {
      s.faults.concat(s.sending()).forEach(function (one) {
        var pair = pairs.find(function (p) {
          return D.samePlace(p.from, one);
        });
        if (pair) {
          one.page = pair.to.page;
          one.position = pair.to.position;
        }
      });
    }

    function moveAll(pairs) {
      var before = s.draft;
      var again = false;
      s.draft = s.draft.map(function (button) {
        var pair = pairs.find(function (p) {
          return D.samePlace(p.from, button);
        });
        if (!pair || D.samePlace(pair.from, pair.to)) {
          return button;
        }
        var copy = Object.assign(D.copy(button), { page: pair.to.page, position: pair.to.position });
        delete copy.confirmOff;
        var saved = D.find(s.saved.buttons, copy.page, copy.position);
        if (D.holdingOff(button).length || saved && D.holdingOff(saved).length && D.sameButton(saved, copy)) {
          again = true;
        }
        return copy;
      });
      relocate(pairs);
      entry(before, pairs.reduce(function (all, pair) {
        return without(all, [pair.from, pair.to]).concat(pair.from, D.samePlace(pair.from, pair.to) ? [] : pair.to);
      }, []), pairs);
      s.leave(again ? [words.holdsAgain] : []);
    }

    function move(from, to) {
      if (!D.find(s.draft, from.page, from.position) || !D.hasPlace(device, to.page, to.position)) {
        return;
      }
      moveAll([{ from: from, to: to }, { from: to, to: from }]);
      s.land(to, false);
    }

    function copyAll(buttons, page, spots) {
      var copies = buttons.map(function (button, i) {
        var copy = Object.assign(D.copy(button), { page: page, position: spots[i] });
        delete copy.confirmOff;
        return copy;
      });
      var before = s.draft;
      s.draft = without(before, copies).concat(copies);
      s.faults = without(s.faults, copies);
      entry(before, copies);
    }

    function plan(mode, page, source, grab, target, replace) {
      var from = { columns: device.columns, position: grab, paste: mode === "paste", replace: replace };
      return L.landing(device, page, s.draft, source, from, target, mode === "move" && source[0].page === page);
    }

    function drop(mode, page, source, grab, target, replace) {
      var result = plan(mode, page, source, grab, target, replace);
      if (!result.spots.length) {
        s.say(words.noRoom(mode, source.length, result));
        return false;
      }
      var here = source[0].page;
      var goals = source.map(function (button, i) {
        return { from: button.position, to: result.spots[i] };
      });
      if (mode !== "move") {
        copyAll(source, page, result.spots);
      } else if (here !== page || goals.some(function (goal) { return goal.from !== goal.to; })) {
        moveAll((here === page ? L.moves(source, result.spots) : goals).map(function (pair) {
          return { from: { page: here, position: pair.from }, to: { page: page, position: pair.to } };
        }));
      }
      return result.spots;
    }

    return {
      move: move, plan: plan, drop: drop, remove: remove, entry: entry,
      canUndo: canUndo, undo: undo,
      checkpoint: function () {
        var through = serial;
        return function () {
          history.forEach(function (list, profile) {
            history.set(profile, list.filter(function (step) {
              return step.serial > through;
            }));
          });
          s.said = "";
        };
      },
      reset: function () {
        history.delete(s.profile);
      },
      clear: function () {
        history.clear();
        s.said = "";
      }
    };
  }

  window.CommanderButtonEdits = { create: create };
})();
