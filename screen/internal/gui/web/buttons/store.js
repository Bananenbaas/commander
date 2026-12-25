/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var D = window.CommanderButtonDraft;
  var words = window.CommanderButtonWords.page;

  function known(profile) {
    return profile !== -1 && profile !== null && profile !== undefined && profile !== "";
  }

  function makeState(device) {
    var told = [];
    var landing = [];
    var s = {
      profile: -1, shows: 0, saved: null, draft: [], others: [], held: null, placing: null, saving: null,
      savedAs: null, savedOne: false, savingOne: false, outside: false, clashes: 0, opened: null, problem: "", error: "", left: "", faults: []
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
    s.follow = function (before, after) {
      var o = s.opened;
      if (o && D.alike(D.find(before, o.page, o.position), o.was)) {
        o.was = D.copy(D.find(after, o.page, o.position));
      }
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
    var latest = Promise.resolve(false);

    function take(res) {
      var fresh = !s.saved || s.saved.version !== res.version;
      if (!s.saved) {
        s.outside = !!s.held && !!s.held.version && s.held.version !== res.version;
        s.draft = D.copy(s.held ? s.held.buttons : res.buttons);
      } else {
        if (!fresh) {
          s.follow(s.saved.buttons, res.buttons);
        } else if (D.clash(s.saved.buttons, s.draft, res.buttons)) {
          s.outside = true;
          s.clashes += 1;
        }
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
        if (!isNewest()) {
          return latest;
        }
        s.problem = api.plainError(words.notRead, err);
        s.changed();
        return false;
      }
      latest = api.call("deviceProfile", { device: device.id, profile: s.profile }).then(function (res) {
        if (!isNewest()) {
          return latest;
        }
        if (s.saving && s.saved) {
          return false;
        }
        if (!res || !Array.isArray(res.buttons)) {
          return failed(words.noReason);
        }
        take(res);
        return true;
      }, failed);
      return latest;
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
      latest = Promise.resolve(false);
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

    return {
      load: load, show: show,
      last: function () {
        return latest;
      }
    };
  }

  function placer(api, device, s) {
    function move(from, to) {
      if (!D.find(s.draft, from.page, from.position) || !D.hasPlace(device, to.page, to.position)) {
        return;
      }
      s.draft = D.swap(s.draft, from, to);
      s.faults.concat(s.placing || []).forEach(function (one) {
        var went = D.samePlace(one, from) ? to : D.samePlace(one, to) ? from : one;
        Object.assign(one, { page: went.page, position: went.position });
      });
      s.edit();
      s.land(to, false);
    }

    function copy(from, to) {
      var button = D.find(s.draft, from.page, from.position);
      if (!button || !D.hasPlace(device, to.page, to.position) || D.find(s.draft, to.page, to.position)) {
        return false;
      }
      button = Object.assign(D.copy(button), { page: to.page, position: to.position });
      delete button.confirmOff;
      s.draft = s.draft.concat(button);
      s.edit();
      s.land(to, false);
      return true;
    }

    function remove(at) {
      s.draft = D.without(s.draft, at);
      s.faults = D.without(s.faults, at);
      s.edit();
    }

    function place(mode, from, toDevice, toProfile, to) {
      var own = s.isShown({ device: toDevice, profile: toProfile });
      var button = D.find(s.draft, from.page, from.position);
      if (!s.saved || !button || own && mode !== "copy") {
        return Promise.resolve(false);
      }
      if (s.saving || s.placing) {
        var shows = s.shows;
        var was = D.copy(button);
        return (s.saving || s.placing.done).then(function () {
          return shows === s.shows && D.alike(was, D.find(s.draft, from.page, from.position)) && place(mode, from, toDevice, toProfile, to);
        });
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
        if (!res || !res.ok || !Array.isArray(res.source) || !Array.isArray(res.target)) {
          return s.fail(res && res.error || api.plainError(words.notRead, words.noReason));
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
        s.faults = D.without(s.faults, at);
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

  function create(api) {
    var device = api.device;
    var s = makeState(device);
    var read = reader(api, device, s);
    var places = placer(api, device, s);
    var saves = window.CommanderButtonSaves.create(api, device, s, read.load);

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
      draftOf: function (toDevice, toProfile) {
        var side = { device: toDevice, profile: toProfile };
        var other = s.others.filter(function (one) {
          return one.device === toDevice && one.profile === toProfile;
        })[0];
        return s.isShown(side) && s.saved ? s.draft : other ? other.buttons : null;
      },
      read: read.last,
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
          return D.samePlace(e, { page: page, position: position });
        });
      },
      firstError: function () {
        return s.faults[0] || null;
      },
      move: places.move,
      copy: places.copy,
      remove: places.remove,
      place: places.place,
      placed: function () {
        return s.placing ? s.placing.done.then(function (went) {
          return read.last().then(function () {
            return went;
          });
        }) : null;
      },
      dirty: s.dirty,
      save: saves.save,
      opened: saves.open,
      saveButton: saves.saveButton,
      keep: saves.keep,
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
