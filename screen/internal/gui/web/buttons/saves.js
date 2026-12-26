/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var D = window.CommanderButtonDraft;
  var words = window.CommanderButtonWords.page;

  function answered(res) {
    return res && typeof res === "object" ? res : {};
  }

  function sender(api, device, s, load) {
    function sideOf(side) {
      return { device: side.device, profile: side.profile, version: side.version, buttons: D.copy(D.sorted(side.buttons)) };
    }

    function took(sides, res) {
      sides.forEach(function (side, i) {
        if (s.saved && s.isShown(side)) {
          s.follow(s.saved.buttons, side.buttons);
          s.saved.version = versionOf(res, i);
          s.saved.buttons = side.buttons;
        }
      });
    }

    function readOther(side) {
      return api.call("deviceProfile", { device: side.device, profile: side.profile }).then(function (res) {
        res = answered(res);
        if (!Array.isArray(res.buttons)) {
          return { problem: api.plainError(s.notRead(side), words.noReason) };
        }
        s.giveName(res, side);
        var taken = D.replaced(side, res);
        var clash = D.isOther(side.file, res.file) || D.clash(side.base, side.buttons, res.buttons);
        Object.assign(side, {
          file: res.file, name: res.name, version: res.version, states: res.states || [], buttons: D.rebase(side.base, side.buttons, res.buttons), base: res.buttons, clashed: taken || side.clashed || clash
        });
        return { clash: clash };
      }, function (err) {
        return { problem: api.plainError(s.notRead(side), err) };
      });
    }

    function shownAgain(sides, res) {
      took(sides, res);
      s.outside = false;
      sides.forEach(function (side, i) {
        if (s.held && s.isShown(side)) {
          Object.assign(s.held, { version: versionOf(res, i), base: side.buttons, clashed: false });
        }
      });
      load();
    }

    return {
      checks: function (list) {
        return D.pageChecks(list, !!s.saved && !(s.saved.states || []).length);
      },
      sides: function (own, waiting) {
        return (own ? [{ device: device.id, profile: s.profile, version: s.saved.version, buttons: own }] : []).concat(waiting).map(sideOf);
      },
      send: function (sides, several, on) {
        return several ? api.save("buttons", "saveDeviceProfiles", { sides: sides }, on) : api.save("buttons", "saveDeviceProfile", sides[0], on);
      },
      hold: function (going, one) {
        s.savingOne = one;
        s.saving = going.finally(function () {
          s.saving = null;
          s.savingOne = false;
        });
        return s.saving;
      },
      readOthers: function () {
        return Promise.all(s.others.map(readOther)).then(function (all) {
          return { problem: all.map(function (one) { return one.problem; }).filter(Boolean)[0] || "", clash: all.some(function (one) { return one.clash; }) };
        });
      },
      took: took,
      savedElsewhere: function (sides, res) {
        s.others = s.others.filter(function (other) {
          return !sides.some(function (side, i) {
            var is = side.device === other.device && side.profile === other.profile;
            if (is) {
              Object.assign(other, { version: versionOf(res, i), base: side.buttons, clashed: false });
            }
            return is && D.same(side.buttons, other.buttons);
          });
        });
        if (sides.some(s.isShown)) {
          shownAgain(sides, res);
        }
        s.changed();
      },
      refused: function (res) {
        var list = errorsIn(res);
        return api.plainError(words.notSaved, list.length ? list[0].message : res.error || words.noReason);
      },
      failed: function (err) {
        return api.plainError(words.notSaved, err);
      }
    };
  }

  function versionOf(res, i) {
    return Array.isArray(res.versions) ? res.versions[i] : res.version;
  }

  function errorsIn(res) {
    return Array.isArray(res.errors) ? res.errors : [];
  }

  function saver(sending, s, load) {
    function refuse(list) {
      s.faults = list.map(function (e) {
        return { page: e.page, position: e.position, field: e.field, step: e.step, message: e.message };
      });
      return s.fail(words.needsAFix);
    }

    function save() {
      if (s.saving) {
        return s.savingOne ? s.saving.then(save) : s.saving;
      }
      var first = s.placing || s.queued[0];
      if (first) {
        return first.done.then(function () {
          return s.error ? false : save();
        });
      }
      return s.waits() ? sending.hold(send(false), false) : Promise.resolve(true);
    }

    function send(again) {
      var own = s.edited();
      var waiting = s.others.concat(s.held || []);
      var bad = own ? sending.checks(s.draft) : [];
      if (bad.length) {
        return Promise.resolve(refuse(bad));
      }
      var mine = s.shows;
      var sides = sending.sides(own ? s.draft : null, waiting);
      s.error = "";
      s.faults = [];
      var said = "";
      function took(res, late) {
        res = answered(res);
        s.error = late && s.error === said ? "" : s.error;
        if (res.ok && (late || mine !== s.shows)) {
          if (late && mine === s.shows) {
            s.savedAs = res;
            s.savedOne = false;
          }
          s.draft = late && own && mine === s.shows && !s.edited() ? D.copy(sides[0].buttons) : s.draft;
          sending.savedElsewhere(sides, res);
          return true;
        }
        if (res.ok) {
          return done(res, sides);
        }
        if (res.changed) {
          return readAgain(again || late);
        }
        if (mine === s.shows && errorsIn(res).length && own && (!waiting.length || res.side === 0)) {
          return refuse(errorsIn(res));
        }
        return s.fail(sending.refused(res));
      }
      function failed(err) {
        said = sending.failed(err);
        return s.fail(said);
      }
      var sent = sending.send(sides, waiting.length > 0, { waits: s.waits, again: sendWaiting(s.outsideText()), took: took, failed: failed });
      s.changed();
      return sent;
    }

    function sendWaiting(seen) {
      return function () {
        return s.waits() ? s.outsideText() === seen && send(false) : true;
      };
    }

    function done(res, sides) {
      sending.took(sides, res);
      s.others = [];
      s.held = null;
      s.outside = false;
      s.left = "";
      s.savedAs = res;
      s.savedOne = false;
      s.changed();
      load();
      return true;
    }

    function readAgain(again) {
      return Promise.all([load(true), sending.readOthers()]).then(function (got) {
        var others = got[1];
        if (others.problem) {
          return s.fail(others.problem);
        }
        if (got[0] && !s.outside && !others.clash && !again) {
          return s.waits() ? send(true) : true;
        }
        s.outside = s.outside || !others.clash;
        s.changed();
        return false;
      });
    }

    return save;
  }

  function buttonSaver(sending, s, load) {
    function answer(kind, text, errors) {
      return { ok: !kind, kind: kind, errors: errors || [], text: text || "" };
    }

    function stored(at) {
      return s.saved ? D.find(s.saved.buttons, at.page, at.position) : null;
    }

    function whenFree(then) {
      var runs = s.saving || s.placing && s.placing.done;
      return runs ? runs.then(function () {
        return whenFree(then);
      }) : then();
    }

    function saveButton(page, position, button, opened, begins, whenLate) {
      var at = { page: page, position: position };
      var mine = Object.assign(D.copy(button), at);
      var from = opened || open(page, position);
      var bad = sending.checks([mine]);
      if (bad.length) {
        return Promise.resolve(answer("fields", "", bad));
      }
      return Promise.resolve(whenFree(function () {
        return !begins || begins() ? sending.hold(Promise.resolve(send(at, mine, from, false, whenLate)), true) : answer("gone");
      }));
    }

    function keep(from, button) {
      if (from.shows === s.shows && s.saved) {
        s.outside = D.replaced(from, s.saved) || s.outside || D.isOther(from.file, s.saved.file) || !D.alike(stored(from), from.was);
        s.draft = D.without(s.draft, from).concat(D.copy(button));
        s.edit();
      }
    }

    function open(page, position) {
      s.opened = {
        page: page, position: position, file: s.saved ? s.saved.file : "", name: s.saved ? s.saved.name : "", shows: s.shows, clashes: s.clashes, was: D.copy(stored({ page: page, position: position }))
      };
      return s.opened;
    }

    function isStill(from) {
      return from.shows === s.shows && D.alike(stored(from), from.was);
    }

    function send(at, button, from, again, whenLate) {
      if (from.shows !== s.shows) {
        return answer("gone");
      }
      if (!s.saved) {
        return answer("error", s.problem || sending.failed(words.noReason));
      }
      var now = stored(at);
      var alone = D.alike(now, D.find(s.draft, at.page, at.position));
      if (isChanged(at, button, from) || !alone && s.outside && s.clashes !== from.clashes) {
        return clashed(at, from);
      }
      var waiting = alone ? [] : s.others.concat(s.held || []);
      var list = D.sorted(D.without(alone ? s.saved.buttons : s.draft, at).concat(button));
      var bad = alone ? [] : sending.checks(list);
      if (bad.length) {
        return refuse(at, bad);
      }
      var sides = sending.sides(list, waiting);
      var outside = alone && s.outside;
      function tookLate(res) {
        if (res.ok) {
          s.draft = D.rebase(s.saved.buttons, s.draft, list);
          s.savedAs = res;
          s.savedOne = true;
          sending.savedElsewhere(sides, res);
          s.outside = outside;
          lookAtHolding(at, button);
          return answer("");
        }
        return res.changed ? readAgain(at, button, from, true, !alone, whenLate) : took(res, false);
      }
      function took(res, late) {
        res = answered(res);
        if (late && from.shows === s.shows) {
          return Promise.resolve(tookLate(res)).then(function (now) {
            whenLate.took(now, button);
          });
        }
        if (from.shows !== s.shows) {
          if (res.ok) {
            sending.savedElsewhere(sides, res);
          }
          return answer("gone");
        }
        if (res.ok) {
          return done(res, at, button, list, alone);
        }
        if (res.changed) {
          return readAgain(at, button, from, again, !alone, whenLate);
        }
        return errorsIn(res).length && (!waiting.length || res.side === 0) ? refuse(at, errorsIn(res)) : answer("error", sending.refused(res));
      }
      function failed(err, late) {
        var now = from.shows === s.shows ? answer("error", sending.failed(err)) : answer("gone");
        return late ? whenLate.took(now, button) : now;
      }
      return sending.send(sides, waiting.length > 0, { waits: whenLate.waits, took: took, failed: failed, again: function () {
        return send(at, button, from, false, whenLate);
      } });
    }

    function clashed(at, from, text) {
      var taken = !!s.saved && D.replaced(from, s.saved);
      from.was = D.copy(stored(at));
      from.file = s.saved ? s.saved.file : from.file;
      from.name = s.saved ? s.saved.name : from.name;
      from.clashes = s.clashes;
      return answer("changed", text || s.saysOwn(taken || s.outside));
    }

    function isChanged(at, button, from) {
      return !!s.saved && D.isOther(from.file, s.saved.file) || !D.alike(stored(at), from.was) && !D.alike(stored(at), button);
    }

    function refuse(at, list) {
      var elsewhere = list.filter(function (e) {
        return !D.samePlace(e, at);
      });
      if (elsewhere.length) {
        s.faults = D.without(s.faults, at).filter(function (e) {
          return !elsewhere.some(function (other) {
            return D.samePlace(e, other);
          });
        }).concat(elsewhere);
        s.changed();
      }
      return Object.assign(answer("fields", elsewhere.length ? words.needsAFix : "", list.filter(function (e) {
        return D.samePlace(e, at);
      })), { other: elsewhere[0] || null });
    }

    function done(res, at, button, list, alone) {
      s.saved.version = versionOf(res, 0);
      s.saved.buttons = D.copy(list);
      s.draft = alone ? D.without(s.draft, at).concat(D.copy(button)) : D.copy(list);
      s.faults = alone ? D.without(s.faults, at) : [];
      if (!alone) {
        s.others = [];
        s.held = null;
        s.outside = false;
      }
      s.error = s.left = "";
      s.savedAs = res;
      s.savedOne = true;
      s.changed();
      lookAtHolding(at, button);
      return answer("");
    }

    function lookAtHolding(at, button) {
      var mine = s.shows;
      load().then(function (read) {
        if (read && mine === s.shows && D.holdingOff(button).length && !D.holdingOff(stored(at) || {}).length) {
          s.faults = D.without(s.faults, at).concat({ page: at.page, position: at.position, field: "confirm", step: -1, message: window.CommanderButtonWords.danger.notOff });
          s.changed();
        }
      });
    }

    function readAgain(at, button, from, again, all, whenLate) {
      return Promise.all([load(true), all ? sending.readOthers() : {}]).then(function (got) {
        var problem = !got[0] && s.problem || got[1].problem;
        if (from.shows !== s.shows) {
          return answer("gone");
        }
        if (got[1].clash) {
          s.outside = !!s.saved && D.replaced(from, s.saved) || s.outside || isChanged(at, button, from);
          return clashed(at, from, [problem].concat(s.changedOutside()).filter(Boolean).join(" "));
        }
        if (problem) {
          return answer("error", problem);
        }
        return !got[0] || again || all && s.outside ? clashed(at, from) : send(at, button, from, true, whenLate);
      });
    }

    return { open: open, isStill: isStill, saveButton: saveButton, keep: keep };
  }

  function create(api, device, s, load) {
    var sending = sender(api, device, s, load);
    var one = buttonSaver(sending, s, load);
    return { save: saver(sending, s, load), open: one.open, isStill: one.isStill, saveButton: one.saveButton, keep: one.keep };
  }

  window.CommanderButtonSaves = { create: create };
})();
