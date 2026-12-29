/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var D = window.CommanderButtonDraft;
  var words = window.CommanderButtonWords.page;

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
      device: device.id, profile: -1, shows: 0, saved: null, draft: [], others: [], held: null, placing: null, queued: [], grabbed: null, saving: null,
      savedAs: null, savedOne: false, savingOne: false, outside: false, clashes: 0, opened: null, problem: "", error: "", left: "", said: "", faults: []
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
        fn({ page: at.page, position: at.position, positions: at.positions || [at.position] }, turn);
      });
    };
    s.sending = function () {
      return s.queued.concat(s.placing || []).flatMap(function (job) {
        return job.items;
      });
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
    s.isThere = function (side) {
      return api.targets().some(function (d) {
        return d.id === side.device && d.profiles.some(function (p) {
          return p.id === side.profile;
        });
      });
    };
    s.whereIs = function (side) {
      var name = nameOf(side) || words.thatProfile;
      return side.device === device.id ? name : words.on(name, api.names.inSentence(side.device));
    };
    s.pagesOf = function (id) {
      return (id === device.id ? device : window.CommanderButtonPlace.shapes[id]).pages.length;
    };
    s.say = function (text) {
      s.said = text;
      s.changed();
    };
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
      s.said = "";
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

    function merge(base, buttons, res, pending) {
      var now = res.buttons;
      if (pending && pending.matches) {
        return { buttons: D.rebase(pending.draft, buttons, now), clash: false };
      }
      var clash = D.clash(base, buttons, now);
      var draft = D.rebase(base, buttons, now);
      if (pending && !D.same(base, now)) {
        clash = clash || D.clash(base, pending.buttons, now) || D.clash(pending.draft, buttons, now);
        draft = D.rebase(pending.draft, buttons, draft);
      }
      return { buttons: draft, clash: clash };
    }

    function take(res) {
      var fresh = !s.saved || s.saved.version !== res.version;
      s.giveName(res, { device: device.id, profile: s.profile });
      var before = s.saved || s.held;
      var pending = before && s.edits.pendingRead(res, before);
      if (!before) {
        s.draft = D.copy(res.buttons);
      } else {
        var base = s.saved ? s.saved.buttons : s.held.base;
        var buttons = s.saved ? s.draft : s.held.buttons;
        var read = merge(base, buttons, res, pending);
        if (!fresh) {
          s.follow(base, res.buttons);
        } else if (read.clash || (s.held || s.edited() || pending) && D.isOther(before.file, res.file)) {
          s.outside = D.replaced(before, res) || s.outside || true;
          s.clashes += 1;
        }
        if (s.held) {
          s.outside = s.outside || s.held.clashed;
        }
        s.draft = read.buttons;
      }
      s.held = null;
      s.saved = res;
      s.problem = "";
      if (!s.edited() && !pending) {
        s.edits.reset();
      }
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
      var gone = s.placing || s.queued[0];
      var left = s.saved && {
        device: device.id, profile: s.profile, file: s.saved.file, name: s.saved.name, version: s.saved.version, states: s.saved.states || [],
        buttons: s.draft, base: s.saved.buttons, clashed: s.outside
      };
      if (s.edited() || left && s.edits.pending(left)) {
        keep.push(left);
      } else if (left) {
        s.edits.rest(left);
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
      s.said = s.problem = s.left = "";
      s.error = gone ? s.lostText(gone) : "";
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

  function create(api) {
    var device = api.device;
    var s = makeState(api, device);
    var read = reader(api, device, s);
    var edits = window.CommanderButtonEdits.create(device, s, function (profile) {
      return !!api.onPlaced && !!api.onPlaced(profile);
    });
    s.edits = edits;
    var sending = window.CommanderButtonSending.create(api, device, s);
    var saves = window.CommanderButtonSaves.create(api, device, s, read.load);

    function renumber(to, copied) {
      var sides = s.others.concat(s.held || [], copied, edits.sides(), s.queued.concat(s.placing || []).flatMap(function (job) {
        return [job.to].concat(job.clip || []);
      }));
      sides.forEach(function (side, i) {
        if (side.device === device.id && sides.indexOf(side) === i) {
          side.profile = to(side.profile);
        }
      });
      s.profile = to(s.profile);
      s.changed();
      if (known(s.profile) && !s.saving) {
        read.load();
      }
    }

    return {
      show: read.show, renumber: renumber,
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
      move: edits.move,
      plan: edits.plan,
      arrange: edits.drop,
      remove: edits.remove,
      canUndo: edits.canUndo,
      undo: edits.undo,
      said: function () {
        return s.said;
      },
      say: function (text) {
        if (s.said !== text) {
          s.say(text);
        }
      },
      device: device,
      whereIs: s.whereIs,
      place: sending.place,
      paste: sending.paste,
      pastes: sending.pastes,
      grab: sending.grab,
      grabbed: function () {
        return s.grabbed;
      },
      letGo: sending.letGo,
      drop: sending.drop,
      placed: function (at) {
        var one = s.placing || at && s.queued.filter(function (waiting) {
          return waiting.items.some(function (one) { return D.samePlace(one, at); });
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
        edits.clear();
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
