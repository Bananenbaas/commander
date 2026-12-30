/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var LINGER_MS = 300;

  function el(tag, cls, text) {
    var n = document.createElement(tag);
    if (cls) {
      n.className = cls;
    }
    if (text !== undefined && text !== null) {
      n.textContent = String(text);
    }
    return n;
  }

  function str(v) {
    return typeof v === "string" ? v : "";
  }

  function newest() {
    var last = 0;
    return function () {
      last += 1;
      var mine = last;
      return function () {
        return mine === last;
      };
    };
  }

  function replaceKeeping(parent, nodes) {
    var keep = new Set(nodes);
    Array.prototype.slice.call(parent.childNodes).forEach(function (c) {
      if (!keep.has(c)) {
        parent.removeChild(c);
      }
    });
    var at = parent.firstChild;
    nodes.forEach(function (n) {
      if (n === at) {
        at = at.nextSibling;
      } else {
        parent.insertBefore(n, at);
      }
    });
  }

  function linger(end) {
    var timer = 0;

    function stay() {
      clearTimeout(timer);
      timer = 0;
    }

    function leave() {
      if (!timer) {
        timer = setTimeout(function () {
          timer = 0;
          end();
        }, LINGER_MS);
      }
    }

    return { stay: stay, leave: leave };
  }

  function profileChips(chips, el, device, profiles, selected, active, name, pick, dropOn) {
    chips.dataset.order = "profiles";
    var kids = profiles.map(function (g) {
      var c = el("button", "chip");
      c.type = "button";
      c.setAttribute("data-key", device + ":game:" + g.id);
      c.dataset.place = g.id;
      c.setAttribute("aria-pressed", g.id === selected ? "true" : "false");
      var n = el("span", "name", g.name);
      n.title = g.name;
      c.appendChild(n);
      if (g.id === active) {
        var now = ", active on " + name;
        c.classList.add("live");
        n.title = g.name + now;
        c.appendChild(el("span", "sr-only", now));
      }
      if (dropOn) {
        dropOn(c, g.id);
      }
      c.addEventListener("click", function () {
        if (g.id !== selected) {
          pick(g.id);
        }
      });
      return c;
    });
    chips.replaceChildren.apply(chips, kids);
  }

  window.CommanderCommon = { el: el, str: str, profileChips: profileChips, newest: newest, replaceKeeping: replaceKeeping, linger: linger };
})();
