/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var START_PX = 5;
  var EDGE_PX = 28;
  var STEP_PX = 6;
  var STEP_MS = 16;
  var LISTS = {
    devices: { parts: ["devices", "modules"], key: "nav:", above: 0 },
    profiles: { parts: ["games"], key: "nav:game:", above: 1 }
  };
  var MOVE_UP = "Move up";
  var MOVE_DOWN = "Move down";
  var NOT_SAVED = "Could not save the order";

  function idOf(item) {
    return String(item.id);
  }

  function placed(items, ids, id) {
    var moved = ids.map(function (one) {
      return items.find(function (item) { return id(item) === one; });
    }).filter(Boolean);
    return items.map(function (item) {
      return moved.indexOf(item) < 0 ? item : null;
    }).map(function (item) {
      return item || moved.shift();
    });
  }

  function put(state, list, ids) {
    LISTS[list].parts.forEach(function (part) {
      if (Array.isArray(state[part])) {
        state[part] = placed(state[part], ids, idOf);
      }
    });
  }

  function settle(state, list) {
    var ids = (state[LISTS[list].parts.slice(-1)[0]] || []).map(idOf);
    document.querySelectorAll('[data-order="' + list + '"]').forEach(function (box) {
      window.CommanderCommon.replaceKeeping(box, placed(Array.from(box.children), ids, function (n) {
        return n.dataset.place;
      }));
    });
  }

  function saver(o, redraw) {
    var waits = {};

    function show(list, ids) {
      put(o.state(), list, ids);
      settle(o.state(), list);
    }

    function send(list) {
      var one = waits[list];
      var ids = one.ids;
      one.again = false;
      o.call("saveOrder", { list: list, ids: ids }).then(function () {
        one.was = ids;
        if (one.again) {
          send(list);
        } else {
          delete waits[list];
        }
      }, function (err) {
        if (one.again) {
          send(list);
          return;
        }
        delete waits[list];
        show(list, one.was);
        redraw("");
        o.note(list, o.plainError(NOT_SAVED, err));
      });
    }

    return {
      save: function (list, was, ids) {
        show(list, ids);
        if (waits[list]) {
          waits[list].ids = ids;
          waits[list].again = true;
          return;
        }
        waits[list] = { was: was, ids: ids };
        o.note(list, "");
        send(list);
      },
      hold: function (state) {
        Object.keys(waits).forEach(function (list) {
          put(state, list, waits[list].ids);
        });
        return state;
      }
    };
  }

  function copyOf(row) {
    var copy = row.cloneNode(true);
    ["data-key", "aria-current", "aria-haspopup", "aria-expanded", "aria-keyshortcuts", "aria-describedby"].forEach(function (name) {
      copy.removeAttribute(name);
    });
    copy.classList.add("nav-carry");
    copy.setAttribute("aria-hidden", "true");
    copy.inert = true;
    return copy;
  }

  function stopClick() {
    function stop(e) {
      e.preventDefault();
      e.stopPropagation();
    }
    window.addEventListener("click", stop, { capture: true, once: true });
    setTimeout(function () {
      window.removeEventListener("click", stop, true);
    }, 0);
  }

  function drags(nav, rows, o) {
    var drag = null;
    var isSpent = false;
    var timer = 0;

    function mark() {
      var at = drag && drag.copy ? drag.at : null;
      nav.classList.toggle("carrying", !!at);
      nav.querySelectorAll(".nav-item").forEach(function (row) {
        var id = at && row.place && row.place.list === at.list ? row.place.id : null;
        row.classList.toggle("dragging", id !== null && id === at.id);
        row.classList.toggle("drop", id !== null && id === drag.target);
      });
    }

    function isIn(room) {
      return drag.x >= room.left && drag.x <= room.right && drag.y >= room.top && drag.y < room.bottom;
    }

    function follow() {
      drag.copy.style.left = drag.x - drag.dx + "px";
      drag.copy.style.top = drag.y - drag.dy + "px";
      var row = isIn(nav.getBoundingClientRect()) && rows(drag.at.list).find(function (one) {
        return isIn(one.getBoundingClientRect());
      });
      drag.target = row && row.place.id !== drag.at.id ? row.place.id : null;
      mark();
    }

    function scroll() {
      var room = nav.getBoundingClientRect();
      var was = nav.scrollTop;
      if (drag.x < room.left || drag.x > room.right) {
        return;
      }
      if (drag.y < room.top + EDGE_PX) {
        nav.scrollTop -= STEP_PX;
      } else if (drag.y > room.bottom - EDGE_PX) {
        nav.scrollTop += STEP_PX;
      }
      if (nav.scrollTop !== was) {
        follow();
      }
    }

    function begin(row) {
      var room = row.getBoundingClientRect();
      drag.dx = drag.fromX - room.left;
      drag.dy = drag.fromY - room.top;
      drag.copy = copyOf(row);
      drag.copy.style.width = room.width + "px";
      document.body.appendChild(drag.copy);
      nav.setPointerCapture(drag.pointer);
      o.quiet(row.getAttribute("data-key"));
      window.CommanderCrop.dragSignal(true);
      timer = setInterval(scroll, STEP_MS);
    }

    function end(takes) {
      var was = drag;
      drag = null;
      if (!was || !was.copy) {
        return;
      }
      clearInterval(timer);
      was.copy.remove();
      mark();
      if (takes && was.target !== null) {
        o.drop(was.at, was.target);
      }
      window.CommanderCrop.dragSignal(false);
    }

    function cancel() {
      isSpent = isSpent || !!(drag && drag.copy);
      end(false);
    }

    function move(e) {
      if (!drag || e.pointerId !== drag.pointer) {
        return;
      }
      drag.x = e.clientX;
      drag.y = e.clientY;
      if (!drag.copy) {
        var row = rows(drag.at.list).find(function (one) { return one.place.id === drag.at.id; });
        if (!row || Math.hypot(drag.x - drag.fromX, drag.y - drag.fromY) < START_PX) {
          return;
        }
        begin(row);
      }
      follow();
    }

    function listen(on) {
      var turn = on ? "addEventListener" : "removeEventListener";
      window[turn]("pointermove", move, true);
      window[turn]("pointerup", up, true);
      window[turn]("pointercancel", up, true);
      window[turn]("keydown", key, true);
      window[turn]("blur", cancel);
    }

    function up(e) {
      if (isSpent || drag && drag.copy) {
        stopClick();
      }
      end(e.type === "pointerup");
      isSpent = false;
      listen(false);
    }

    function key(e) {
      if (e.key === "Escape" && drag && drag.copy) {
        e.preventDefault();
        e.stopPropagation();
        cancel();
      }
    }

    nav.addEventListener("pointerdown", function (e) {
      var row = e.target.closest(".nav-item");
      if (!row || !row.place || e.button !== 0 || e.pointerType === "touch" || drag) {
        return;
      }
      drag = { at: row.place, pointer: e.pointerId, fromX: e.clientX, fromY: e.clientY, x: e.clientX, y: e.clientY, copy: null, target: null };
      listen(true);
    });

    return {
      mark: mark,
      runs: function () { return !!(drag && drag.copy); }
    };
  }

  function create(o) {
    var nav = o.nav;
    var said = o.el("div", "order-said sr-only");
    var menuKey = "";
    var saves = saver(o, redraw);
    var menu = window.CommanderButtonSpotMenu.create({ focus: function () {
      focusRow(menuKey, true);
    } });
    var drag = drags(nav, rows, { quiet: o.quiet, drop: move });

    said.setAttribute("role", "status");
    nav.after(said);

    function rows(list) {
      return Array.from(nav.querySelectorAll(".nav-item")).filter(function (row) {
        return !!row.place && row.place.list === list;
      });
    }

    function ids(list) {
      var known = (o.state()[LISTS[list].parts[0]] || []).map(idOf);
      return rows(list).map(function (row) {
        return row.place.id;
      }).filter(function (id) {
        return known.indexOf(id) >= 0;
      });
    }

    function rowOf(key) {
      return key ? nav.querySelector('[data-key="' + CSS.escape(key) + '"]') : null;
    }

    function focusRow(key, scrolls) {
      var row = rowOf(key);
      if (row && document.activeElement !== row) {
        row.focus({ preventScroll: !scrolls });
      }
      return row;
    }

    function redraw(key) {
      var at = document.activeElement;
      var had = nav.contains(at) ? at.getAttribute("data-key") : "";
      o.redraw();
      return focusRow(key || had, !!key);
    }

    function move(at, target) {
      var was = ids(at.list);
      var from = was.indexOf(at.id);
      var to = was.indexOf(target);
      if (from < 0 || to < 0 || from === to) {
        return;
      }
      var now = was.slice();
      now.splice(from, 1);
      now.splice(to, 0, at.id);
      saves.save(at.list, was, now);
      var row = redraw(LISTS[at.list].key + at.id);
      var above = LISTS[at.list].above;
      said.textContent = row.querySelector(".label").textContent + ", " + (to + above + 1) + " of " + (now.length + above);
    }

    function step(at, by) {
      var list = ids(at.list);
      move(at, list[list.indexOf(at.id) + by]);
    }

    function open(row, e) {
      var at = row.place;
      var list = ids(at.list);
      var i = list.indexOf(at.id);
      menuKey = row.getAttribute("data-key");
      o.quiet(menuKey);
      menu.show(row, e, [
        { text: MOVE_UP, keys: "Alt+\u2191", enabled: i > 0, run: function () { step(at, -1); } },
        { text: MOVE_DOWN, keys: "Alt+\u2193", enabled: i >= 0 && i < list.length - 1, run: function () { step(at, 1); } }
      ], row.querySelector(".label").textContent);
    }

    nav.addEventListener("contextmenu", function (e) {
      var row = e.target.closest(".nav-item");
      if (row && row.place) {
        e.preventDefault();
        if (!drag.runs()) {
          row.focus();
          open(row, e);
        }
      }
    });
    nav.addEventListener("keydown", function (e) {
      var row = e.target;
      if (!row.place || e.defaultPrevented || e.ctrlKey || e.metaKey || drag.runs()) {
        return;
      }
      var by = e.altKey && !e.shiftKey ? { ArrowUp: -1, ArrowDown: 1 }[e.key] : 0;
      var opens = !e.altKey && (e.key === "ContextMenu" || e.shiftKey && e.key === "F10");
      if (by || opens) {
        e.preventDefault();
      }
      if (by) {
        step(row.place, by);
      } else if (opens && !e.repeat) {
        open(row);
      }
    });

    return {
      movable: function (list, all) {
        all.forEach(function (row) {
          if (all.length < 2) {
            return;
          }
          var grip = o.el("span", "lgrip");
          grip.setAttribute("aria-hidden", "true");
          row.appendChild(grip);
          row.place = { list: list, id: row.getAttribute("data-key").slice(LISTS[list].key.length) };
          row.setAttribute("aria-haspopup", "menu");
          row.setAttribute("aria-keyshortcuts", "Alt+ArrowUp Alt+ArrowDown");
        });
        return all;
      },
      drawn: function () {
        menu.follow(rowOf(menuKey));
        drag.mark();
      },
      hold: saves.hold
    };
  }

  window.CommanderRowOrder = { create: create };
})();
