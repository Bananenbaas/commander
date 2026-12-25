/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var W = window.CommanderButtonWords.popup;
  var F = window.CommanderFields;
  var WIDEST = 880;
  var HIGHEST = 600;
  var BESIDE = 48;
  var ABOVE = 32;
  var TWO_COLUMNS = 702;
  var PREVIEW = 300;
  var PREVIEW_SHARE = 0.34;
  var PREVIEW_LOW = 96;
  var UNDER_PREVIEW = 128;

  function build(tag, cls, kids) {
    var n = document.createElement(tag);
    n.className = cls;
    (kids || []).forEach(function (k) {
      n.appendChild(k);
    });
    return n;
  }

  function footButton(key, text, onClick) {
    var b = build("button", "btn");
    b.type = "button";
    b.textContent = text;
    b.setAttribute("data-key", "pop:" + key);
    b.addEventListener("click", function (e) {
      if (e.detail < 2) {
        onClick();
      }
    });
    return b;
  }

  function stepButton(step, name, numbered, onClick) {
    var b = build("button", "tab bpop-step");
    b.type = "button";
    b.setAttribute("data-key", "pop:step:" + step);
    if (numbered) {
      b.appendChild(build("span", "bpop-number")).textContent = String(step);
      b.setAttribute("aria-label", step + " " + name);
    }
    b.appendChild(build("span", "")).textContent = name;
    b.addEventListener("click", function () {
      onClick(step);
    });
    return { step: step, node: b };
  }

  function make(steps, names, isNew, on) {
    var ui = {
      steps: steps.map(function (step) {
        return stepButton(step, names[step], isNew, on.step);
      }),
      side: build("div", "bpop-side"), body: build("div", "bpop-body"),
      cancel: footButton("cancel", W.cancel, on.cancel), line: build("p", "note bpop-line"),
      back: footButton("back", W.back, on.back), next: footButton("next", W.next, on.next), save: footButton("save", W.save, on.save)
    };
    ui.top = build("div", "bpop-top", ui.steps.map(function (s) {
      return s.node;
    }));
    ui.mid = build("div", "bpop-mid", [ui.side, ui.body]);
    ui.next.classList.add("primary");
    ui.save.classList.add("primary");
    ui.line.setAttribute("role", "status");
    ui.foot = build("div", "bpop-foot", [ui.cancel, ui.line, ui.back, ui.next, ui.save]);
    ui.dialog = build("dialog", "bpop", [ui.top, ui.mid, ui.foot]);
    return ui;
  }

  function stand(ui, ratio) {
    var main = document.getElementById("main").getBoundingClientRect();
    var left = Math.max(0, main.left);
    var top = Math.max(0, main.top);
    var room = Math.min(window.innerWidth, main.right) - left;
    var high = Math.min(window.innerHeight, main.bottom) - top;
    var width = Math.min(WIDEST, room - BESIDE);
    var height = Math.min(HIGHEST, high - ABOVE);
    var wide = width >= TWO_COLUMNS;
    [["left", left + (room - width) / 2], ["top", top + (high - height) / 2], ["width", width], ["height", height]].forEach(function (v) {
      ui.dialog.style.setProperty(v[0], v[1] + "px");
    });
    ui.dialog.classList.toggle("narrow", !wide);
    var fits = (ui.mid.getBoundingClientRect().height - UNDER_PREVIEW) / ratio;
    var across = wide ? Math.floor(Math.max(PREVIEW_LOW, Math.min(PREVIEW, width * PREVIEW_SHARE, fits))) : Math.round(PREVIEW_LOW / ratio);
    ui.dialog.style.setProperty("--ps", across + "px");
    ui.dialog.style.setProperty("--pv", (wide ? Math.round(across * ratio) : PREVIEW_LOW) + "px");
  }

  function follow(fn) {
    var main = document.getElementById("main");
    var last = "";
    function look() {
      var r = main.getBoundingClientRect();
      var now = [r.left, r.top, r.width, r.height, window.innerWidth, window.innerHeight].join(" ");
      if (last && last !== now) {
        fn();
      }
      last = now;
    }
    var watch = new ResizeObserver(look);
    look();
    watch.observe(main);
    window.addEventListener("resize", look);
    return function () {
      watch.disconnect();
      window.removeEventListener("resize", look);
    };
  }

  function keepTab(dialog, e) {
    var all = Array.prototype.filter.call(dialog.querySelectorAll("button, input, select, textarea, [tabindex='0']"), function (n) {
      return n.tabIndex >= 0 && !n.disabled && n.getClientRects().length > 0 && !n.closest("[inert]");
    });
    var on = document.activeElement;
    var side = e.shiftKey ? Node.DOCUMENT_POSITION_PRECEDING : Node.DOCUMENT_POSITION_FOLLOWING;
    var hasNext = on !== dialog && dialog.contains(on) && all.some(function (n) {
      return !!(on.compareDocumentPosition(n) & side);
    });
    if (!hasNext) {
      e.preventDefault();
      all[e.shiftKey ? all.length - 1 : 0].focus();
    }
  }

  function oneThing(dialog) {
    var pressed = null;
    function thing(e) {
      return e.target.closest("button, input, select, textarea, [role='option']") || e.target;
    }
    ["mousedown", "click"].forEach(function (type) {
      dialog.addEventListener(type, function (e) {
        if (e.detail < 2) {
          pressed = thing(e);
        } else if (thing(e) !== pressed) {
          e.preventDefault();
          e.stopPropagation();
        }
      }, true);
    });
  }

  function draw(ui, is) {
    ui.dialog.setAttribute("aria-label", is.name);
    ui.steps.forEach(function (s) {
      s.node.disabled = is.far > 0 && s.step > is.far;
      s.node.setAttribute("aria-current", s.step === is.step ? "step" : "false");
    });
    F.setText(ui.line, is.said);
    ui.line.classList.toggle("error", is.wrong);
    ui.back.hidden = !is.deeper && is.first;
    ui.next.hidden = is.last;
    ui.save.hidden = !is.last || is.question;
    ui.next.disabled = is.deeper;
    ui.save.disabled = is.nothing;
    ui.cancel.disabled = is.sealed;
    ui.back.disabled = is.busy;
    ui.top.inert = ui.mid.inert = is.busy || is.asks;
    F.setText(ui.save, is.busy ? W.saving : W.save);
    if (is.busy) {
      ui.save.setAttribute("aria-busy", "true");
    } else {
      ui.save.removeAttribute("aria-busy");
    }
  }

  window.CommanderButtonPopupFrame = { make: make, stand: stand, follow: follow, keepTab: keepTab, oneThing: oneThing, draw: draw };
})();
