/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var DEVICE = "everest";
  var F = window.CommanderFields;
  var P = window.CommanderEverestDockPic;
  var SAYS = {
    away: ["The media dock isn't attached.", "It will get your changes when you attach it."],
    last: function (menu) { return menu + " is the only menu that's on. Turn on another menu first."; },
    seconds: function (min, max) { return "Enter a time of " + min + " to " + max + " seconds."; },
    saved: "Saved.",
    whole: "These settings are for the media dock itself. This applies to all game profiles."
  };
  var MENUS = [
    { id: "clock", name: "Clock" }, { id: "profile", name: "Profile" }, { id: "lighting", name: "Lighting mode" },
    { id: "volume", name: "Volume" }, { id: "brightness", name: "Brightness" }, { id: "pcInfo", name: "PC Info" }
  ];
  var CLOCKS = { digital: "Digital", analog: "Analog" };
  var SHOWS = {
    clock: "Clock", stopwatch: "Stopwatch", timer: "Timer", volume: "Volume", brightness: "Brightness", cpu: "CPU", gpu: "GPU",
    disk: "Disk", internet: "Internet", memory: "Memory", picture: "Picture on the dock", apm: "APM counter"
  };
  var TIMES = { screensaver: "screensaverAfter", screenOff: "screenOffAfter" };

  function key(name) {
    return DEVICE + ":" + name;
  }

  function copy(settings) {
    return Object.assign({}, settings, { menus: Object.assign({}, settings.menus) });
  }

  function same(a, b) {
    return Object.keys(a).every(function (k) {
      return typeof a[k] === "object" ? same(a[k], b[k]) : a[k] === b[k];
    });
  }

  function setMark(node, name, value) {
    if (value) {
      node.setAttribute(name, value);
    } else {
      node.removeAttribute(name);
    }
  }

  function flip(el, name, label, onFlip) {
    var made = F.flip({ key: key(name), text: "", onFlip: onFlip });
    made.node.setAttribute("aria-label", label);
    return {
      node: made.node,
      set: function (on, off) {
        made.set(on);
        made.node.disabled = off;
        F.setText(made.node.lastChild, on ? "On" : "Off");
      }
    };
  }

  function menuCard(el, kit, page) {
    var card = kit.card("", "Menu");
    var rows = el("div", "evmenus");
    var last = el("p", "note");
    last.id = "everest-last-menu";
    var flips = MENUS.map(function (m) {
      var row = el("div", "evmenurow");
      var it = flip(el, "menu:" + m.id, m.name, function () {
        page.menu(m.id);
      });
      row.append(P.icon(m.id), el("span", "evmenuname", m.name), it.node);
      rows.appendChild(row);
      return it;
    });
    var color = el("input", "lcolor");
    var label = el("label", "label-caps", "Menu color");
    color.type = "color";
    color.id = "everest-menu-color";
    label.htmlFor = color.id;
    color.setAttribute("data-key", key("menuColor"));
    color.addEventListener("change", function () {
      page.edit(function (d) {
        d.menuColor = color.value.toUpperCase();
      });
    });
    card.append(rows, last, kit.field(label, color));
    return {
      node: card,
      set: function (now, off) {
        var on = MENUS.filter(function (m) { return now.menus[m.id]; });
        MENUS.forEach(function (m, i) {
          var only = on.length === 1 && on[0] === m;
          flips[i].set(now.menus[m.id], off);
          setMark(flips[i].node, "aria-disabled", only && "true");
          setMark(flips[i].node, "aria-describedby", only && last.id);
        });
        F.setText(last, on.length === 1 ? SAYS.last(on[0].name) : "");
        last.hidden = on.length !== 1;
        F.setValue(color, now.menuColor.toLowerCase());
        color.disabled = off;
      }
    };
  }

  function timed(el, kit, page, name, title) {
    var time = TIMES[name];
    var input = F.text({
      key: key(time), onInput: function (text) {
        page.type(time, text);
      }
    });
    var error = el("p", "note error");
    var after = el("span", "evafter");
    var row = el("div", "evtimed");
    var it = flip(el, name, title, function () {
      page.turn(name, time);
    });
    input.classList.add("evseconds");
    input.inputMode = "numeric";
    input.setAttribute("aria-label", title + " after, in seconds");
    input.addEventListener("change", function () {
      page.look(time);
    });
    error.id = "everest-" + name + "-error";
    after.append(el("span", "muted", "after"), input, el("span", "muted", "seconds"));
    row.append(it.node, after);
    var node = kit.field(el("span", "label-caps", title), row, error);
    return {
      node: node, input: input,
      set: function (now, typed, wrong, off) {
        it.set(now[name], off);
        after.hidden = !now[name];
        input.disabled = off;
        if (typed === undefined && document.activeElement !== input || typed !== undefined && !wrong) {
          F.setValue(input, typed === undefined ? now[time] : typed);
        }
        F.setText(error, wrong || "");
        error.hidden = !wrong;
        setMark(input, "aria-invalid", wrong && "true");
        setMark(input, "aria-describedby", wrong && error.id);
      }
    };
  }

  function screenCard(el, kit, page) {
    var card = kit.card("", "Clock and screen");
    var controls = el("div", "lctl");
    var clock = F.choice({
      key: key("clock"), options: Object.keys(CLOCKS).map(function (id) { return { id: id, name: CLOCKS[id] }; }),
      onPick: function (id) {
        page.edit(function (d) { d.clock = id; });
      }
    });
    var clockName = el("span", "label-caps", "Clock");
    var saver = timed(el, kit, page, "screensaver", "Screensaver");
    var off = timed(el, kit, page, "screenOff", "Turn the screen off");
    var shows = F.list({
      key: key("screensaverShows"), onPick: function (id) {
        page.edit(function (d) { d.screensaverShows = id; });
      }
    });
    var showsName = el("label", "label-caps", "Screensaver shows");
    shows.node.id = "everest-screensaver-shows";
    showsName.htmlFor = shows.node.id;
    clockName.id = "everest-clock-label";
    clock.node.setAttribute("role", "group");
    clock.node.setAttribute("aria-labelledby", clockName.id);
    var showsField = kit.field(showsName, shows.node);
    controls.append(kit.field(clockName, clock.node), saver.node, showsField, off.node);
    card.appendChild(controls);
    return {
      node: card, inputs: { screensaverAfter: saver.input, screenOffAfter: off.input },
      set: function (now, offered, typed, wrong, locked) {
        clock.set(now.clock);
        clock.node.querySelectorAll("button").forEach(function (b) { b.disabled = locked; });
        saver.set(now, typed.screensaverAfter, wrong.screensaverAfter, locked);
        off.set(now, typed.screenOffAfter, wrong.screenOffAfter, locked);
        shows.set(offered.concat(offered.includes(now.screensaverShows) ? [] : now.screensaverShows).map(function (id) {
          return { id: id, name: SHOWS[id] };
        }), now.screensaverShows);
        shows.node.disabled = locked;
        showsField.hidden = !now.screensaver;
      }
    };
  }

  function stage(el) {
    var box = el("div", "lstage");
    var board = el("div", "lboard evdials");
    var drawn = "";
    box.appendChild(board);
    return {
      node: box,
      set: function (now, picked) {
        var is = JSON.stringify([now, picked]);
        if (is === drawn) {
          return;
        }
        drawn = is;
        var menus = MENUS.filter(function (m) { return now.menus[m.id]; });
        var on = menus.find(function (m) { return m.id === picked; }) || menus[0] || {};
        var title = now.screensaver ? "Screensaver" : "Clock";
        var shows = now.screensaver ? now.screensaverShows : "clock";
        board.replaceChildren.apply(board, [
          ["Menu", P.menu("Menu", menus, on.id, now.menuColor)],
          [title, P.screen(title, { id: shows, name: SHOWS[shows] }, now.clock, now.menuColor)]
        ].map(function (one) {
          var dial = el("div", "evdial");
          dial.append(one[1], el("span", "muted", one[0]));
          return dial;
        }));
      }
    };
  }

  function awayNotice(el) {
    var box = el("div", "card mpservice");
    var line = el("p", "pline");
    SAYS.away.forEach(function (text, i) {
      line.append(i ? " " : "", el("span", "mpservicesent", text));
    });
    box.appendChild(line);
    return box;
  }

  function create(o) {
    var api = o.api;
    var el = api.el;
    var ed = { draft: null, typed: {}, looked: {}, picked: "", saving: null, turn: 0, note: "", error: "", waits: "", wasThere: false };
    var page = { edit: edit, menu: menu, turn: turn, type: type, look: look };
    var pictures = stage(el);
    var menus = menuCard(el, o.kit, page);
    var screen = screenCard(el, o.kit, page);
    var dock = el("div", "ldock leven evdock");
    var away = awayNotice(el);
    var whole = el("p", "note", SAYS.whole);
    var status = el("p", "note");
    status.setAttribute("aria-live", "polite");
    dock.append(menus.node, screen.node);

    var saves = window.CommanderPageSave.create(api, DEVICE, {
      dirty: isDirty, save: save, draw: o.draw,
      turn: function () { return ed.turn; },
      ended: function () { ed.saving = null; },
      say: function (text) { ed.error = text; }
    });

    function base() {
      var out = copy(o.board().dockSettings || {});
      delete out.saved;
      return out;
    }

    function own() {
      return ed.draft || base();
    }

    function choices() {
      return o.board().dockChoices || { shows: [] };
    }

    function locked() {
      return o.locked() || !!ed.saving;
    }

    function isDirty() {
      return Object.keys(ed.typed).length > 0 || !!ed.draft && ((o.board().dockSettings || {}).saved === false || !same(ed.draft, base()));
    }

    function edit(change) {
      if (locked()) {
        return;
      }
      ed.draft = copy(own());
      change(ed.draft);
      ed.note = ed.error = "";
      o.draw();
    }

    function menu(id) {
      var on = own().menus[id];
      if (on && MENUS.filter(function (m) { return own().menus[m.id]; }).length === 1) {
        return;
      }
      if (!on) {
        ed.picked = id;
      }
      edit(function (d) { d.menus[id] = !on; });
    }

    function turn(name, time) {
      edit(function (d) {
        d[name] = !d[name];
        delete ed.typed[time];
        delete ed.looked[time];
      });
    }

    function type(time, text) {
      var n = /^\s*\d+\s*$/.test(text) ? Number(text) : NaN;
      var right = n >= choices().minSeconds && n <= choices().maxSeconds;
      edit(function (d) {
        delete ed.looked[time];
        if (right) {
          d[time] = n;
          delete ed.typed[time];
        } else {
          ed.typed[time] = text;
        }
      });
    }

    function look(time) {
      ed.looked[time] = time in ed.typed;
      o.draw();
    }

    function wrong() {
      var out = {};
      Object.keys(ed.typed).forEach(function (time) {
        if (ed.looked[time]) {
          out[time] = SAYS.seconds(choices().minSeconds, choices().maxSeconds);
        }
      });
      return out;
    }

    function renewNote() {
      var b = o.board();
      var isThere = b.connected && (ed.waits === "device" || b.dock === "left" || b.dock === "right");
      var isNew = isThere && !ed.wasThere;
      ed.wasThere = isThere;
      if (o.held() || ed.waits && isNew) {
        ed.note = ed.waits = "";
      } else if (ed.waits === "device" && ed.note) {
        ed.note = api.savedLater(DEVICE);
      }
    }

    function parts() {
      var now = own();
      var b = o.board();
      var line = ed.error || ed.note;
      if (!now.menus) {
        return [];
      }
      pictures.set(now, ed.picked);
      menus.set(now, locked());
      screen.set(now, choices().shows, ed.typed, wrong(), locked());
      status.classList.toggle("error", !!ed.error);
      status.hidden = !line;
      F.setText(status, line);
      return (b.connected && b.dock === "none" && !o.held() ? [away] : []).concat(whole, pictures.node, dock, status);
    }

    function saveEnded(res, settings) {
      if (res.ok) {
        api.takeDockSettings(DEVICE, Object.assign({ saved: true }, settings));
        ed.draft = null;
        ed.waits = res.sent ? "" : res.connected ? "dock" : "device";
        ed.note = res.sent ? "Saved to " + api.names.inSentence(DEVICE) + "." : res.connected ? SAYS.saved : api.savedLater(DEVICE);
      }
      if (res.held || res.refused === "held") {
        o.taken();
      } else if (!res.ok) {
        return saves.refused(res);
      }
      o.draw();
      return !!res.ok;
    }

    function save() {
      if (ed.saving) {
        return ed.saving;
      }
      if (!isDirty() || locked()) {
        return Promise.resolve(!isDirty());
      }
      if (Object.keys(ed.typed).length) {
        Object.keys(ed.typed).forEach(look);
        return Promise.resolve(false);
      }
      var settings = own();
      ed.note = ed.error = ed.waits = "";
      ed.saving = saves.send("saveEverestDock", { settings: settings }, function (res) {
        return saveEnded(res, settings);
      });
      o.draw();
      return ed.saving;
    }

    return {
      parts: parts, dirty: isDirty, save: save,
      key: function () {
        renewNote();
        return [own(), ed.typed, ed.looked, ed.picked, ed.note, ed.error, !!ed.saving];
      },
      focusWrong: function () {
        var time = Object.keys(ed.typed)[0];
        if (time) {
          screen.inputs[time].focus();
        }
      },
      discard: function () {
        ed.turn++;
        ed.draft = null;
        ed.typed = {};
        ed.looked = {};
        ed.note = ed.error = ed.waits = "";
      }
    };
  }

  window.CommanderEverestDock = { create: create };
})();
