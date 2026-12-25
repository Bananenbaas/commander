/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var D = window.CommanderButtonDraft;
  var words = window.CommanderButtonWords.page;

  function answered(res) {
    return res && typeof res === "object" ? res : {};
  }

  function sender(api, device, s) {
    function sideOf(side) {
      return { device: side.device, profile: side.profile, version: side.version, buttons: D.copy(D.sorted(side.buttons)) };
    }

    return {
      checks: function (list) {
        return D.pageChecks(list, !!s.saved && !(s.saved.states || []).length);
      },
      sides: function (own, waiting) {
        return (own ? [{ device: device.id, profile: s.profile, version: s.saved.version, buttons: own }] : []).concat(waiting).map(sideOf);
      },
      send: function (sides, several) {
        return several ? api.call("saveDeviceProfiles", { sides: sides }) : api.call("saveDeviceProfile", sides[0]);
      },
      readVersions: function (waiting) {
        waiting.forEach(function (side) {
          api.call("deviceProfile", { device: side.device, profile: side.profile }).then(function (res) {
            side.version = answered(res).version || side.version;
          }, function () {});
        });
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
      return s.waits() ? send(false) : Promise.resolve(true);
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
      s.saving = sending.send(sides, waiting.length > 0).then(function (res) {
        s.saving = null;
        if (mine !== s.shows) {
          return false;
        }
        res = answered(res);
        if (res.ok) {
          return done(res, sides);
        }
        if (res.changed) {
          return readAgain(waiting, again);
        }
        if (errorsIn(res).length && own && (!waiting.length || res.side === 0)) {
          return refuse(errorsIn(res));
        }
        return s.fail(sending.refused(res));
      }, function (err) {
        s.saving = null;
        return mine === s.shows && s.fail(sending.failed(err));
      });
      s.changed();
      return s.saving;
    }

    function done(res, sides) {
      sides.forEach(function (side, i) {
        if (s.saved && s.isShown(side)) {
          s.follow(s.saved.buttons, side.buttons);
          s.saved.version = versionOf(res, i);
          s.saved.buttons = side.buttons;
        }
      });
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

    function readAgain(waiting, again) {
      var mine = s.shows;
      sending.readVersions(waiting);
      return load().then(function (read) {
        if (mine !== s.shows) {
          return false;
        }
        if (read && !s.outside && !waiting.length && !again) {
          return s.waits() ? send(true) : true;
        }
        s.outside = true;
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

    function whenFree() {
      var runs = s.saving || s.placing && s.placing.done;
      return runs ? runs.then(whenFree) : Promise.resolve();
    }

    function saveButton(page, position, button, opened, begins) {
      var at = { page: page, position: position };
      var mine = Object.assign(D.copy(button), at);
      var from = opened || open(page, position);
      var bad = sending.checks([mine]);
      if (bad.length) {
        return Promise.resolve(answer("fields", "", bad));
      }
      return whenFree().then(function () {
        return !begins || begins() ? send(at, mine, from, false) : answer("gone");
      });
    }

    function keep(from, button) {
      if (from.shows === s.shows && s.saved) {
        s.outside = s.outside || !D.alike(stored(from), from.was);
        s.draft = D.without(s.draft, from).concat(D.copy(button));
        s.edit();
      }
    }

    function savedElsewhere(sides, res) {
      s.others = s.others.filter(function (other) {
        return !sides.some(function (side, i) {
          var is = side.device === other.device && side.profile === other.profile;
          other.version = is ? versionOf(res, i) : other.version;
          return is && D.same(side.buttons, other.buttons);
        });
      });
      s.changed();
    }

    function open(page, position) {
      s.opened = { page: page, position: position, shows: s.shows, clashes: s.clashes, was: D.copy(stored({ page: page, position: position })) };
      return s.opened;
    }

    function isStill(from) {
      return from.shows === s.shows && D.alike(stored(from), from.was);
    }

    function send(at, button, from, again) {
      if (from.shows !== s.shows) {
        return answer("gone");
      }
      if (!s.saved) {
        return answer("error", s.problem || sending.failed(words.noReason));
      }
      var now = stored(at);
      var alone = D.alike(now, D.find(s.draft, at.page, at.position));
      if (!D.alike(now, from.was) && !D.alike(now, button) || !alone && s.outside && s.clashes !== from.clashes) {
        return clashed(at, from);
      }
      var waiting = alone ? [] : s.others.concat(s.held || []);
      var list = D.sorted(D.without(alone ? s.saved.buttons : s.draft, at).concat(button));
      var bad = alone ? [] : sending.checks(list);
      if (bad.length) {
        return refuse(at, bad);
      }
      var sides = sending.sides(list, waiting);
      s.savingOne = true;
      s.saving = sending.send(sides, waiting.length > 0).then(function (res) {
        s.saving = null;
        s.savingOne = false;
        res = answered(res);
        if (from.shows !== s.shows) {
          if (res.ok) {
            savedElsewhere(sides, res);
          }
          return answer("gone");
        }
        if (res.ok) {
          return done(res, at, button, list, alone);
        }
        if (res.changed) {
          return readAgain(at, button, from, waiting, again, !alone);
        }
        return errorsIn(res).length && (!waiting.length || res.side === 0) ? refuse(at, errorsIn(res)) : answer("error", sending.refused(res));
      }, function (err) {
        s.saving = null;
        s.savingOne = false;
        return from.shows === s.shows ? answer("error", sending.failed(err)) : answer("gone");
      });
      return s.saving;
    }

    function clashed(at, from) {
      from.was = D.copy(stored(at));
      from.clashes = s.clashes;
      return answer("changed", words.changedOutside);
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

    function readAgain(at, button, from, waiting, again, all) {
      sending.readVersions(waiting);
      return load().then(function (read) {
        if (from.shows !== s.shows) {
          return answer("gone");
        }
        if (!read && s.problem) {
          return answer("error", s.problem);
        }
        return !read || again || waiting.length || all && s.outside ? clashed(at, from) : send(at, button, from, true);
      });
    }

    return { open: open, isStill: isStill, saveButton: saveButton, keep: keep };
  }

  function create(api, device, s, load) {
    var sending = sender(api, device, s);
    var one = buttonSaver(sending, s, load);
    return { save: saver(sending, s, load), open: one.open, isStill: one.isStill, saveButton: one.saveButton, keep: one.keep };
  }

  window.CommanderButtonSaves = { create: create };
})();
