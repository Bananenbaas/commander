/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var SLACK = 1;
  var CONTROLS = "button, input, select, textarea, img, [role=progressbar]";
  var STATES = ["on", "live", "error", "pulse", "ok", "off", "alert", "flagged", "dirty", "asking", "lit", "drop"];

  function box(left, top, right, bottom) {
    return { left: left, top: top, right: right, bottom: bottom };
  }

  function boxOf(r) {
    return box(r.left, r.top, r.right, r.bottom);
  }

  function cross(a, b) {
    return box(Math.max(a.left, b.left), Math.max(a.top, b.top), Math.min(a.right, b.right), Math.min(a.bottom, b.bottom));
  }

  function empty(r) {
    return r.right - r.left <= SLACK || r.bottom - r.top <= SLACK;
  }

  function describe(n) {
    var classes = Array.from(n.classList).filter(function (c) { return STATES.indexOf(c) < 0; });
    return n.id && !/\d$/.test(n.id) ? "#" + n.id : [n.tagName.toLowerCase()].concat(classes).join(".");
  }

  function name(n) {
    var up = n.parentElement;
    return up && up !== document.body ? describe(up) + " > " + describe(n) : describe(n);
  }

  function textItems() {
    var out = [];
    var walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
    for (var t = walker.nextNode(); t; t = walker.nextNode()) {
      var n = t.parentElement;
      if (!t.data.trim() || !testPage.shows(n) || n.closest("svg, option, script, style")) {
        continue;
      }
      var line = parseFloat(getComputedStyle(n).lineHeight);
      var range = document.createRange();
      range.selectNodeContents(t);
      Array.from(range.getClientRects()).forEach(function (r) {
        var trim = line ? Math.max(0, (r.height - line) / 2) : 0;
        var at = box(r.left, r.top + trim, r.right, r.bottom - trim);
        if (!empty(at)) {
          out.push({ node: n, text: t.data.trim().slice(0, 60), box: at });
        }
      });
    }
    return out;
  }

  function wholeList(n) {
    var whole = n.cloneNode(false);
    whole.removeAttribute("id");
    whole.style.cssText = "position: fixed; visibility: hidden; width: max-content; min-width: 0; max-width: none; height: auto; min-height: 0; max-height: none;";
    whole.appendChild(n.options[n.selectedIndex].cloneNode(true));
    n.parentNode.appendChild(whole);
    var r = whole.getBoundingClientRect();
    whole.remove();
    return r;
  }

  function cutList(item, tell) {
    var n = item.node;
    if (!n.matches("select") || n.selectedIndex < 0) {
      return;
    }
    var whole = wholeList(n);
    var wide = whole.width - n.getBoundingClientRect().width;
    item.text = n.options[n.selectedIndex].label;
    if (getComputedStyle(n).textOverflow !== "ellipsis") {
      tell("is cut", n, wide);
    } else if (wide > SLACK) {
      n.dispatchEvent(new MouseEvent("mouseover", { bubbles: true }));
      if (!hasWhole(n, item.text)) {
        tell("is cut without its text on hover", n, wide);
      }
    }
    tell("is cut below", n, whole.height - n.getBoundingClientRect().height);
  }

  function controlItems() {
    return Array.from(document.body.querySelectorAll(CONTROLS)).filter(function (n) {
      return testPage.shows(n) && !n.closest("svg");
    }).map(function (n) {
      return { node: n, text: "", control: true, box: boxOf(n.getBoundingClientRect()) };
    });
  }

  function isMagnified(n) {
    return new DOMMatrix(getComputedStyle(n).transform).a > 1;
  }

  function parentOf(n) {
    var place = getComputedStyle(n).position;
    if (place === "fixed" || n.matches("dialog[open]")) {
      return null;
    }
    if (isMagnified(n)) {
      return n.closest("dialog[open]");
    }
    return place === "absolute" ? n.offsetParent : n.parentElement;
  }

  function inner(n) {
    var r = n.getBoundingClientRect();
    var left = r.left + n.clientLeft;
    var top = r.top + n.clientTop;
    return box(left, top, left + n.clientWidth, top + n.clientHeight);
  }

  function layerOf(n) {
    for (var e = n; e && e !== document.body; e = e.parentElement) {
      if (e.matches("dialog[open]") || isMagnified(e) || /fixed|sticky/.test(getComputedStyle(e).position)) {
        return e;
      }
    }
    return document.body;
  }

  function rowSays(n, text) {
    var row = n.closest("#nav .nav-item");
    if (!row) {
      return false;
    }
    if (row.tipLines && (n.matches(".sub") || row.tipLines.join(" ").indexOf(text) >= 0)) {
      return true;
    }
    n.dispatchEvent(new MouseEvent("mouseover", { bubbles: true }));
    document.body.dispatchEvent(new MouseEvent("mouseover", { bubbles: true }));
    return n.title === text;
  }

  function hasWhole(n, text) {
    if (rowSays(n, text)) {
      return true;
    }
    for (var e = n; e && e !== document.body; e = e.parentElement) {
      if ((e.title || "").indexOf(text) >= 0) {
        return true;
      }
    }
    return false;
  }

  function wider(a, room) {
    return Math.max(a.right - room.right, room.left - a.left);
  }

  function higher(a, room) {
    return Math.max(a.bottom - room.bottom, room.top - a.top);
  }

  function clipped(item, e, style, tell) {
    var room = inner(e);
    var wide = wider(item.seen, room);
    if (/auto|scroll/.test(style.overflowX)) {
      tell("scrolls sideways", e, wide);
    } else if (style.textOverflow !== "ellipsis") {
      tell("is cut", e, wide);
    } else if (wide > SLACK && !hasWhole(e, item.text)) {
      tell("is cut without its text on hover", e, wide);
    }
    if (/auto|scroll/.test(style.overflowY)) {
      item.scroller = item.scroller || e;
    } else {
      tell("is cut below", e, higher(item.seen, room));
    }
    item.seen = cross(item.seen, e.id === "main" ? box(room.left, -Infinity, room.right, Infinity) : room);
  }

  function measure(item, found) {
    var told = false;
    function tell(kind, at, by) {
      if (!told && by > SLACK) {
        told = true;
        found(kind, item, at, by);
      }
    }
    item.layer = layerOf(item.node);
    item.seen = item.box;
    item.scroller = null;
    cutList(item, tell);
    for (var e = item.control ? parentOf(item.node) : item.node; e && e !== document.body; e = parentOf(e)) {
      var style = getComputedStyle(e);
      if (style.display === "inline" || style.display === "contents") {
        continue;
      }
      if (style.overflowX !== "visible" || style.overflowY !== "visible") {
        clipped(item, e, style, tell);
      } else {
        var room = boxOf(e.getBoundingClientRect());
        tell("sticks out", e, wider(item.seen, room));
        tell("sticks out below", e, higher(item.seen, room));
      }
      if (empty(item.seen)) {
        item.gone = true;
        return;
      }
      if (e.id === "main") {
        return;
      }
    }
    if (item.layer !== document.body) {
      tell("sticks out of the window", document.body, Math.max(wider(item.seen, box(0, 0, innerWidth, innerHeight)), higher(item.seen, box(0, 0, innerWidth, innerHeight))));
    }
  }

  function overlaps(items, found) {
    items.forEach(function (a, i) {
      items.slice(i + 1).forEach(function (b) {
        if (a.layer !== b.layer || a.node.contains(b.node) || b.node.contains(a.node)) {
          return;
        }
        var both = cross(a.seen, b.seen);
        if (!empty(both)) {
          found("overlaps", a, b.node, Math.min(both.right - both.left, both.bottom - both.top));
        }
      });
    });
  }

  function faults() {
    var out = [];
    var marked = [];
    function found(kind, item, at, by) {
      var what = name(item.node) + (kind === "overlaps" ? " and " : " in ") + name(at);
      if (!out.some(function (f) { return f.kind === kind && f.what === what; })) {
        out.push({ kind: kind, what: what, text: item.text, by: Math.round(by * 10) / 10 });
      }
      marked.push(item.box);
    }
    var items = textItems().concat(controlItems());
    items.forEach(function (item) { measure(item, found); });
    overlaps(items.filter(function (item) { return !item.gone; }), found);
    [document.documentElement, document.getElementById("main")].forEach(function (e) {
      if (e.scrollWidth > e.clientWidth + SLACK) {
        found("is too wide", { node: e, text: "", box: boxOf(e.getBoundingClientRect()) }, e, e.scrollWidth - e.clientWidth);
      }
    });
    return { items: items.length, faults: out, marked: marked };
  }

  function show(marked) {
    marked.forEach(function (r) {
      var n = document.createElement("div");
      n.className = "test-fault";
      n.style.cssText = "position: fixed; z-index: 999; pointer-events: none; border: 2px solid magenta;";
      n.style.left = r.left - 2 + "px";
      n.style.top = r.top - 2 + "px";
      n.style.width = r.right - r.left + 4 + "px";
      n.style.height = r.bottom - r.top + 4 + "px";
      (document.querySelector("dialog[open]") || document.body).appendChild(n);
    });
  }

  function unshow() {
    document.querySelectorAll(".test-fault").forEach(function (n) { n.remove(); });
  }

  function unlabeled() {
    return Array.from(document.querySelectorAll("input, select, textarea")).filter(function (n) {
      var by = (n.getAttribute("aria-labelledby") || "").split(" ").map(function (id) { return document.getElementById(id); });
      return testPage.shows(n) && !Array.from(n.labels || []).concat(by).some(function (l) {
        return l && testPage.shows(l) && l.textContent.trim() !== "";
      });
    }).map(function (n) { return n.dataset.key || n.id || n.outerHTML.slice(0, 80); });
  }

  window.testLayout = { faults: faults, show: show, unshow: unshow, unlabeled: unlabeled };
}());
