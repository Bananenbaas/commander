/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  function keepRoom(main, bar) {
    var was = 0;

    function measure() {
      var cover = main.contains(bar) && bar.offsetHeight ? main.getBoundingClientRect().bottom - bar.getBoundingClientRect().top : 0;
      var at = document.activeElement;
      main.style.setProperty("--under", cover ? "calc(" + cover + "px + var(--s4))" : "0px");
      if (cover > was && main.contains(at) && !bar.contains(at) && at !== main && at.matches(":focus-visible")) {
        at.scrollIntoView({ block: "nearest" });
      }
      was = cover;
    }

    var watch = new ResizeObserver(measure);
    watch.observe(main);
    watch.observe(bar);
    return measure;
  }

  window.CommanderSaveBar = { keepRoom: keepRoom };
})();
