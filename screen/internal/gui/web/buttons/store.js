/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var D = window.CommanderButtonDraft;
  var words = window.CommanderButtonWords.page;
  var lost = window.CommanderButtonWords.place.changed;

  function known(profile) {
    return profile !== -1 && profile !== null && profile !== undefined && profile !== "";
  }

  function isTaken(outside) {
    return typeof outside === "object";
  }

  function makeState(api, device) {
    var told = [];
    var landing = [];
    var s = {
      profile: -1, shows: 0, saved: null, draft: [], others: [], held: null, placing: null, queued: [], grabbed: null, saving: null,
      savedAs: null, savedOne: false, savingOne: false, outside: false, clashes: 0, opened: null, problem: "", error: "", left: "", faults: []
    };

    s.isShown = function (side) {
      return side.device === device.id && side.profile === s.profile;
    };
    s.edited = function () {
      return !!s.saved && !D.same(s.draft, s.saved.buttons);
    };
    s.waits = function () {
      return s.others.length > 0 || !!s.held || s.edited();
    };
    s.dirty = function () {
      return !!s.placing || s.queued.length > 0 || s.waits();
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
    s.sending = function () {
      return s.queued.concat(s.placing || []);
    };
    s.follow = function (before, after) {
      (s.opened ? s.opened.places : []).forEach(function (at) {
        if (D.alike(D.find(before, at.page, at.position), at.was)) {
          at.was = D.copy(D.find(after, at.page, at.position));
        }
      });
      s.sending().concat(s.grabbed || []).forEach(function (one) {
        if (D.sameButton(D.find(before, one.page, one.position), one.was)) {
          one.was = D.copy(D.find(after, one.page, one.position));
        }
      });
    };
    s.nameOf = nameOf;
    s.notRead = function (side) {
      return words.notRead(nameOf(side), s.isShown(side) ? "" : api.names.inSentence(side.device));
    };
    s.giveName = function (res, side) {
      res.name = res.name === undefined ? nameOf(side) : res.name;
    };
    s.saysOwn = function (outside) {
      return isTaken(outside) ? words.tookPlace(outside.now, outside.was, api.names.inSentence(device.id)) : words.changedOutside;
    };
    s.changedOutside = function () {
      return changes().map(function (one) {
        return one.says;
      }).join(" ");
    };
    s.outsideText = function () {
      var all = changes();
      var changed = all.filter(function (one) { return !one.taken; });
      return all.filter(function (one) { return one.taken; }).map(function (one) {
        return one.says + " " + words.saveOrDiscardThere(one.taken.now, one.whose);
      }).concat(changed.map(function (one) { return one.says; }), changed.length ? words.saveOrDiscard : []).join(" ");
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
    s.leave = function (lines) {
      if (lines.length) {
        s.left = lines.join("\n");
        s.changed();
      }
    };

    function changes() {
      return (s.outside && s.waits() ? [{ taken: isTaken(s.outside) && s.outside, says: s.saysOwn(s.outside) }] : []).concat(s.others.filter(function (side) {
        return side.clashed;
      }).map(function (side) {
        var device = api.names.inSentence(side.device);
        var name = nameOf(side);
        var taken = isTaken(side.clashed) && side.clashed;
        return {
          taken: taken, whose: taken && taken.was,
          says: taken ? words.tookPlace(taken.now, taken.was, device) : name ? words.changedElsewhere(name, device) : words.goneElsewhere(device)
        };
      }));
    }

    function nameOf(side) {
      var profiles = api.targets().filter(function (d) {
        return d.id === side.device;
      }).map(function (d) {
        return d.profiles;
      })[0] || [];
      return (profiles.filter(function (p) {
        return p.id === side.profile;
      })[0] || { name: "" }).name;
    }

    return s;
  }

  function reader(api, device, s) {
    var reading = window.CommanderCommon.newest();
    var latest = Promise.resolve(false);

    function take(res) {
      var fresh = !s.saved || s.saved.version !== res.version;
      s.giveName(res, { device: device.id, profile: s.profile });
      if (!s.saved) {
        s.outside = !!s.held && (D.replaced(s.held, res) || s.held.clashed || D.isOther(s.held.file, res.file) || D.clash(s.held.base, s.held.buttons, res.buttons));
        s.draft = s.held ? D.rebase(s.held.base, s.held.buttons, res.buttons) : D.copy(res.buttons);
      } else {
        if (!fresh) {
          s.follow(s.saved.buttons, res.buttons);
        } else if (s.edited() && D.isOther(s.saved.file, res.file) || D.clash(s.saved.buttons, s.draft, res.buttons)) {
          s.outside = D.replaced(s.saved, res) || s.outside || true;
          s.clashes += 1;
        }
        s.draft = D.rebase(s.saved.buttons, s.draft, res.buttons);
      }
      s.held = null;
      s.saved = res;
      s.problem = "";
      s.changed(fresh);
    }

    function load(isOfTheSave) {
      var isNewest = reading();
      function failed(err) {
        if (!isNewest()) {
          return latest;
        }
        s.problem = api.plainError(s.notRead({ device: device.id, profile: s.profile }), err);
        s.changed();
        return false;
      }
      latest = api.call("deviceProfile", { device: device.id, profile: s.profile }).then(function (res) {
        if (!isNewest()) {
          return latest;
        }
        if (s.saving && s.saved && !isOfTheSave) {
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
      var gone = s.sending()[0];
      if (s.edited()) {
        keep.push({
          device: device.id, profile: s.profile, file: s.saved.file, name: s.saved.name, version: s.saved.version, states: s.saved.states || [],
          buttons: s.draft, base: s.saved.buttons, clashed: s.outside
        });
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
      s.queued = [];
      s.outside = false;
      s.problem = s.left = "";
      s.error = gone ? lost[gone.mode] : "";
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
    var cuts = {};
    function move(from, to) {
      if (!D.find(s.draft, from.page, from.position) || !D.hasPlace(device, to.page, to.position)) {
        return;
      }
      var before = s.draft;
      s.draft = D.swap(s.draft, from, to);
      s.faults.concat(s.sending()).forEach(function (one) {
        var went = D.samePlace(one, from) ? to : D.samePlace(one, to) ? from : one;
        Object.assign(one, { page: went.page, position: went.position });
      });
      s.edit();
      s.leave(holdsAgain(before, from, to) || holdsAgain(before, to, from) ? [words.holdsAgain] : []);
      s.land(to, false);
    }

    function holdsAgain(before, from, to) {
      var now = D.find(s.draft, to.page, to.position);
      return !!now && [D.find(before, from.page, from.position), D.find(s.saved.buttons, to.page, to.position)].some(function (was) {
        return !!was && D.holdingOff(was).length > 0 && D.sameButton(was, now);
      });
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
      s.sending().forEach(function (one) {
        if (D.samePlace(one, at)) {
          one.page = one.position = -1;
        }
      });
      s.edit();
    }

    function isNotAMoveOf(at) {
      return function (one) {
        return one.mode !== "move" || !D.samePlace(one, at);
      };
    }

    function place(mode, from, toDevice, toProfile, to) {
      var own = s.isShown({ device: toDevice, profile: toProfile });
      var button = D.find(s.draft, from.page, from.position);
      if (!s.saved || !button || own && mode !== "copy") {
        return Promise.resolve(false);
      }
      var mine = { page: from.page, position: from.position, mode: mode, was: D.copy(button) };
      to = Object.assign({ device: toDevice, profile: toProfile }, to);
      if (s.saving || s.placing) {
        return queue(mine, to);
      }
      s.error = s.left = "";
      return start(mine, to);
    }

    function start(mine, to) {
      s.placing = mine;
      mine.done = ask(mine, mine.mode, to, s.isShown(to));
      s.changed();
      return mine.done;
    }

    function queue(mine, to) {
      s.queued = (mine.mode === "move" ? s.queued.filter(isNotAMoveOf(mine)) : s.queued).concat(mine);
      mine.done = (s.saving || s.placing.done).then(function wake() {
        if (s.queued.indexOf(mine) < 0) {
          return false;
        }
        var first = s.saving || (s.placing || copyBefore(mine) || {}).done;
        if (first) {
          return first.then(wake);
        }
        s.queued = s.queued.filter(function (one) {
          return one !== mine;
        });
        return isStill(mine) ? start(mine, to) : lose(lost[mine.mode]);
      });
      s.changed();
      return mine.done;
    }

    function copyBefore(mine) {
      return mine.mode === "move" && s.queued.filter(function (one) {
        return one.mode === "copy" && D.samePlace(one, mine);
      })[0];
    }

    function isStill(mine) {
      var now = D.find(s.draft, mine.page, mine.position);
      return !!now && D.sameButton(mine.was, now);
    }

    function lose(text) {
      s.savedAs = null;
      s.error = s.error.indexOf(text) < 0 ? [s.error, text].filter(Boolean).join(" ") : s.error;
      s.changed();
      return false;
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
        if (isStill(at) && !D.same(s.draft, sent)) {
          return ask(at, mode, to, own);
        }
        s.placing = null;
        if (!isStill(at)) {
          return lose(lost[mode]);
        }
        if (!res || !res.ok || !Array.isArray(res.source) || !Array.isArray(res.target)) {
          return lose(res && res.error || api.plainError(s.notRead(to), words.noReason));
        }
        put(res, at, mode, to, other);
        return true;
      }, function (err) {
        if (s.placing !== at) {
          return false;
        }
        s.placing = null;
        return lose(api.plainError(s.notRead(to), err));
      });
    }

    function cutLine(title) {
      var one = words.textCut(title, 1);
      var before = cuts[one];
      var lines = s.left.split("\n");
      var isShown = !!before && lines.indexOf(before.line) >= 0;
      var count = isShown ? before.count + 1 : 1;
      var line = words.textCut(title, count);
      if (isShown) {
        s.left = lines.map(function (text) {
          return text === before.line ? line : text;
        }).join("\n");
      }
      cuts[one] = { line: line, count: count };
      return line;
    }

    function put(res, at, mode, to, other) {
      var button = D.find(s.draft, at.page, at.position);
      var where = other && to.device !== device.id;
      var error = s.error;
      var left = s.left;
      s.draft = other ? res.source : res.target;
      if (other && !other.buttons) {
        Object.assign(other, { device: to.device, profile: to.profile, file: res.file, name: s.nameOf(to), version: res.version, states: res.states || [], base: D.without(res.target, res) });
        s.others.push(other);
      }
      if (other) {
        other.buttons = res.target;
      }
      if (mode === "move") {
        s.faults = D.without(s.faults, at);
      }
      s.edit();
      var turn = !!other && to.device === device.id && !s.queued.length && !s.grabbed && !!api.onPlaced && !!api.onPlaced(to.profile);
      s.left = left;
      [
        res.labelDropped ? words.labelLeft(api.names.atStart(to.device), api.names.possessive(device.id)) : "",
        res.titleCut ? cutLine(D.find(res.target, res.page, res.position).title) : "",
        res.lightDropped ? words.lightLeft(where ? api.names.atStart(to.device) : "", res.lightDropped) : "",
        mode === "move" && D.holdingOff(button).length ? words.holdsAgain : ""
      ].forEach(function (line) {
        s.left = s.left.indexOf(line) < 0 ? [s.left, line].filter(Boolean).join("\n") : s.left;
      });
      if (error || s.left) {
        s.error = error;
        s.changed();
      }
      if (!other || turn) {
        s.land(res, turn);
      }
    }

    function grab(at) {
      s.grabbed = { page: at.page, position: at.position, shows: s.shows, was: D.copy(D.find(s.draft, at.page, at.position)) };
    }

    function letGo() {
      var at = s.grabbed;
      s.grabbed = null;
      return at;
    }

    function drop(mode) {
      var at = letGo();
      if (at.shows === s.shows && isStill(at)) {
        return { page: at.page, position: at.position };
      }
      lose(lost[mode]);
      return null;
    }

    return { move: move, copy: copy, remove: remove, place: place, grab: grab, letGo: letGo, drop: drop };
  }

  function create(api) {
    var device = api.device;
    var s = makeState(api, device);
    var read = reader(api, device, s);
    var places = placer(api, device, s);
    var saves = window.CommanderButtonSaves.create(api, device, s, read.load);

    return {
      show: read.show,
      refresh: function () {
        if (known(s.profile) && !s.saving && !(s.outside && s.waits())) {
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
      targetOf: function (toDevice, toProfile) {
        var side = { device: toDevice, profile: toProfile };
        var other = s.others.filter(function (one) {
          return one.device === toDevice && one.profile === toProfile;
        })[0];
        return s.isShown(side) && s.saved ? { buttons: s.draft, states: s.saved.states } : other;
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
      outside: s.outsideText,
      notes: function () {
        return (s.savedAs && (s.savedOne || !s.waits()) && device.notes ? device.notes(s.savedAs) : []).concat(s.left || []);
      },
      left: function () {
        return s.left;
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
      grab: places.grab,
      grabbed: function () {
        return s.grabbed;
      },
      letGo: places.letGo,
      drop: places.drop,
      placed: function (at) {
        var one = s.placing || at && s.queued.filter(function (waiting) {
          return D.samePlace(waiting, at);
        })[0];
        return one ? one.done.then(function (went) {
          return read.last().then(function () {
            return went;
          });
        }) : null;
      },
      dirty: s.dirty,
      save: saves.save,
      opened: saves.open,
      isStill: saves.isStill,
      saveButtons: saves.saveButtons,
      keep: saves.keep,
      discard: function () {
        s.placing = s.held = null;
        s.others = [];
        s.queued = [];
        s.outside = false;
        s.draft = s.saved ? D.copy(s.saved.buttons) : [];
        s.faults = [];
        s.edit();
      },
      onChange: s.onChange,
      onLand: s.onLand
    };
  }

  window.CommanderButtonStore = { create: create };
})();
