/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var D = window.CommanderButtonDraft;

  function isSameSide(a, b) {
    return a.device === b.device && a.profile === b.profile;
  }

  function without(list, spots) {
    return spots.reduce(D.without, list);
  }

  function at(list, spot) {
    return D.find(list, spot.page, spot.position);
  }

  function sideOf(who, before, now, spots) {
    return {
      device: who.device, profile: who.profile, file: now.file, at: { page: spots[0].page, position: spots[0].position },
      changes: spots.filter(function (spot) {
        return !D.alike(at(before, spot), at(now.buttons, spot));
      }).map(function (spot) {
        return D.copy({ page: spot.page, position: spot.position, was: at(before, spot), now: at(now.buttons, spot), base: at(now.base, spot) });
      })
    };
  }

  function touches(later, step) {
    return later.sides.some(function (one) {
      return step.sides.some(function (other) {
        return isSameSide(one, other) && one.changes.some(function (spot) {
          return other.changes.some(function (at) { return D.samePlace(at, spot); });
        });
      });
    });
  }

  function create(s) {
    var steps = [];
    var serial = 0;
    var resting = [];
    var sent = [];

    function own() {
      return { device: s.device, profile: s.profile };
    }

    function among(list, side) {
      return list.filter(function (one) { return isSameSide(one, side); })[0] || null;
    }

    function look(side) {
      if (isSameSide(side, own())) {
        return s.saved && { file: s.saved.file, buttons: s.draft, base: s.saved.buttons };
      }
      return among(s.others, side) || among(resting, side);
    }

    function add(sides, pairs) {
      var step = { sides: sides, pairs: pairs || [], turned: false };
      if (sides.some(function (side) { return side.changes.length; })) {
        serial += 1;
        step.serial = serial;
        steps.push(step);
      }
      return step;
    }

    function isAlive(step) {
      return step.sides.every(function (side) {
        var now = side.changes.length ? look(side) : null;
        return !side.changes.length || !!now && !D.isOther(side.file, now.file) && side.changes.every(function (spot) {
          return D.alike(at(now.buttons, spot), spot.now);
        }) && (step.sides.length < 2 || isSavedAsBefore(side, now));
      });
    }

    function isSavedAsBefore(side, now) {
      return side.changes.every(function (spot) {
        return D.alike(at(now.base, spot), spot.base);
      });
    }

    function isUnanswered(step) {
      return sent.some(function (save) { return step.serial <= save.through; });
    }

    function pending(side) {
      return sent.find(function (save) {
        return save.draft && among(save.sides, side);
      });
    }

    function updateBases(sides, through) {
      steps.forEach(function (step) {
        if (step.serial <= through) {
          return;
        }
        step.sides.forEach(function (side) {
          var saved = among(sides, side);
          (saved ? side.changes : []).forEach(function (spot) {
            spot.base = D.copy(at(saved.buttons, spot));
          });
        });
      });
    }

    function draftOf(save, side, base) {
      if (!save.draft) {
        return base;
      }
      return isSameSide(side, save.shown) ? save.draft : side.buttons;
    }

    function pendingRead(res, base) {
      var save = pending(own());
      var side = save && among(save.sides, own());
      if (!side) {
        return null;
      }
      var draft = draftOf(save, side, base.buttons);
      var matches = !D.isOther(base.file, res.file) && D.same(side.buttons, res.buttons);
      if (matches) {
        updateBases([side], save.through);
        if (isSameSide(side, save.shown)) {
          save.draft = side.buttons;
        }
      }
      return { draft: draft, buttons: side.buttons, matches: matches };
    }

    function waitsForLater(step) {
      return steps.some(function (later) {
        return later.serial > step.serial && touches(later, step) && (isAlive(later) || waitsForLater(later));
      });
    }

    function isWithoutASide(step) {
      return step.sides.some(function (side) {
        return side.changes.length > 0 && !isSameSide(side, own()) && !s.isThere(side);
      });
    }

    function concerns(side) {
      return function (step) {
        return !!among(step.sides, side);
      };
    }

    function last() {
      var mine = steps.filter(concerns(own()));
      while (mine.length) {
        var step = mine.pop();
        if (isUnanswered(step) || isWithoutASide(step)) {
          return null;
        }
        if (isAlive(step)) {
          return step;
        }
        if (waitsForLater(step)) {
          return null;
        }
        steps.splice(steps.indexOf(step), 1);
      }
      return null;
    }

    function rest(side) {
      resting = resting.filter(function (one) { return !isSameSide(one, side); });
      if (steps.some(concerns(side))) {
        resting.push(Object.assign({}, side, { clashed: false }));
      }
    }

    function restore(side) {
      if (!side.changes.length) {
        return;
      }
      var buttons = without(look(side).buttons, side.changes).concat(D.copy(side.changes.map(function (spot) { return spot.was; }).filter(Boolean)));
      if (isSameSide(side, own())) {
        s.draft = buttons;
        return;
      }
      var one = among(s.others, side) || Object.assign({}, among(resting, side));
      one.buttons = buttons;
      if (D.same(buttons, one.base) && !pending(one)) {
        s.others = s.others.filter(function (other) { return other !== one; });
        rest(one);
      } else if (s.others.indexOf(one) < 0) {
        s.others.push(one);
      }
    }

    function canUndo() {
      return !!s.saved && !s.saving && !!last();
    }

    return {
      canUndo: canUndo,
      entry: function (before, spots, pairs) {
        add([sideOf(own(), before, look(own()), spots)], pairs);
      },
      sent: function (before, spots, there, thereBefore, arrivals) {
        return add([sideOf(own(), before, look(own()), spots), sideOf(there, thereBefore, there, arrivals)]);
      },
      take: function () {
        var step = canUndo() ? last() : null;
        if (step) {
          steps.splice(steps.indexOf(step), 1);
          step.sides.forEach(restore);
        }
        return step;
      },
      shown: function (step) {
        return among(step.sides, own());
      },
      sides: function () {
        return steps.concat(sent).flatMap(function (one) { return one.sides; }).concat(resting, sent.map(function (save) { return save.shown; }));
      },
      pending: pending, pendingRead: pendingRead,
      checkpoint: function (sides) {
        var save = { through: serial, sides: sides, shown: own(), draft: s.draft };
        function end() {
          sent = sent.filter(function (one) { return one !== save; });
        }
        sent.push(save);
        return {
          merge: function (side, base, buttons) {
            var was = draftOf(save, side, base);
            return was === side.buttons ? buttons : D.rebase(was, buttons, side.buttons);
          },
          failed: function () {
            end();
            var same = s.others.filter(function (one) { return D.same(one.buttons, one.base) && !pending(one); });
            s.others = s.others.filter(function (one) { return same.indexOf(one) < 0; });
            same.forEach(rest);
          },
          passed: function (sides) {
            end();
            steps = steps.filter(function (step) { return step.serial > save.through; });
            updateBases(sides, save.through);
          }
        };
      },
      rest: rest,
      reset: function () {
        var mine = steps.filter(concerns(own()));
        var isKept = mine.some(function (step) { return step.sides.length > 1; });
        steps = steps.filter(function (step) {
          return mine.indexOf(step) < 0 || step.sides.length > 1 || isKept && isSavedAsBefore(step.sides[0], look(own()));
        });
      },
      clear: function () {
        steps = [];
        sent.forEach(function (save) { save.draft = null; });
        resting = [];
      }
    };
  }

  window.CommanderButtonHistory = { create: create };
})();
