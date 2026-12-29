/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var OPEN_MS = 400;

  function create(nav, el) {
    var tip = el("div", "nav-tip");
    var tipKey = "";
    var hoverKey = "";
    var overKey = "";
    var quietKey = "";
    var pointer = "";
    var kbKey = "";
    var dismissed = "";
    var refocusKey = "";
    var redrawing = false;
    var openTimer = 0;
    var linger = window.CommanderCommon.linger(function () {
      hoverKey = "";
      sync();
    });

    function rowOf(key) {
      return key ? nav.querySelector('[data-key="' + CSS.escape(key) + '"]') : null;
    }

    function rowAt(n) {
      var row = n && n.closest ? n.closest(".nav-item") : null;
      return row && nav.contains(row) ? row : null;
    }

    function keyOf(row) {
      return row ? row.getAttribute("data-key") : "";
    }

    function speaking(key) {
      var row = rowOf(key);
      return row && row.tipLines ? row : null;
    }

    function sync() {
      if (dismissed && refocusKey !== dismissed && document.activeElement !== rowOf(dismissed)) {
        dismissed = "";
      }
      var row = speaking(hoverKey);
      if (!row) {
        hoverKey = "";
        row = kbKey !== dismissed ? speaking(kbKey) : null;
        if (row && document.activeElement !== row) {
          row = null;
        }
      }
      if (row) {
        show(row);
      } else {
        hide();
      }
    }

    function isCut(row) {
      var label = row.querySelector(".label");
      return label.scrollWidth > label.clientWidth;
    }

    function show(row) {
      var was = rowOf(tipKey);
      if (was && was !== row) {
        was.removeAttribute("aria-describedby");
      }
      var lines = row.tipShort && !isCut(row) ? [row.tipShort].concat(row.tipLines.slice(1)) : row.tipLines;
      tip.replaceChildren.apply(tip, lines.map(function (line, i) {
        var n = el(i ? "span" : "strong", "", line);
        n.id = "nav-tip-" + i;
        return n;
      }));
      tipKey = keyOf(row);
      var unsaid = Array.from(tip.children).slice(row.tipSaid ? 1 : 0);
      if (unsaid.length) {
        row.setAttribute("aria-describedby", unsaid.map(function (n) { return n.id; }).join(" "));
      } else {
        row.removeAttribute("aria-describedby");
      }
      tip.hidden = false;
      place(row);
    }

    function place(row) {
      var side = document.querySelector(".side").getBoundingClientRect();
      var box = row.getBoundingClientRect();
      var left = side.right + 12;
      tip.style.left = left + "px";
      tip.style.maxWidth = Math.max(160, Math.min(380, window.innerWidth - left - 12)) + "px";
      var h = tip.offsetHeight;
      var mid = box.top + box.height / 2;
      var top = Math.max(8, Math.min(mid - h / 2, window.innerHeight - h - 8));
      tip.style.top = top + "px";
      tip.style.setProperty("--tip-y", (mid - top) + "px");
    }

    function follow() {
      var row = rowOf(tipKey);
      if (row && !tip.hidden) {
        show(row);
      }
    }

    function hide() {
      var row = rowOf(tipKey);
      if (row) {
        row.removeAttribute("aria-describedby");
      }
      tipKey = "";
      tip.hidden = true;
    }

    function openFor(key) {
      linger.stay();
      hoverKey = key;
      sync();
    }

    function hasMoved(e) {
      var was = pointer;
      pointer = e.screenX + " " + e.screenY;
      return pointer !== was;
    }

    function pointAt(key, moved) {
      if (moved && key !== quietKey) {
        quietKey = "";
      }
      if (key === overKey || key && key === quietKey) {
        return;
      }
      overKey = key;
      clearTimeout(openTimer);
      if (!speaking(key)) {
        if (hoverKey) {
          linger.leave();
        }
      } else if (tip.hidden) {
        openTimer = setTimeout(openFor, OPEN_MS, key);
      } else {
        openFor(key);
      }
    }

    function putAway(key) {
      quietKey = key;
      clearTimeout(openTimer);
      linger.stay();
      hoverKey = "";
      sync();
    }

    function dismiss() {
      if (kbKey && tipKey === kbKey) {
        dismissed = kbKey;
      }
      putAway(hoverKey);
    }

    function tellWhole(row) {
      var label = row.querySelector(".label");
      var isSaid = !!row.tipLines && row.tipLines.join(" ").indexOf(label.textContent) >= 0;
      if (!isSaid && isCut(row)) {
        label.title = label.textContent;
      } else {
        label.removeAttribute("title");
      }
    }

    function tell(row, lines, isFirstSaid, short) {
      row.tipLines = lines;
      row.tipShort = short;
      row.tipSaid = isFirstSaid;
      if (!tip.hidden && rowOf(tipKey) === row) {
        show(row);
      }
      return row;
    }

    function replaceRows(kids) {
      var had = document.activeElement;
      refocusKey = had && nav.contains(had) ? keyOf(had) || "" : "";
      redrawing = true;
      nav.replaceChildren.apply(nav, kids);
      redrawing = false;
      if (refocusKey) {
        setTimeout(function () {
          refocusKey = "";
          if (kbKey && document.activeElement !== rowOf(kbKey)) {
            kbKey = "";
          }
          sync();
        }, 0);
      }
      sync();
    }

    tip.id = "nav-tip";
    tip.setAttribute("role", "tooltip");
    tip.hidden = true;
    document.body.appendChild(tip);

    document.addEventListener("mousemove", hasMoved);
    document.addEventListener("mouseover", function (e) {
      var moved = hasMoved(e);
      if (tip.contains(e.target)) {
        overKey = "";
        clearTimeout(openTimer);
        if (hoverKey) {
          linger.stay();
        }
        return;
      }
      var row = e.buttons ? null : rowAt(e.target);
      if (row) {
        tellWhole(row);
      }
      pointAt(keyOf(row), moved);
    });
    tip.addEventListener("mouseleave", function () {
      if (hoverKey) {
        linger.leave();
      }
    });
    document.documentElement.addEventListener("mouseleave", function () {
      pointAt("", true);
    });
    nav.addEventListener("click", function (e) {
      var key = keyOf(e.target.closest(".nav-item"));
      if (!key || !e.detail) {
        return;
      }
      if (kbKey === key) {
        dismissed = key;
      }
      putAway(key);
    });
    nav.addEventListener("focusin", function (e) {
      var row = rowAt(e.target);
      if (!row) {
        return;
      }
      if (refocusKey === keyOf(row)) {
        refocusKey = "";
      } else {
        kbKey = row.tipLines && row.matches(":focus-visible") ? keyOf(row) : "";
      }
      sync();
    });
    nav.addEventListener("focusout", function (e) {
      if (redrawing || !e.target.isConnected) {
        return;
      }
      kbKey = "";
      dismissed = "";
      sync();
    });
    nav.addEventListener("keydown", function (e) {
      if (e.key === "Escape" && !tip.hidden) {
        e.preventDefault();
        e.stopPropagation();
        dismiss();
      }
    });
    document.addEventListener("keydown", function (e) {
      if (e.key === "Escape" && !tip.hidden) {
        dismiss();
      }
    });
    nav.addEventListener("scroll", follow);
    window.addEventListener("resize", follow);
    new ResizeObserver(follow).observe(nav);

    return { tell: tell, replaceRows: replaceRows, quiet: putAway };
  }

  window.CommanderRowTips = { create: create };
})();
