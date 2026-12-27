/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var GAP = 16;

  function keepRoom(main, bar) {
    var was = 0;
    var isPressed = false;
    var isLate = false;

    function isUnder(at) {
      var r = at.getBoundingClientRect();
      return r.top < main.getBoundingClientRect().bottom && r.bottom > bar.getBoundingClientRect().top - GAP;
    }

    function bring() {
      var at = document.activeElement;
      if (main.contains(at) && !bar.contains(at) && at !== main && (at.matches(":focus-visible") || isUnder(at))) {
        at.scrollIntoView({ block: "nearest" });
      }
    }

    function measure() {
      var cover = main.contains(bar) && bar.offsetHeight ? main.getBoundingClientRect().bottom - bar.getBoundingClientRect().top : 0;
      main.style.setProperty("--under", "calc(" + cover + "px + var(--s4))");
      if (cover > was && isPressed) {
        isLate = true;
      } else if (cover > was) {
        bring();
      }
      was = cover;
    }

    window.addEventListener("pointerdown", function () {
      isPressed = true;
    }, true);
    ["pointerup", "pointercancel", "dragend"].forEach(function (type) {
      window.addEventListener(type, function () {
        isPressed = false;
        if (isLate) {
          isLate = false;
          bring();
        }
      }, true);
    });
    var watch = new ResizeObserver(measure);
    watch.observe(main);
    watch.observe(bar);
    return measure;
  }

  var refresh = function () {};

  function buttons(el, row) {
    return function (key, cls, label, onClick) {
      var b = el("button", cls, label);
      b.type = "button";
      b.setAttribute("data-key", key);
      b.addEventListener("click", onClick);
      row.appendChild(b);
      return b;
    };
  }

  function actions(editors, undo, dirty, asking, saving) {
    var active = editors.filter(function (e) {
      return !!e.ed.buttonBar;
    }).map(function (e) {
      return e.ed.buttonBar();
    }).find(function (one) {
      return one.node.getClientRects().length > 0;
    });
    undo.action = !asking && active && active.undo;
    undo.hidden = !dirty || !undo.action;
    return !saving && !asking && active || {};
  }

  function busy(buttons, saving) {
    buttons.forEach(function (b) {
      if (saving) {
        b.setAttribute("aria-disabled", "true");
      } else {
        b.removeAttribute("aria-disabled");
      }
    });
    if (saving) {
      buttons[0].setAttribute("aria-busy", "true");
    } else {
      buttons[0].removeAttribute("aria-busy");
    }
  }

  window.CommanderSaveBar = {
    keepRoom: keepRoom, buttons: buttons, actions: actions, busy: busy,
    onRefresh: function (fn) {
      refresh = fn;
    },
    refresh: function () {
      Promise.resolve().then(refresh);
    }
  };
})();
