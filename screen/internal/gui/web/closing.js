/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var CLOSE_ANYWAY_MS = 5000;

  function create(o) {
    var asked = 0;
    var told = false;

    function popup() {
      return o.editors().map(function (e) {
        return e.ed.popup;
      }).filter(function (one) {
        return !!one && one.isOpen();
      })[0] || null;
    }

    function popupChanged() {
      var one = popup();
      return !!one && one.changed();
    }

    function saves() {
      var one = popup();
      return !!one && one.saving();
    }

    function tell(again) {
      var unsaved = o.dirtyEditors().length > 0 || o.typed() || popupChanged();
      if (again || unsaved !== told) {
        told = unsaved;
        o.tell(unsaved);
      }
    }

    function ask() {
      var one = popup();
      tell(true);
      o.editors().forEach(function (e) {
        if (e.ed.putAway) {
          e.ed.putAway();
        }
      });
      if (one && !one.changed() && !one.saving()) {
        one.leave();
      }
      if (!o.savingAll() && !saves()) {
        o.leave();
      } else if (!asked) {
        asked = Date.now();
      } else if (Date.now() - asked < CLOSE_ANYWAY_MS) {
        return;
      } else if (!o.savingAll() && one.stopWaiting()) {
        asked = 0;
        o.leave();
      } else {
        o.close();
      }
    }

    function askIn(bar) {
      var one = popup();
      if (one) {
        one.ask(bar);
      }
    }

    function end() {
      var was = asked > 0;
      asked = 0;
      return was;
    }

    function onPopup() {
      var goes = !o.savingAll() && !saves() && end();
      o.changed();
      Promise.resolve().then(function () {
        o.render();
        if (goes && !popup()) {
          o.leave();
        } else if (!o.focusable(document.activeElement)) {
          o.focusBack(null, "");
        }
      });
    }

    return { popup: popup, popupChanged: popupChanged, tell: tell, ask: ask, askIn: askIn, end: end, onPopup: onPopup };
  }

  window.CommanderClosing = { create: create };
})();
