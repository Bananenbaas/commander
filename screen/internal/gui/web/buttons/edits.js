/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var D = window.CommanderButtonDraft;
  var L = window.CommanderButtonLanding;
  var words = window.CommanderButtonWords.page;

  function create(device, s, turnTo) {
    var history = window.CommanderButtonHistory.create(s);

    function key(spot) {
      return { page: spot.page, position: spot.position };
    }

    function entry(before, spots, pairs) {
      history.entry(before, spots, (pairs || []).map(function (pair) {
        return { from: key(pair.from), to: key(pair.to) };
      }));
      s.edit();
    }

    function goesBack(step) {
      var from = step.sides[0];
      return step.turned && from.profile !== s.profile && s.isThere(from) && !s.placing && !s.queued.length && !s.grabbed && turnTo(from.profile);
    }

    function undo() {
      var step = history.take();
      if (!step) {
        return null;
      }
      relocate(step.pairs.map(function (pair) {
        return { from: pair.to, to: pair.from };
      }));
      s.faults = s.faults.filter(function (fault) {
        return D.find(s.draft, fault.page, fault.position);
      });
      s.edit();
      var turned = goesBack(step);
      var side = turned ? step.sides[0] : history.shown(step);
      var first = side.changes.filter(function (spot) { return spot.was; })[0] || side.changes[0] || side.at;
      return { page: first.page, position: first.position, turned: turned };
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
      var again = 0;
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
        var there = D.find(before, copy.page, copy.position);
        var isBack = saved && D.holdingOff(saved).length && D.sameButton(saved, copy) && !(there && D.holdingOff(there).length);
        if (D.holdingOff(button).length || isBack) {
          again += 1;
        }
        return copy;
      });
      relocate(pairs);
      entry(before, pairs.reduce(function (all, pair) {
        return without(all, [pair.from, pair.to]).concat(pair.from, D.samePlace(pair.from, pair.to) ? [] : pair.to);
      }, []), pairs);
      s.leave(again ? [words.holdsAgain(again)] : []);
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
      canUndo: history.canUndo, undo: undo, sent: history.sent, rest: history.rest, reset: history.reset,
      sides: history.sides, pending: history.pending, pendingRead: history.pendingRead,
      checkpoint: function (sides) {
        var save = history.checkpoint(sides);
        return {
          merge: save.merge, failed: save.failed,
          passed: function (sides) {
            save.passed(sides);
            s.said = "";
          }
        };
      },
      clear: function () {
        history.clear();
        s.said = "";
      }
    };
  }

  window.CommanderButtonEdits = { create: create };
})();
