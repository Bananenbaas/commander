/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var D = window.CommanderButtonDraft;
  var words = window.CommanderButtonWords.page;

  function known(profile) {
    return profile !== -1 && profile !== null && profile !== undefined && profile !== "";
  }

  function answered(res) {
    return res && typeof res === "object" ? res : {};
  }

  function without(list, at) {
    return list.filter(function (b) {
      return b.page !== at.page || b.position !== at.position;
    });
  }

  function samePlace(a, b) {
    return a.page === b.page && a.position === b.position;
  }

  function makeState(device) {
    var told = [];
    var landing = [];
    var s = {
      profile: -1, shows: 0, saved: null, draft: [], others: [], held: null, placing: null, saving: null,
      savedAs: null, savedOne: false, savingOne: false, outside: false, problem: "", error: "", left: "", faults: []
    };

    s.isShown = function (side) {
      return side.device === device.id && side.profile === s.profile;
    };
    s.edited = function () {
      return !!s.saved && !D.same(s.draft, s.saved.buttons);
    };
    s.dirty = function () {
      return s.others.length > 0 || !!s.held || s.edited();
    };
    s.onChange = function (fn) {
      told.push(fn);
    };
    s.onLand = function (fn) {
      landing.push(fn);
    };
    s.changed = function (fresh) {
      told.forEach(function (fn) {
        fn(!!fresh);
      });
    };
    s.land = function (at, turn) {
      landing.forEach(function (fn) {
        fn({ page: at.page, position: at.position }, turn);
      });
    };
    s.edit = function () {
      s.savedAs = null;
      s.error = s.left = "";
      s.changed();
    };
    s.fail = function (text) {
      s.savedAs = null;
      s.left = "";
      s.error = text;
      s.changed();
      return false;
    };
    return s;
  }

  function reader(api, device, s) {
    var reading = window.CommanderCommon.newest();

    function take(res) {
      var fresh = !s.saved || s.saved.version !== res.version;
      if (!s.saved) {
        s.outside = !!s.held && !!s.held.version && s.held.version !== res.version;
        s.draft = D.copy(s.held ? s.held.buttons : res.buttons);
      } else {
        s.outside = s.outside || fresh && D.clash(s.saved.buttons, s.draft, res.buttons);
        s.draft = D.rebase(s.saved.buttons, s.draft, res.buttons);
      }
      s.held = null;
      s.saved = res;
      s.problem = "";
      s.changed(fresh);
    }

    function load() {
      var isNewest = reading();
      function failed(err) {
        if (isNewest()) {
          s.problem = api.plainError(words.notRead, err);
          s.changed();
        }
        return false;
      }
      return api.call("deviceProfile", { device: device.id, profile: s.profile }).then(function (res) {
        if (!isNewest() || s.saving && s.saved) {
          return false;
        }
        if (!res || !Array.isArray(res.buttons)) {
          return failed(words.noReason);
        }
        take(res);
        return true;
      }, failed);
    }

    function show(next) {
      if (next === s.profile) {
        return false;
      }
      var keep = s.others.concat(s.held || []);
      if (s.edited()) {
        keep.push({ device: device.id, profile: s.profile, version: s.saved.version, states: s.saved.states || [], buttons: s.draft });
      }
      reading();
      s.shows += 1;
      s.profile = next;
      s.held = keep.filter(s.isShown)[0] || null;
      s.others = keep.filter(function (side) {
        return side !== s.held;
      });
      s.saved = s.placing = s.savedAs = null;
      s.draft = [];
      s.faults = [];
      s.outside = false;
      s.problem = s.error = s.left = "";
      s.changed();
      if (known(next)) {
        load();
      }
      return true;
    }

    return { load: load, show: show };
  }

  function placer(api, device, s) {
    function move(from, to) {
      if (!D.find(s.draft, from.page, from.position) || !D.hasPlace(device, to.page, to.position)) {
        return;
      }
      s.draft = D.swap(s.draft, from, to);
      if (s.placing) {
        var went = samePlace(s.placing, from) ? to : samePlace(s.placing, to) ? from : s.placing;
        Object.assign(s.placing, { page: went.page, position: went.position });
      }
      s.faults = [];
      s.edit();
      s.land(to, false);
    }

    function copy(from, to) {
      var button = D.find(s.draft, from.page, from.position);
      if (!button || !D.hasPlace(device, to.page, to.position) || D.find(s.draft, to.page, to.position)) {
        return false;
      }
      s.draft = s.draft.concat(Object.assign(D.copy(button), { page: to.page, position: to.position }));
      s.edit();
      s.land(to, false);
      return true;
    }

    function remove(at) {
      s.draft = without(s.draft, at);
      s.faults = without(s.faults, at);
      s.edit();
    }

    function place(mode, from, toDevice, toProfile, to) {
      var own = s.isShown({ device: toDevice, profile: toProfile });
      if (!s.saved || s.placing || s.saving || !D.find(s.draft, from.page, from.position) || own && mode !== "copy") {
        return Promise.resolve(false);
      }
      s.placing = { page: from.page, position: from.position };
      s.placing.done = ask(s.placing, mode, Object.assign({ device: toDevice, profile: toProfile }, to), own);
      return s.placing.done;
    }

    function ask(at, mode, to, own) {
      var sent = D.copy(s.draft);
      var other = own ? null : s.others.filter(function (side) {
        return side.device === to.device && side.profile === to.profile;
      })[0] || {};
      var target = own ? { version: s.saved.version, buttons: sent, states: s.saved.states || [] } :
        other.buttons ? { version: other.version, buttons: other.buttons, states: other.states } : null;
      return api.call("placeButton", {
        mode: mode, device: device.id, profile: s.profile, page: at.page, position: at.position, source: sent, to: to, target: target
      }).then(function (res) {
        if (s.placing !== at) {
          return false;
        }
        var meanwhile = !D.same(s.draft, sent);
        if (meanwhile && D.find(s.draft, at.page, at.position)) {
          return ask(at, mode, to, own);
        }
        s.placing = null;
        if (meanwhile) {
          return false;
        }
        res = answered(res);
        if (!res.ok || !Array.isArray(res.source) || !Array.isArray(res.target)) {
          return s.fail(res.error || api.plainError(words.notRead, words.noReason));
        }
        put(res, at, mode, to, other);
        return true;
      }, function (err) {
        if (s.placing !== at) {
          return false;
        }
        s.placing = null;
        return s.fail(api.plainError(words.notRead, err));
      });
    }

    function put(res, at, mode, to, other) {
      s.draft = other ? res.source : res.target;
      if (other && !other.buttons) {
        Object.assign(other, { device: to.device, profile: to.profile, version: res.version, states: res.states || [] });
        s.others.push(other);
      }
      if (other) {
        other.buttons = res.target;
      }
      if (mode === "move") {
        s.faults = without(s.faults, at);
      }
      s.edit();
      var turn = !!other && to.device === device.id && !!api.onPlaced && !!api.onPlaced(to.profile);
      if (res.labelDropped) {
        s.left = words.labelLeft(api.names.possessiveAtStart(device.id), api.names.inSentence(to.device));
        s.changed();
      }
      if (!other || turn) {
        s.land(res, turn);
      }
    }

    return { move: move, copy: copy, remove: remove, place: place };
  }

  function sender(api, device, s) {
    function sideOf(side) {
      return { device: side.device, profile: side.profile, version: side.version, buttons: D.copy(D.sorted(side.buttons)) };
    }

    return {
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
      if (s.placing) {
        return s.placing.done.then(function () {
          return s.error ? false : save();
        });
      }
      return s.dirty() ? send(false) : Promise.resolve(true);
    }

    function send(again) {
      var own = s.edited();
      var waiting = s.others.concat(s.held || []);
      var bad = own ? D.pageChecks(s.draft) : [];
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
          s.saved.version = Array.isArray(res.versions) ? res.versions[i] : res.version;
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
          return s.dirty() ? send(true) : true;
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

    function saveButton(page, position, button, opened) {
      var at = { page: page, position: position };
      var mine = Object.assign(D.copy(button), at);
      var from = opened || open(page, position);
      var bad = D.pageChecks([mine]);
      if (bad.length) {
        return Promise.resolve(answer("fields", "", bad));
      }
      return whenFree().then(function () {
        return send(at, mine, from, false);
      });
    }

    function open(page, position) {
      return { shows: s.shows, was: D.copy(stored({ page: page, position: position })) };
    }

    function send(at, button, from, again) {
      if (from.shows !== s.shows) {
        return answer("gone");
      }
      if (!s.saved) {
        return answer("error", s.problem || sending.failed(words.noReason));
      }
      var now = stored(at);
      if (!D.alike(now, from.was) && !D.alike(now, button)) {
        return clashed(at, from);
      }
      var alone = D.alike(now, D.find(s.draft, at.page, at.position));
      var waiting = alone ? [] : s.others.concat(s.held || []);
      var list = D.sorted(without(alone ? s.saved.buttons : s.draft, at).concat(button));
      var bad = alone ? [] : D.pageChecks(list);
      if (bad.length) {
        return refuse(at, bad);
      }
      s.savingOne = true;
      s.saving = sending.send(sending.sides(list, waiting), waiting.length > 0).then(function (res) {
        s.saving = null;
        s.savingOne = false;
        res = answered(res);
        if (from.shows !== s.shows) {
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
      return answer("changed", words.changedOutside);
    }

    function refuse(at, list) {
      var elsewhere = list.filter(function (e) {
        return !samePlace(e, at);
      });
      if (elsewhere.length) {
        s.faults = without(s.faults, at).filter(function (e) {
          return !elsewhere.some(function (other) {
            return samePlace(e, other);
          });
        }).concat(elsewhere);
        s.changed();
      }
      return answer("fields", elsewhere.length ? words.needsAFix : "", list.filter(function (e) {
        return samePlace(e, at);
      }));
    }

    function done(res, at, button, list, alone) {
      s.saved.version = Array.isArray(res.versions) ? res.versions[0] : res.version;
      s.saved.buttons = D.copy(list);
      s.draft = alone ? without(s.draft, at).concat(D.copy(button)) : D.copy(list);
      s.faults = alone ? without(s.faults, at) : [];
      if (!alone) {
        s.others = [];
        s.held = null;
        s.outside = false;
      }
      s.error = s.left = "";
      s.savedAs = res;
      s.savedOne = true;
      s.changed();
      load();
      return answer("");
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

    return { open: open, saveButton: saveButton };
  }

  function create(api) {
    var device = api.device;
    var s = makeState(device);
    var read = reader(api, device, s);
    var places = placer(api, device, s);
    var sending = sender(api, device, s);
    var one = buttonSaver(sending, s, read.load);

    function drop() {
      s.placing = s.held = null;
      s.outside = false;
      s.draft = s.saved ? D.copy(s.saved.buttons) : [];
      s.faults = [];
      s.edit();
    }

    return {
      show: read.show,
      refresh: function () {
        if (known(s.profile) && !s.saving && !(s.outside && s.dirty())) {
          read.load();
        }
      },
      profile: function () {
        return s.profile;
      },
      saved: function () {
        return s.saved;
      },
      list: function () {
        return s.draft;
      },
      at: function (page, position) {
        return D.find(s.draft, page, position);
      },
      problem: function () {
        return s.problem;
      },
      error: function () {
        return s.error;
      },
      outside: function () {
        return s.outside && s.dirty();
      },
      notes: function () {
        return (s.savedAs && (s.savedOne || !s.dirty()) && device.notes ? device.notes(s.savedAs) : []).concat(s.left || []);
      },
      errorsAt: function (page, position) {
        return s.faults.filter(function (e) {
          return samePlace(e, { page: page, position: position });
        });
      },
      firstError: function () {
        return s.faults[0] || null;
      },
      move: places.move,
      copy: places.copy,
      remove: places.remove,
      place: places.place,
      dirty: s.dirty,
      save: saver(sending, s, read.load),
      opened: one.open,
      saveButton: one.saveButton,
      discard: function () {
        s.others = [];
        drop();
      },
      drop: function (gone) {
        s.others = s.others.filter(function (side) {
          return side.device === device.id || side.profile !== gone;
        });
        drop();
      },
      onChange: s.onChange,
      onLand: s.onLand
    };
  }

  window.CommanderButtonStore = { create: create };
})();
