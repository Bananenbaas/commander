/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var W = window.CommanderButtonWords;
  var D = window.CommanderButtonDraft;
  var F = window.CommanderFields;
  var LARGEST = 60;
  var LEAST = 24;
  var GAP = 8;
  var EDGE = 16;
  var WIDTH = 420;
  var shapes = {};

  function byId(list, id) {
    return list.filter(function (one) {
      return one.id === id;
    })[0] || null;
  }

  function options(list) {
    return list.map(function (one) {
      return { id: JSON.stringify(one.id), name: one.name };
    });
  }

  function ignoreSecondClick() {
    function look(e) {
      if (e.detail > 1) {
        e.preventDefault();
        e.stopPropagation();
      } else if (e.type === "mousedown") {
        document.removeEventListener("mousedown", look, true);
        document.removeEventListener("click", look, true);
      }
    }
    document.addEventListener("mousedown", look, true);
    document.addEventListener("click", look, true);
  }

  function frame(el, mode, on) {
    var ui = {
      dialog: el("dialog", "work bmap"), head: el("h2", "work-title", W.place[mode]), form: el("div", "bmap-form"),
      device: F.list({ key: "to:device", onPick: on.device }), profile: F.list({ key: "to:profile", onPick: on.profile }),
      lost: el("p", "bmap-lost"), line: el("p", "bmap-line"), row: el("div", "row"), cancel: el("button", "btn", W.popup.cancel), map: null
    };
    ui.head.id = "bmap-head";
    ui.line.id = "bmap-line";
    ui.dialog.setAttribute("aria-labelledby", ui.head.id);
    [ui.lost, ui.line].forEach(function (n) {
      n.setAttribute("role", "status");
    });
    ui.cancel.type = "button";
    ui.cancel.setAttribute("data-key", "to:cancel");
    ui.cancel.addEventListener("click", on.cancel);
    ui.row.appendChild(ui.cancel);
    ui.form.appendChild(F.row(W.place.device, ui.device.node).node);
    ui.form.appendChild(F.row(W.place.profile, ui.profile.node).node);
    [ui.head, ui.form, ui.lost, ui.line, ui.row].forEach(function (n) {
      ui.dialog.appendChild(n);
    });
    return ui;
  }

  function board(el, shape, on) {
    var row = el("div", "bmap-pages");
    var map = el("div", "bplaces");
    var out = { shape: shape, pages: null, map: map, show: function () {} };
    if (shape.pages.length > 1) {
      out.pages = F.row(W.page.page, row).node;
      out.show = F.pages({ row: row, key: "to:page", pages: shape.pages, name: W.page.pageNumber, onPick: on.page });
    }
    map.setAttribute("role", "group");
    map.setAttribute("aria-labelledby", "bmap-line");
    map.style.setProperty("--columns", String(shape.columns));
    out.tiles = window.CommanderButtonGrid.places(shape).map(function (at) {
      var tile = window.CommanderButtonGrid.makeTile(el, "to:place:" + at.position);
      tile.at = at;
      tile.node.addEventListener("click", function (e) {
        if (e.detail < 2) {
          on.place(at.position, e.detail > 0);
        }
      });
      map.appendChild(tile.node);
      return tile;
    });
    out.settle = F.rove(map, null);
    return out;
  }

  function stand(ui, shape) {
    var main = document.getElementById("main").getBoundingClientRect();
    var left = Math.max(0, main.left);
    var top = Math.max(0, main.top);
    var room = Math.min(window.innerWidth, main.right) - left;
    var high = Math.min(window.innerHeight, main.bottom) - top;
    function put(name, value) {
      ui.dialog.style.setProperty(name, value + "px");
    }
    function size(k) {
      put("--k", k);
      put("--kh", Math.floor(k * shape.ratio));
    }
    function over() {
      return ui.dialog.offsetHeight - high + 2 * EDGE;
    }
    size(LARGEST);
    ui.dialog.classList.remove("tight");
    var beside = ui.dialog.offsetWidth - ui.map.clientWidth;
    put("width", Math.min(Math.max(WIDTH, shape.columns * (LARGEST + GAP) - GAP + beside), room - 2 * EDGE));
    var across = (ui.map.clientWidth + GAP) / shape.columns - GAP;
    var down = ((ui.map.offsetHeight - over() + GAP) / shape.rows - GAP) / shape.ratio;
    size(Math.max(LEAST, Math.min(LARGEST, Math.floor(across), Math.floor(down))));
    ui.dialog.classList.toggle("tight", over() > 0);
    put("left", left + (room - ui.dialog.offsetWidth) / 2);
    put("top", top + (high - ui.dialog.offsetHeight) / 2);
  }

  function run(o, api, store, pictures, ended) {
    var own = store.profile();
    var was = D.copy(store.at(o.from.page, o.from.position));
    var opened = store.opened(o.from.page, o.from.position);
    var reading = window.CommanderCommon.newest();
    var drawers = {};
    var a = { device: api.device.id, profile: own, page: o.from.page, turned: false, target: null, error: "", over: false };
    var ui = frame(api.el, o.mode, {
      device: function (id) {
        go(JSON.parse(id), null);
      },
      profile: function (id) {
        go(a.device, JSON.parse(id));
      },
      cancel: close
    });
    var shown = null;
    document.body.appendChild(ui.dialog);
    ui.dialog.addEventListener("keydown", onKey);
    ui.dialog.addEventListener("cancel", function (e) {
      e.preventDefault();
      close();
    });
    ui.dialog.addEventListener("close", close);
    ui.dialog.showModal();
    var unfollow = window.CommanderButtonPopupFrame.follow(function () {
      stand(ui, shown.shape);
    });
    read();
    focusFirst();

    function shapeOf(id) {
      return id === api.device.id ? api.device : shapes[id];
    }

    function targets() {
      return api.targets().filter(function (d) {
        return !!shapeOf(d.id) && d.profiles.length > 0;
      });
    }

    function target() {
      return store.targetOf(a.device, a.profile) || a.target;
    }

    function buttons() {
      var to = target();
      return to && to.buttons;
    }

    function atHome(page) {
      return a.device === api.device.id && a.profile === own && page === o.from.page;
    }

    function losesValue() {
      return !!store.at(o.from.page, o.from.position).plugin && !shapeOf(a.device).can.value;
    }

    function hasName() {
      return !was.hideTitle && (!!was.title.trim() || !!was.pluginText.split("{value}").slice(0, -1).join("").trim());
    }

    function isStillThere() {
      var button = store.profile() === own ? store.at(o.from.page, o.from.position) : null;
      return !!button && (D.alike(button, was) || store.isStill(opened));
    }

    function needsStep() {
      var button = store.at(o.from.page, o.from.position);
      if (button.steps.length || button.plugin && !losesValue()) {
        return "";
      }
      var to = target();
      if (button.state && to && (to.states || []).indexOf(button.state) < 0) {
        return W.place.noStep[o.mode];
      }
      return losesValue() && !button.state ? W.place.needsStep(api.names.atStart(a.device)) : "";
    }

    function takes(page, position) {
      var list = buttons();
      if (!list || a.error || needsStep() || !D.hasPlace(shapeOf(a.device), page, position) || atHome(page) && position === o.from.position) {
        return false;
      }
      return !D.find(list, page, position) || o.mode === "move" && atHome(page);
    }

    function withRoom() {
      var shape = shapeOf(a.device);
      return shape.pages.filter(function (page) {
        return window.CommanderButtonGrid.places(shape).some(function (at) {
          return takes(page, at.position);
        });
      });
    }

    function go(device, profile) {
      var d = byId(targets(), device);
      if (!d) {
        refresh();
        return;
      }
      if (device !== a.device) {
        a.page = shapeOf(device).pages[0];
      }
      a.device = device;
      a.profile = (byId(d.profiles, profile) || device === api.device.id && byId(d.profiles, own) || d.profiles[0]).id;
      a.turned = false;
      read();
    }

    function read() {
      var isNewest = reading();
      function late() {
        return a.over || !isNewest();
      }
      function failed(err) {
        if (!late()) {
          a.error = api.plainError(W.page.notRead(byId(byId(targets(), a.device).profiles, a.profile).name), err);
          draw();
        }
      }
      a.target = null;
      a.error = "";
      if (buttons()) {
        arrived();
        return;
      }
      api.call("deviceProfile", { device: a.device, profile: a.profile }).then(function (res) {
        if (!res || !Array.isArray(res.buttons)) {
          failed(W.page.noReason);
        } else if (!late()) {
          a.target = res;
          arrived();
        }
      }, failed);
      draw();
    }

    function arrived() {
      var room = withRoom();
      if (!a.turned && room.length && room.indexOf(a.page) < 0) {
        a.page = room[0];
      }
      draw();
    }

    function turn(page) {
      a.page = page;
      a.turned = true;
      draw();
    }

    function choose(position, byMouse) {
      if (takes(a.page, position)) {
        close();
        if (byMouse) {
          ignoreSecondClick();
        }
        o.onPick({ device: a.device, profile: a.profile, page: a.page, position: position });
      }
    }

    function drawer() {
      if (a.device === api.device.id) {
        return pictures;
      }
      if (!drawers[a.device]) {
        drawers[a.device] = window.CommanderButtonPictures.create(Object.assign({}, api, { device: shapeOf(a.device) }));
        drawers[a.device].onDrawn(function () {
          if (!a.over) {
            draw();
          }
        });
      }
      return drawers[a.device];
    }

    function lay(shape) {
      if (shown && shown.shape === shape) {
        return;
      }
      var next = board(api.el, shape, { page: turn, place: choose });
      if (shown) {
        shown.map.remove();
        if (shown.pages) {
          shown.pages.remove();
        }
      }
      if (next.pages) {
        ui.form.appendChild(next.pages);
      }
      ui.dialog.insertBefore(next.map, ui.row);
      ui.map = next.map;
      shown = next;
    }

    function drawPlaces(list) {
      var draws = drawer();
      shown.tiles.forEach(function (tile) {
        var position = tile.at.position;
        var button = list ? D.find(list, a.page, position) : null;
        window.CommanderButtonGrid.drawTile(tile, tile.at, button, button ? draws.get(button) : null, []);
        tile.node.hidden = !D.hasPlace(shown.shape, a.page, position);
        tile.node.disabled = !takes(a.page, position);
        tile.node.classList.toggle("here", atHome(a.page) && position === o.from.position);
      });
      shown.settle();
    }

    function say(list) {
      var full = !!list && !withRoom().length;
      var name = api.names.atStart(a.device);
      var error = a.error || needsStep() || (full ? W.place.full[o.mode] : "");
      F.setText(ui.lost, losesValue() && !error ? W.place.withoutValue(name, hasName()) : "");
      F.setText(ui.line, error || (o.mode === "move" && atHome(a.page) ? W.place.choose : W.place.chooseEmpty));
      ui.line.classList.toggle("error", !!error);
    }

    function draw() {
      var list = targets();
      var d = byId(list, a.device);
      var mine = buttons();
      lay(shapeOf(a.device));
      ui.device.set(options(list), JSON.stringify(a.device));
      ui.profile.set(options(d ? d.profiles : []), JSON.stringify(a.profile));
      shown.show(a.page);
      drawPlaces(mine);
      say(mine);
      stand(ui, shown.shape);
    }

    function refresh() {
      if (!isStillThere()) {
        close();
        return;
      }
      var list = targets();
      var d = byId(list, a.device);
      if (!list.length) {
        close();
      } else if (!d) {
        go((byId(list, api.device.id) || list[0]).id, null);
      } else if (!byId(d.profiles, a.profile)) {
        go(a.device, null);
      } else {
        draw();
      }
    }

    function focusFirst() {
      var empty = ui.map.querySelector(".empty:not(:disabled)") || ui.map.querySelector(".bplace:not(:disabled)");
      (o.mode === "move" && empty || ui.profile.node).focus();
    }

    function onKey(e) {
      if (e.key === "Escape") {
        e.preventDefault();
        close();
      } else if (e.key === "Enter" && e.repeat) {
        e.preventDefault();
      } else if (e.key === "Tab") {
        window.CommanderButtonPopupFrame.keepTab(ui.dialog, e);
      }
    }

    function close() {
      if (a.over) {
        return;
      }
      a.over = true;
      unfollow();
      ui.dialog.close();
      ui.dialog.remove();
      ended();
      var to = document.querySelector("[data-key=" + JSON.stringify(o.back) + "]");
      if (to) {
        to.focus({ preventScroll: true });
      }
    }

    function retry() {
      Object.keys(drawers).forEach(function (id) {
        drawers[id].retry();
      });
    }

    return { refresh: refresh, retry: retry, close: close };
  }

  function sender(api, store, view) {
    return function (mode, from, to) {
      var own = to.device === api.device.id && to.profile === store.profile();
      var back = document.activeElement;
      function arrived() {
        var now = document.activeElement;
        if (now !== back && now !== document.body) {
          return;
        }
        if (own) {
          view.goTo(to);
        }
        if (own || now !== back || !back.getClientRects().length) {
          view.grid.focus();
        }
      }
      if (own && mode === "move") {
        store.move(from, to);
        arrived();
        return;
      }
      store.place(mode, from, to.device, to.profile, { page: to.page, position: to.position }).then(function (went) {
        return store.read().then(function () {
          if (went) {
            arrived();
          } else if (store.error()) {
            view.failed();
          }
        });
      });
    };
  }

  function create(api, store, pictures, view) {
    var now = null;
    var send = sender(api, store, view);
    return {
      open: function (mode) {
        var from = { page: view.grid.page(), position: view.grid.position() };
        if (now || !store.at(from.page, from.position)) {
          return;
        }
        now = run({ mode: mode, from: from, back: "button:" + mode, onPick: function (to) {
          send(mode, from, to);
        } }, api, store, pictures, function () {
          now = null;
        });
      },
      refresh: function () {
        if (now) {
          now.refresh();
        }
      },
      retry: function () {
        if (now) {
          now.retry();
        }
      },
      close: function () {
        if (now) {
          now.close();
        }
      }
    };
  }

  window.CommanderButtonPlace = { create: create, shapes: shapes };
})();
