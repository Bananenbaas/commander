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

  window.CommanderSaveBar = { keepRoom: keepRoom };
})();
