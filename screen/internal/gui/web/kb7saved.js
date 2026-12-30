/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  function create(o) {
    var el = o.el;
    var str = o.str;
    var keyboard = o.keyboard;
    var deviceAtStart = o.deviceAtStart;
    var render = o.render;
    var dirtyEditors = o.dirtyEditors;

    var line = {
      savedAtRest: false, // the last save was made while Commander is not using the KB7
      unsent: false,
      savedOff: -1 // the state's savedCount whose line is put away; -1 before the first state
    };

    // The line after a save made while Commander is not using the KB7: the
    // files are written, the keyboard is left alone.
    function restSavedText() {
      return "Saved. " + deviceAtStart("kb7") + " will get your changes when you restore your Commander settings.";
    }
    var restSaved = el("p", "note restsaved");
    restSaved.setAttribute("aria-live", "polite");
    restSaved.hidden = true;

    // The same place has the outcome of the last save to the KB7 that worked,
    // as Commander words it (control.SavedTextFor): "Saved to the KB7. 3
    // pictures sent, 9 unchanged." It comes with each new save, also one asked
    // in the tray, and goes as the line above does: on another page, with a new
    // change, or with new work on the KB7. A window that opens shows none.
    function savedCount() {
      var n = keyboard().savedCount;
      return typeof n === "number" ? n : 0;
    }

    // savedState looks at a state that just arrived: the first one only gives
    // the count, so an outcome from before the window opened stays away.
    function savedState() {
      if (line.savedOff < 0) {
        line.savedOff = savedCount();
      }
    }

    function putSavedAway() {
      setUnsent(false);
      line.savedOff = savedCount();
    }

    function savedText() {
      var text = str(keyboard().saved);
      return text && savedCount() !== line.savedOff ? text : "";
    }

    var UNSENT = "Could not send the changes to your devices yet. Commander tries again within a minute.";

    var UNSENT_MS = 60 * 1000;
    var unsentTimer = 0;

    function setUnsent(on) {
      clearTimeout(unsentTimer);
      line.unsent = on;
      if (on) {
        unsentTimer = setTimeout(function () {
          line.unsent = false;
          render();
        }, UNSENT_MS);
      }
    }

    function drawRestSaved() {
      if (!keyboard().rest) {
        line.savedAtRest = false;
      }
      var text = "";
      if (dirtyEditors().length === 0) {
        text = line.savedAtRest ? restSavedText() : savedText();
      }
      var unsent = !text && line.unsent;
      if (unsent) {
        text = UNSENT;
      }
      restSaved.classList.toggle("error", unsent);
      if (restSaved.textContent !== text) {
        restSaved.textContent = text;
      }
      restSaved.hidden = !text;
    }

    function setAtRest(on) {
      line.savedAtRest = on;
    }

    return {
      node: restSaved, draw: drawRestSaved, savedState: savedState,
      setAtRest: setAtRest, putSavedAway: putSavedAway, setUnsent: setUnsent
    };
  }

  window.CommanderKB7Saved = { create: create };
})();
