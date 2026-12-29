/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  function create(call, took) {
    var SIDE_GRIP_NAME = "Sidebar width";
    var sideGrip = document.getElementById("side-grip");
    if (sideGrip) {
      sideGrip.setAttribute("aria-label", SIDE_GRIP_NAME);
    }
    var sideW = { want: 232, def: 232, min: 180, max: 480, shown: 232, saved: 232, dragging: false, failed: false, keyed: false };
    var SIDE_STEP = 8;
    var PAGE_ROOM = 600;
    var startSide = parseInt(getComputedStyle(document.documentElement).getPropertyValue("--side-w"), 10);
    if (isFinite(startSide) && startSide > 0) {
      sideW.want = sideW.saved = sideW.shown = startSide;
    }

    function sideMax() {
      return Math.max(sideW.min, Math.min(sideW.max, window.innerWidth - PAGE_ROOM));
    }

    function clampSide(w) {
      return Math.round(Math.min(Math.max(w, sideW.min), sideMax()));
    }

    function showSide() {
      sideW.shown = clampSide(sideW.want);
      document.documentElement.style.setProperty("--side-w", sideW.shown + "px");
      if (sideGrip) {
        sideGrip.setAttribute("aria-valuemin", String(sideW.min));
        sideGrip.setAttribute("aria-valuemax", String(sideMax()));
        sideGrip.setAttribute("aria-valuenow", String(sideW.shown));
      }
    }

    function sideFromSettings(s) {
      if (!s || typeof s.sideWidth !== "number" || sideW.dragging) {
        return;
      }
      if (typeof s.sideWidthMin === "number" && typeof s.sideWidthMax === "number" && s.sideWidthMin <= s.sideWidthMax) {
        sideW.min = s.sideWidthMin;
        sideW.max = s.sideWidthMax;
      }
      if (typeof s.sideWidthDefault === "number") {
        sideW.def = s.sideWidthDefault;
      }
      sideW.want = sideW.saved = s.sideWidth;
      showSide();
    }

    function saveSide() {
      sideW.want = sideW.shown;
      sideW.keyed = false;
      if (sideW.shown === sideW.saved && !sideW.failed) {
        return;
      }
      sideW.saved = sideW.shown;
      sideW.failed = false;
      call("saveSettings", { sideWidth: sideW.shown }).then(function (result) {
        took(result);
      }, function () {
        sideW.failed = true;
      });
    }

    function dragStyle(on) {
      var s = document.documentElement.style;
      s.cursor = on ? "col-resize" : "";
      s.userSelect = on ? "none" : "";
    }

    if (sideGrip) {
      var dragFrom = 0;
      var dragWidth = 0;
      var dragWant = 0;
      sideGrip.addEventListener("pointerdown", function (e) {
        if (e.button !== 0) {
          return;
        }
        e.preventDefault();
        sideGrip.setPointerCapture(e.pointerId);
        sideW.dragging = true;
        dragStyle(true);
        dragFrom = e.clientX;
        dragWidth = sideW.shown;
        dragWant = sideW.want;
      });
      sideGrip.addEventListener("pointermove", function (e) {
        if (!sideW.dragging) {
          return;
        }
        sideW.want = dragWidth + e.clientX - dragFrom;
        showSide();
      });
      var endDrag = function () {
        if (!sideW.dragging) {
          return;
        }
        sideW.dragging = false;
        dragStyle(false);
        saveSide();
      };
      sideGrip.addEventListener("pointerup", endDrag);
      sideGrip.addEventListener("pointercancel", endDrag);
      sideGrip.addEventListener("lostpointercapture", endDrag);
      window.addEventListener("keydown", function (e) {
        if (!sideW.dragging || e.key !== "Escape") {
          return;
        }
        e.preventDefault();
        e.stopPropagation();
        sideW.dragging = false;
        dragStyle(false);
        sideW.want = dragWant;
        sideW.keyed = false;
        showSide();
      }, true);
      sideGrip.addEventListener("dblclick", function () {
        sideW.want = sideW.def;
        showSide();
        saveSide();
      });
      sideGrip.addEventListener("keydown", function (e) {
        if (e.ctrlKey || e.altKey || e.metaKey) {
          return;
        }
        var to = { ArrowLeft: sideW.shown - SIDE_STEP, ArrowRight: sideW.shown + SIDE_STEP, Home: sideW.min, End: sideMax() }[e.key];
        if (to === undefined) {
          return;
        }
        e.preventDefault();
        sideW.keyed = true;
        sideW.want = to;
        showSide();
      });
      sideGrip.addEventListener("keyup", function (e) {
        if (e.key === "ArrowLeft" || e.key === "ArrowRight" || e.key === "Home" || e.key === "End") {
          saveSide();
        }
      });
      sideGrip.addEventListener("focus", function () {
        sideW.keyed = false;
      });
      sideGrip.addEventListener("blur", function () {
        if (!sideW.dragging && sideW.keyed) {
          saveSide();
        }
      });
      window.addEventListener("resize", showSide);
      showSide();
    }

    return { take: sideFromSettings };
  }

  window.CommanderSideWidth = { create: create };
})();
