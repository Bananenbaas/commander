/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var LEFT_AND_RIGHT = [
    { key: "ArrowLeft", by: -1, text: "Move left", keys: "Alt+\u2190" },
    { key: "ArrowRight", by: 1, text: "Move right", keys: "Alt+\u2192" }
  ];
  var NEW_PROFILE = "New game profile";
  var USE_SIDEBAR = "Use the sidebar's order";
  var OTHER_ORDER = "The sidebar has these profiles in a different order.";
  var NO_REASON = "The reason is unknown";

  function numbered(place) {
    return "Profile " + (place + 1);
  }

  function listed(names) {
    return names.length < 3 ? names.join(" and ") : names.slice(0, -1).join(", ") + ", and " + names[names.length - 1];
  }

  function hidden(n) {
    n.setAttribute("aria-hidden", "true");
    return n;
  }

  function slotsOf(all, max) {
    return Array.from({ length: max }, function (_, place) {
      var one = all.find(function (p) { return p.place === place; });
      return one ? one.id : null;
    });
  }

  function isSame(a, b) {
    return a.length === b.length && a.every(function (id, i) { return id === b[i]; });
  }

  function settled(slots, base) {
    var out = base.map(function (_, place) {
      return base.indexOf(slots[place]) < 0 ? null : slots[place] || null;
    });
    base.forEach(function (id, place) {
      if (id !== null && out.indexOf(id) < 0) {
        out[out[place] === null ? place : out.indexOf(null)] = id;
      }
    });
    return out;
  }

  function moved(slots, from, to) {
    var out = slots.slice();
    out[to] = slots[from];
    out[from] = slots[to];
    return out;
  }

  function changesOf(base, slots) {
    return slots.map(function (id, place) {
      return id !== null && base[place] !== id ? { id: id, place: place } : null;
    }).filter(Boolean);
  }

  function inOrder(slots, order) {
    var left = order.filter(function (id) { return slots.indexOf(id) >= 0; });
    return slots.map(function (id) {
      return id === null ? null : left.shift();
    });
  }

  var texts = {
    label: function (device) { return "the order of the profiles on " + device; },
    writes: function (names, device) { return "Saving writes the buttons and lighting of " + listed(names) + " to " + device + " again."; },
    changed: function (device) {
      return "The profiles on " + device + " were changed outside Commander since you moved them. Select Save to keep your order, or Discard to load the outside changes.";
    },
    free: function (place) { return numbered(place) + " isn't in use by Commander"; },
    called: function (device, name) { return "On " + device + " it's called " + name + "."; },
    until: "Commander doesn't change it until you put a game profile here.",
    use: function (place) { return "Use " + numbered(place).toLowerCase(); }
  };

  function createCard(o, use) {
    var el = o.el;
    var card = el("section", "section pcard");
    var head = el("h2", "");
    var about = el("p", "");
    var field = el("div", "field lfld");
    var label = el("label", "label-caps", "Game profile");
    var row = el("div", "row");
    var list = el("select", "binput");
    var go = el("button", "btn primary");
    var problem = el("p", "note error");
    var shape = "";
    var at = -1;
    label.htmlFor = list.id = "place-game";
    list.setAttribute("data-key", "profile:game");
    go.type = "button";
    go.setAttribute("data-key", "profile:use");
    problem.setAttribute("role", "status");
    [list, go].forEach(function (n) { row.appendChild(n); });
    [label, row].forEach(function (n) { field.appendChild(n); });
    [head, about, field, problem].forEach(function (n) { card.appendChild(n); });
    go.addEventListener("click", function () {
      if (go.getAttribute("aria-disabled") !== "true") {
        use(at, list.value);
      }
    });

    return function draw(place, name, games, is) {
      var now = JSON.stringify(games);
      var chosen = place === at ? list.value : "";
      if (now !== shape || place !== at) {
        shape = now;
        at = place;
        list.replaceChildren.apply(list, games.map(function (g) {
          var one = el("option", "", g.name);
          one.value = g.id;
          return one;
        }));
        list.value = games.some(function (g) { return g.id === chosen; }) ? chosen : games[0].id;
      }
      head.textContent = texts.free(place);
      about.textContent = (name ? texts.called(o.names.inSentence(o.device.id), name) + " " : "") + texts.until;
      go.textContent = is.busy ? "Adding" : texts.use(place);
      list.disabled = is.busy;
      window.CommanderSaveBar.busy([go], is.busy);
      if (problem.textContent !== is.problem) {
        problem.textContent = is.problem;
      }
      problem.hidden = !is.problem;
      return card;
    };
  }

  function createRow(o, on) {
    var el = o.el;
    var box = el("div", "chips places");
    var group = el("div", "places-group");
    var side = el("span", "places-side");
    var order = el("button", "bsmall", USE_SIDEBAR);
    var why = window.CommanderTips.help({ key: "about:profile:order", name: "About this order", text: OTHER_ORDER });
    var said = el("div", "places-said sr-only");
    group.setAttribute("role", "group");
    order.type = "button";
    order.setAttribute("data-key", "profile:order");
    order.setAttribute("aria-describedby", why.id);
    order.addEventListener("click", on.order);
    said.setAttribute("role", "status");
    side.appendChild(order);
    side.appendChild(why.node);
    [group, side, said].forEach(function (n) { box.appendChild(n); });

    function chipAt(place) {
      return group.querySelector('[data-key="profile:' + place + '"]');
    }

    var handles = window.CommanderRowOrder.moves(box, {
      item: ".chip", steps: LEFT_AND_RIGHT, quiet: function () {}, isHeld: on.isHeld, drop: on.move,
      rows: function () {
        return Array.from(group.children);
      },
      goal: on.goal,
      nameOf: function (chip) {
        return chip.querySelector(".name").textContent;
      }
    });

    function chipOf(place, one, is) {
      var chip = el("button", "chip" + (is.live ? " live" : ""));
      var now = is.live ? ", active on " + o.names.inSentence(o.device.id) : "";
      chip.type = "button";
      chip.setAttribute("data-key", "profile:" + place);
      chip.setAttribute("aria-pressed", is.shown ? "true" : "false");
      chip.appendChild(el("span", "sr-only", numbered(place) + "," + (one ? "" : " not in use")));
      chip.appendChild(hidden(el("span", "place", place + 1)));
      if (one) {
        var name = el("span", "name", one.name);
        name.title = one.name + now;
        chip.appendChild(name);
        if (is.takes) {
          is.takes(chip);
        }
      } else {
        chip.title = numbered(place) + ", not in use" + now;
        chip.appendChild(hidden(el("span", "free", "+")));
      }
      if (now) {
        chip.appendChild(el("span", "sr-only", now));
      }
      chip.place = { list: o.device.id, id: one ? one.id : place, isFixed: !one };
      if (one) {
        window.CommanderRowOrder.movable(chip, chip.place, LEFT_AND_RIGHT);
      }
      chip.addEventListener("click", function () {
        on.choose(place);
      });
      return chip;
    }

    return {
      node: box, chip: chipAt,
      say: function (text) {
        said.textContent = text;
      },
      offer: function (isOther) {
        side.hidden = !isOther;
      },
      draw: function (chips) {
        group.setAttribute("aria-label", "Profiles on " + o.names.inSentence(o.device.id));
        group.replaceChildren.apply(group, chips.map(function (c) { return chipOf(c.place, c.profile, c.is); }));
        handles.drawn();
      }
    };
  }

  function create(o) {
    var draft = null;
    var saving = null;
    var moving = null;
    var heldFocus = null;
    var note = "";
    var adding = false;
    var addError = "";
    var problem = o.el("p", "note error");
    var row = createRow(o, { choose: choose, move: move, goal: goal, order: useSidebar, isHeld: isHeld });
    var card = createCard(o, function (place, id) {
      use(place, id);
    });
    var saves = window.CommanderPageSave.create(Object.assign({}, o, { save: saveTracked }), "places:" + o.device.id, {
      dirty: isDirty, save: save, draw: o.render,
      ended: function () { saving = null; },
      say: function (text) { note = text; }
    });
    problem.setAttribute("role", "alert");

    function read() {
      return o.device.read(o.state() || {});
    }

    function base() {
      if (saving) {
        return saving.base;
      }
      var now = read();
      return now.isKnown || !draft ? slotsOf(now.all, now.max) : draft.base;
    }

    function slots() {
      return draft ? draft.slots : base();
    }

    function isDirty() {
      return !!draft;
    }

    function isHeld() {
      return !!saving || adding || o.isSaving();
    }

    function put(next) {
      var was = !!draft;
      var there = base();
      var now = read();
      var names = now.isKnown || !draft ? {} : draft.names;
      now.all.forEach(function (p) { names[p.id] = p.name; });
      draft = isSame(next, there) ? null : { slots: next, base: there, names: names, version: draft ? draft.version : now.version };
      if (was !== !!draft) {
        o.onDirtyChange(!!draft);
      }
    }

    function follow() {
      if (draft && !saving && read().isKnown) {
        put(settled(draft.slots, base()));
        note = draft ? note : "";
      }
    }

    function profileAt(place) {
      var id = slots()[place];
      return id === null || id === undefined ? null : read().all.find(function (p) { return p.id === id; }) || null;
    }

    function placeOf(id) {
      return typeof id === "string" ? slots().indexOf(id) : slots()[id] === null ? id : -1;
    }

    function shownPlace() {
      var at = o.shown().place;
      var id = base()[at];
      return id ? slots().indexOf(id) : at;
    }

    function goal(at, by) {
      var from = placeOf(at.id);
      var there = from < 0 ? undefined : slots()[from + by];
      return there === undefined ? null : there === null ? from + by : there;
    }

    function isOther() {
      var now = slots();
      return !isSame(now, inOrder(now, o.games().map(function (g) { return g.id; })));
    }

    function choose(place) {
      var id = slots()[place];
      if (place === shownPlace()) {
        return;
      }
      o.whenSaved(function () {
        var at = id === null ? place : slots().indexOf(id);
        var now = profileAt(at);
        addError = "";
        if (at >= 0) {
          o.show(at, !now || !now.isMade);
        }
      });
    }

    function change(next, focus) {
      note = "";
      put(next);
      o.render();
      var chip = row.chip(focus());
      if (chip) {
        chip.focus({ preventScroll: true });
      }
    }

    function move(at, to) {
      follow();
      var from = placeOf(at.id);
      var goes = placeOf(to);
      var one = profileAt(from);
      if (isHeld() || !one || goes < 0 || goes === from) {
        return;
      }
      change(moved(slots(), from, goes), function () { return goes; });
      row.say(one.name + ", " + (goes + 1) + " of " + slots().length);
    }

    function useSidebar() {
      if (!isHeld()) {
        change(inOrder(slots(), o.games().map(function (g) { return g.id; })), shownPlace);
      }
    }

    function use(place, id) {
      if (adding) {
        return;
      }
      var isThere = !!id && slots()[place] === id;
      o.whenSaved(function () {
        var was = o.shown();
        place = isThere ? slots().indexOf(id) : place;
        if (place < 0) {
          return;
        }
        adding = true;
        addError = "";
        o.render();
        (id && !isThere ? o.device.putOn(id, place) : o.call("newProfile", { place: place })).then(function (res) {
          adding = false;
          if (res && res.ok) {
            var is = o.shown();
            o.added(place, is.place === was.place && is.isFree === was.isFree);
            return;
          }
          failed(id, res && res.error || NO_REASON);
        }, function (err) {
          adding = false;
          failed(id, err);
        });
      });
    }

    function failed(id, why) {
      addError = o.plainError(id ? "Could not save" : "Could not add a profile", why);
      o.render();
    }

    function saveTracked(from, name, args, on) {
      return o.save(from, name, args, Object.assign({}, on, {
        failed: function (err, late) {
          moving = err.unanswered ? moving : null;
          return on.failed(err, late);
        },
        dropped: function () { moving = null; }
      }));
    }

    function arrive(one) {
      if (!one.isDone) {
        one.isDone = true;
        o.moved(one.was, one.now);
      }
      moving = moving === one ? null : moving;
    }

    function hold(within) {
      var isOn = o.isSaving() && (!!draft || !!saving);
      var at = document.activeElement;
      if (isOn && within.contains(at) && !at.closest(".places, .tabs, .savebar")) {
        heldFocus = at;
      }
      Array.from(within.children).forEach(function (n) {
        n.inert = isOn && !n.matches(".places, .tabs, .savebar");
      });
      if (!isOn && heldFocus) {
        var back = heldFocus.isConnected ? heldFocus : document.querySelector('[data-key="' + CSS.escape(heldFocus.getAttribute("data-key") || "") + '"]');
        heldFocus = null;
        if (back && (!at || at === document.body)) {
          back.focus({ preventScroll: true });
        }
      }
    }

    function save() {
      if (saving) {
        return saving.ends;
      }
      if (!draft) {
        return Promise.resolve(false);
      }
      var was = base();
      var sent = draft.slots;
      var args = { device: o.device.id, version: draft.version || read().version, places: changesOf(was, sent) };
      note = "";
      var mine = { was: was, now: sent, isDone: false };
      moving = moving || mine;
      saving = { base: was };
      saving.ends = saves.send("saveProfilePlaces", args, function (res) {
        if (res.ok) {
          o.device.moved(o.state(), args.places, res.version);
          arrive(mine);
          note = "";
          put(draft ? draft.slots : sent);
          if (draft) {
            draft.version = res.version;
          }
          o.render();
          return true;
        }
        moving = null;
        if (res.changed) {
          note = texts.changed(o.names.inSentence(o.device.id));
          if (draft) {
            draft.version = "";
          }
          o.readState();
          o.render();
          return false;
        }
        return saves.refused(res);
      });
      return saving.ends;
    }

    return {
      page: o.device.id, node: problem, dirty: isDirty, save: save,
      refresh: function () {},
      hold: hold,
      arrived: function () {
        var now = read();
        if (moving && !saving && now.isKnown && isSame(slotsOf(now.all, now.max), moving.now)) {
          arrive(moving);
        }
      },
      discard: function () {
        note = "";
        put(base());
      },
      label: function () {
        return texts.label(o.names.inSentence(o.device.id));
      },
      more: function () {
        var names = changesOf(base(), slots()).map(function (c) {
          return draft.names[c.id];
        });
        return names.length ? texts.writes(names, o.names.inSentence(o.device.id)) : "";
      },
      offer: function () {
        row.offer(isOther() && !isHeld());
      },
      lands: function (place) {
        var one = profileAt(base()[place] === null ? place : shownPlace());
        return one && one.isMade ? base().indexOf(one.id) : -1;
      },
      draw: function () {
        follow();
        var was = base();
        var live = o.active();
        var shown = shownPlace();
        row.draw(slots().map(function (id, place) {
          var one = profileAt(place);
          var from = id === null ? place : was.indexOf(id);
          return {
            place: place, profile: one, is: {
              live: from === live && (id !== null || was[place] === null), shown: place === shown,
              takes: one && one.isMade ? function (chip) { o.takeDrops(chip, from); } : null
            }
          };
        }));
        row.offer(isOther() && !isHeld());
        problem.textContent = note || (o.shown().isFree ? "" : addError);
        problem.hidden = !problem.textContent;
        return [problem, row.node];
      },
      card: function () {
        var there = slots();
        var place = shownPlace();
        var one = profileAt(place);
        return card(place, read().names[place] || "", one ? [{ id: one.id, name: one.name }] : [{ id: "", name: NEW_PROFILE }].concat(o.games().filter(function (g) {
          return there.indexOf(g.id) < 0;
        })), { busy: adding, problem: addError });
      }
    };
  }

  window.CommanderPlaces = { create: create };
})();
