/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var M = window.CommanderMenuParts;
  var SAME_ROW = 4;

  function create(o) {
    var ui = M.frame(o.label, function () {
      open = null;
      draw();
    });
    var open = null;
    var items = [];
    var active = -1;

    function draw() {
      var text = ui.input.value.trim();
      var now = o.paint(text, open);
      open = now.open || null;
      items = now.items;
      ui.box.replaceChildren.apply(ui.box, now.sections);
      ui.box.hidden = !items.length && !now.sections.length;
      ui.list.replaceChildren.apply(ui.list, (open ? [ui.all] : []).concat(now.notes || [], ui.box, now.other || [], text && !items.length ? M.notFound(text, home) : []));
      ui.list.scrollTop = 0;
      active = -1;
      o.update(items);
      mark(items.length && (text || open) ? Math.max(0, items.findIndex(function (item) {
        return !text && item.node.getAttribute("aria-selected") === "true";
      })) : -1, "");
    }

    function redraw() {
      var key = items[active] ? items[active].node.getAttribute("data-key") : "";
      var by = isByKeys() ? "keys" : "mouse";
      var top = ui.list.scrollTop;
      draw();
      mark(items.findIndex(function (item) {
        return item.node.getAttribute("data-key") === key;
      }), by);
      ui.list.scrollTop = top;
    }

    function isByKeys() {
      return !!items[active] && items[active].node.classList.contains("keys");
    }

    function mark(at, by) {
      if (items[active]) {
        items[active].node.classList.remove("on", "keys");
      }
      active = at;
      var item = items[at];
      o.marked(item || null);
      if (!item) {
        ui.input.removeAttribute("aria-activedescendant");
        return;
      }
      item.node.classList.add("on");
      item.node.classList.toggle("keys", by === "keys");
      ui.input.setAttribute("aria-activedescendant", item.node.id);
      if (by !== "mouse" && at === 0) {
        ui.list.scrollTop = 0;
      } else if (by !== "mouse") {
        item.node.scrollIntoView({ block: "nearest" });
      }
    }

    function home() {
      var from = open;
      open = null;
      ui.input.value = "";
      draw();
      if (from) {
        mark(items.findIndex(function (item) {
          return !!item.open && item.open.of === from.of && item.open.group === from.group;
        }), "keys");
      }
      ui.input.focus();
    }

    function show(to) {
      open = to;
      ui.input.value = "";
      draw();
    }

    function pick(item) {
      if (item.open) {
        show(item.open);
      } else {
        o.onPick(item);
      }
    }

    function beside(key) {
      var from = items[active] && items[active].node.getBoundingClientRect();
      return !from ? -1 : items.findIndex(function (item) {
        var r = item.node.getBoundingClientRect();
        return Math.abs(r.top - from.top) < SAME_ROW && (key === "ArrowRight" ? r.left > from.left : r.left < from.left);
      });
    }

    function move(at) {
      if (items[at]) {
        mark(at, "keys");
      }
    }

    function back() {
      var isIn = !!open || !!ui.input.value;
      if (isIn) {
        home();
      }
      return isIn;
    }

    function handle(e) {
      var empty = !ui.input.value;
      var isSideways = /^Arrow(Left|Right)$/.test(e.key);
      if (e.key === "Escape") {
        return back();
      }
      if (e.target !== ui.input || e.isComposing || e.ctrlKey || e.altKey || e.metaKey || e.shiftKey) {
        return false;
      }
      if (e.key === "Enter") {
        if (!e.repeat && items[active]) {
          pick(items[active]);
        }
      } else if (e.key === "ArrowDown") {
        move((active + 1) % items.length);
      } else if (e.key === "ArrowUp") {
        move(active < 1 ? items.length - 1 : active - 1);
      } else if (empty && isSideways && (!open || open.line)) {
        move(beside(e.key));
      } else if (empty && open && (e.key === "Backspace" || e.key === "ArrowLeft")) {
        home();
      } else {
        return false;
      }
      return true;
    }

    function itemAt(e) {
      var node = e.target.closest(".bfind-option");
      return node ? items.findIndex(function (item) { return item.node === node; }) : -1;
    }

    ui.node.addEventListener("keydown", function (e) {
      if (!e.defaultPrevented && handle(e)) {
        e.preventDefault();
      }
    });
    ui.all.addEventListener("click", home);
    ui.list.addEventListener("mousedown", function (e) {
      if (!e.target.closest("button")) {
        e.preventDefault();
        ui.input.focus({ preventScroll: true });
      }
    });
    ui.box.addEventListener("mousemove", function (e) {
      var at = itemAt(e);
      if ((e.movementX || e.movementY) && at >= 0 && at !== active) {
        mark(at, "mouse");
      }
    });
    ui.box.addEventListener("click", function (e) {
      var at = itemAt(e);
      if (at >= 0) {
        pick(items[at]);
      }
    });

    return {
      node: ui.node, list: ui.list, draw: draw, redraw: redraw, show: show, back: back,
      update: function () {
        o.update(items);
      },
      focus: function () {
        ui.input.focus();
      }
    };
  }

  window.CommanderMenuList = { create: create };
})();
